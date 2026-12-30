package bedrock

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestLiveSectionEvictionPreservesCanonicalEvents(t *testing.T) {
	root := filepath.Join(t.TempDir(), "capture")
	r, err := capture.New(root, capture.Options{Values: map[string]string{"protocol_id": "2259"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := r.Record(ctx, capture.Record{Event: capture.Event{
		Kind: "packet.decoded", Channel: "bridge", Direction: capture.DirectionServerToClient,
		Packet: &capture.PacketInfo{ID: packet.IDStartGame, DecodeStatus: "decoded"},
		Data:   []byte(`{"fields":{"Dimension":0,"UseBlockNetworkIDHashes":false,"Blocks":[]}}`),
	}}); err != nil {
		t.Fatal(err)
	}
	for _, x := range []int32{0, 16, 0, 32} {
		p := &packet.UpdateBlock{Position: protocol.BlockPos{x, 1, 0}, NewBlockRuntimeID: 4}
		in := composedInput(t, 1, p)
		if _, err := r.Record(ctx, capture.Record{Event: capture.Event{Kind: "packet.raw",
			Channel: "upstream", Direction: capture.DirectionServerToClient, Packet: &capture.PacketInfo{ID: p.ID()}},
			Raw: in.raw, Representation: "bedrock_packet_payload"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Close("closed", nil); err != nil {
		t.Fatal(err)
	}
	cursor, err := capture.OpenCursor(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cursor.Close() }()
	manifest, err := cursor.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	live, err := NewLiveWorld(manifest)
	if err != nil {
		t.Fatal(err)
	}
	live.world.live.sectionLimit = 2
	var addErr error
	_, _, err = cursor.Scan(ctx, 0, func(e capture.Event) bool {
		addErr = live.Add(e, cursor)
		return addErr == nil
	})
	if err != nil || addErr != nil {
		t.Fatal(err, addErr)
	}
	center := [2]int32{0, 0}
	view, err := live.Map(ctx, 0, &center)
	if err != nil || view.ResidentSections != 2 || view.SectionEvictions != 1 ||
		view.EvictedInView != 1 || view.EvictedPixels != 256 || view.UnresolvedPixels != 2 {
		t.Fatalf("view %+v, %v", view, err)
	}
	var originals int
	if err := capture.ScanEvents(root, func(e capture.Event) error {
		if e.Kind == "packet.raw" && e.Blob != nil {
			originals++
		}
		return nil
	}); err != nil || originals != 4 {
		t.Fatalf("originals=%d, %v", originals, err)
	}
	if result, err := capture.Verify(root); err != nil || len(result.Issues) != 0 {
		t.Fatalf("verification %+v, %v", result.Issues, err)
	}
}

func TestLiveCacheLimitsAndMarkers(t *testing.T) {
	w := biomeTestWorld(t)
	w.live = newLiveLimits()
	w.live.sectionLimit = 20
	w.live.layerLimit = 8
	w.live.tombstoneLimit = 2
	for x := int32(0); x < 12; x++ {
		if err := w.patch(worldInput{sequence: 1}, 0, protocol.BlockPos{x * 16, 0, 0}, 0, 1); err != nil {
			t.Fatal(err)
		}
	}
	if w.layers != 8 || len(w.sections) != 8 || w.live.sectionEvictions != 4 ||
		len(w.live.evicted.entries) != 2 || w.live.forgotten != 2 {
		t.Fatalf("layers=%d sections=%d evictions=%d markers=%d forgotten=%d", w.layers, len(w.sections),
			w.live.sectionEvictions, len(w.live.evicted.entries), w.live.forgotten)
	}
	if err := w.patch(worldInput{sequence: 1}, 0, protocol.BlockPos{}, 8, 1); err == nil {
		t.Fatal("accepted an unsupported live layer")
	}
	w.live.blobByteLimit, w.live.blobLimit = 4, 2
	in := worldInput{sequence: 1}
	for _, hash := range []uint64{1, 2} {
		if err := w.rememberBlob(&in, hash, []byte{1, 2}); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := w.cached(in, 1); err != nil {
		t.Fatal(err)
	}
	if err := w.rememberBlob(&in, 3, []byte{3, 4}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.cached(in, 2); err == nil || w.live.blobBytes != 4 || w.live.blobEvictions != 1 {
		t.Fatal("blob LRU did not evict the oldest entry")
	}
	if err := w.rememberBlob(&in, 4, []byte{1, 2, 3, 4, 5}); err != nil || in.problem == "" {
		t.Fatal("oversized blob was not reported", err)
	}
	for range 100 {
		w.issue(in, "synthetic issue")
	}
	if len(w.issues) != 64 || w.live.issues != 100 {
		t.Fatalf("issues=%d retained=%d", w.live.issues, len(w.issues))
	}
}

func TestLivePartialUpdateKeepsEvictionMarker(t *testing.T) {
	w := biomeTestWorld(t)
	w.live = newLiveLimits()
	w.live.sectionLimit = 2
	for _, x := range []int32{0, 16, 32, 0} {
		if err := w.patch(worldInput{sequence: 1}, 0, protocol.BlockPos{x, 0, 0}, 0, 5); err != nil {
			t.Fatal(err)
		}
	}
	live := &LiveWorld{world: w}
	center := [2]int32{0, 0}
	view, err := live.Map(context.Background(), 0, &center)
	if err != nil || view.EvictedInView != 2 || view.EvictedPixels != 511 || view.UnresolvedPixels != 2 {
		t.Fatalf("partial view %+v, %v", view, err)
	}
	w.replace(worldInput{sequence: 2}, sectionKey{Dimension: 0}, nil, 0, true)
	view, err = live.Map(context.Background(), 0, &center)
	if err != nil || view.EvictedInView != 1 || view.EvictedPixels != 256 || view.AirPixels != 256 {
		t.Fatalf("replaced view %+v, %v", view, err)
	}
}
