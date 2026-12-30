package bedrock

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const liveWindowChunks = 8

// LiveWorld reconstructs only terrain observations from one native capture
// flow. It consumes recorded events and never communicates with a server.
type LiveWorld struct {
	world   *World
	flow    *worldFlow
	applied uint64
	skipped uint64
}

func NewLiveWorld(m capture.Manifest) (*LiveWorld, error) {
	w, err := NewWorld(m)
	if err != nil {
		return nil, err
	}
	w.live = newLiveLimits()
	return &LiveWorld{world: w}, nil
}

func liveTerrainEvent(e capture.Event) bool {
	if e.Packet == nil || e.Direction != capture.DirectionServerToClient {
		return false
	}
	if e.Packet.ID == packet.IDStartGame {
		return e.Kind == "packet.decoded" && e.Packet.DecodeStatus == "decoded" &&
			(e.Channel == "bridge" || e.Channel == "upstream")
	}
	if e.Kind != "packet.raw" || e.Channel != "upstream" {
		return false
	}
	switch e.Packet.ID {
	case packet.IDLevelChunk, packet.IDSubChunk, packet.IDUpdateBlock, packet.IDUpdateBlockSynced,
		packet.IDUpdateSubChunkBlocks, packet.IDChangeDimension, packet.IDClientCacheMissResponse:
		return true
	}
	return false
}

// Add consumes one event. Other flows are kept separate and counted as
// skipped. Invalid observations remain visible through the issue count.
func (l *LiveWorld) Add(e capture.Event, cursor *capture.Cursor) error {
	if !liveTerrainEvent(e) {
		return nil
	}
	// The proxy's decoded StartGame uses the bridge channel while the raw
	// upstream packets use the upstream channel. The map follows the primary
	// client only because the decoded view does not retain subclient headers.
	if e.Packet.SenderSubClient != 0 || e.Packet.TargetSubClient != 0 {
		l.skipped++
		return nil
	}
	e.Channel = "upstream"
	flow := worldFlow{e.SessionID, e.ConnectionID, e.Hop, e.Channel, e.Packet.SenderSubClient, e.Packet.TargetSubClient}
	if l.flow == nil {
		l.flow = &flow
	} else if *l.flow != flow {
		l.skipped++
		return nil
	}
	w := l.world
	// Release packet bodies after applying them. The capture remains the
	// canonical source and is never changed by reconstruction.
	defer func() {
		w.inputs = nil
		w.budget = 0
		w.work = 0
	}()
	w.work = 0
	if err := w.add(e, cursor); err != nil {
		return err
	}
	for _, in := range w.inputs {
		in.local = nil
		if err := w.apply(in); err != nil {
			w.issue(in, err.Error())
		}
	}
	l.applied++
	w.work = 0
	return w.checkLimits()
}

// LiveMap describes a bounded top-down view of the highest observed primary
// layer cells. Network IDs have no verified block names without a palette.
type LiveMap struct {
	Dimension        int32        `json:"dimension"`
	Dimensions       []int32      `json:"dimensions"`
	Center           [2]int32     `json:"center"`
	MinChunk         [2]int32     `json:"min_chunk"`
	WindowChunks     int          `json:"window_chunks"`
	UnknownPixels    int          `json:"unknown_pixels"`
	EvictedPixels    int          `json:"evicted_pixels"`
	AirPixels        int          `json:"air_pixels"`
	UnresolvedPixels int          `json:"unresolved_palette_pixels"`
	OutsideSections  int          `json:"outside_sections"`
	Sections         int          `json:"sections"`
	Applied          uint64       `json:"applied"`
	SkippedFlows     uint64       `json:"skipped_flows"`
	Issues           uint64       `json:"issues"`
	RecentIssues     []worldIssue `json:"recent_issues"`
	SectionEvictions uint64       `json:"section_evictions"`
	BlobEvictions    uint64       `json:"blob_evictions"`
	ForgottenAreas   uint64       `json:"forgotten_areas"`
	EvictedInView    int          `json:"evicted_in_view"`
	ResidentSections int          `json:"resident_sections"`
	ResidentLayers   int          `json:"resident_layers"`
	BlobBytes        int          `json:"blob_bytes"`
	SectionLimit     int          `json:"section_limit"`
	LayerLimit       int          `json:"layer_limit"`
	BlobByteLimit    int          `json:"blob_byte_limit"`
	BlobLimit        int          `json:"blob_limit"`
	MarkerLimit      int          `json:"marker_limit"`
	Image            string       `json:"image"`
}

// Map returns a fixed-size view centered on the latest observed section in
// the requested dimension, or on the explicit chunk coordinates.
func (l *LiveWorld) Map(ctx context.Context, dimension int32, center *[2]int32) (LiveMap, error) {
	w := l.world
	m := LiveMap{Dimension: dimension, WindowChunks: liveWindowChunks, Applied: l.applied,
		SkippedFlows: l.skipped, Issues: w.live.issues, Dimensions: []int32{},
		SectionEvictions: w.live.sectionEvictions, BlobEvictions: w.live.blobEvictions,
		ForgottenAreas: w.live.forgotten, ResidentSections: len(w.sections), ResidentLayers: w.layers,
		BlobBytes: w.live.blobBytes, SectionLimit: w.live.sectionLimit, LayerLimit: w.live.layerLimit,
		BlobByteLimit: w.live.blobByteLimit, BlobLimit: w.live.blobLimit, MarkerLimit: w.live.tombstoneLimit}
	if len(w.issues) > 0 {
		m.RecentIssues = slices.Clone(w.issues[max(0, len(w.issues)-5):])
	}
	dims := map[int32]bool{}
	var sections []*sectionState
	for _, s := range w.order {
		dims[s.Dimension] = true
		if s.Dimension == dimension {
			sections = append(sections, s)
		}
	}
	for e := w.live.sections.newest; e != nil; e = e.prev {
		if e.key.Dimension == dimension {
			m.Center = [2]int32{e.key.Position[0], e.key.Position[2]}
			break
		}
	}
	for e := w.live.evicted.oldest; e != nil; e = e.next {
		dims[e.key.Dimension] = true
	}
	for d := range dims {
		m.Dimensions = append(m.Dimensions, d)
	}
	slices.Sort(m.Dimensions)
	if center != nil {
		m.Center = *center
	}
	for i, v := range m.Center {
		minimum := max(int64(math.MinInt32), min(int64(math.MaxInt32)-liveWindowChunks+1, int64(v)-liveWindowChunks/2))
		// The clamp above guarantees an int32 window.
		m.MinChunk[i] = int32(minimum)
	}
	const size = liveWindowChunks * 16
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	kinds := make([]byte, size*size)
	for y := range size {
		for x := range size {
			c := color.RGBA{48, 48, 48, 255}
			if (x/8+y/8)%2 != 0 {
				c = color.RGBA{72, 72, 72, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	slices.SortFunc(sections, func(a, b *sectionState) int {
		if a.Position[1] > b.Position[1] {
			return -1
		}
		if a.Position[1] < b.Position[1] {
			return 1
		}
		return 0
	})
	for _, s := range sections {
		if err := ctx.Err(); err != nil {
			return m, err
		}
		x := int64(s.Position[0]) - int64(m.MinChunk[0])
		z := int64(s.Position[2]) - int64(m.MinChunk[1])
		if x < 0 || z < 0 || x >= liveWindowChunks || z >= liveWindowChunks {
			m.OutsideSections++
			continue
		}
		m.Sections++
		layer := s.Layers[0]
		for bx := range 16 {
			for bz := range 16 {
				px, pz := int(x)*16+bx, int(z)*16+bz
				index := pz*size + px
				if kinds[index] == 2 {
					continue
				}
				if s.Air != 0 && kinds[index] == 0 {
					kinds[index] = 1
					img.SetRGBA(px, pz, color.RGBA{160, 200, 224, 255})
				}
				if layer == nil {
					continue
				}
				for y := 15; y >= 0; y-- {
					cell := bx<<8 | bz<<4 | y
					if layer.sources[cell] == 0 {
						continue
					}
					// The network ID is observed, but its block identity is not
					// resolved without a verified palette.
					id := layer.ids[cell] * 2654435761
					kinds[index] = 2
					img.SetRGBA(px, pz, color.RGBA{byte(80 + (id>>16)&127), byte(80 + (id>>8)&127), byte(80 + id&127), 255})
					break
				}
			}
		}
	}
	// Recent evictions mark only otherwise unknown columns. Resident cells
	// remain visible, and the section count still indicates missing coverage.
	for e := w.live.evicted.oldest; e != nil; e = e.next {
		k := e.key
		x := int64(k.Position[0]) - int64(m.MinChunk[0])
		z := int64(k.Position[2]) - int64(m.MinChunk[1])
		if k.Dimension != dimension || x < 0 || z < 0 || x >= liveWindowChunks || z >= liveWindowChunks {
			continue
		}
		m.EvictedInView++
		for bx := range 16 {
			for bz := range 16 {
				px, pz := int(x)*16+bx, int(z)*16+bz
				index := pz*size + px
				if kinds[index] == 0 {
					kinds[index] = 3
					c := color.RGBA{112, 66, 28, 255}
					if (px/8+pz/8)%2 != 0 {
						c = color.RGBA{151, 89, 38, 255}
					}
					img.SetRGBA(px, pz, c)
				}
			}
		}
	}
	for _, kind := range kinds {
		switch kind {
		case 0:
			m.UnknownPixels++
		case 1:
			m.AirPixels++
		case 2:
			m.UnresolvedPixels++
		case 3:
			m.EvictedPixels++
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		return m, err
	}
	m.Image = "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())
	return m, nil
}
