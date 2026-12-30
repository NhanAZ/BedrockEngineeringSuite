package bedrock

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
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
	}()
	if err := w.add(e, cursor); err != nil {
		return err
	}
	for _, in := range w.inputs {
		in.local = nil
		if err := w.apply(in); err != nil {
			var limit *WorldLimitError
			if errors.As(err, &limit) {
				return err
			}
			w.issue(in, err.Error())
		}
	}
	l.applied++
	return w.checkLimits()
}

// LiveMap describes a bounded top-down view of the highest observed primary
// layer cells. Network IDs have no verified block names without a palette.
type LiveMap struct {
	Dimension        int32    `json:"dimension"`
	Dimensions       []int32  `json:"dimensions"`
	Center           [2]int32 `json:"center"`
	MinChunk         [2]int32 `json:"min_chunk"`
	WindowChunks     int      `json:"window_chunks"`
	UnknownPixels    int      `json:"unknown_pixels"`
	AirPixels        int      `json:"air_pixels"`
	UnresolvedPixels int      `json:"unresolved_palette_pixels"`
	OutsideSections  int      `json:"outside_sections"`
	Sections         int      `json:"sections"`
	Applied          uint64   `json:"applied"`
	SkippedFlows     uint64   `json:"skipped_flows"`
	Issues           int      `json:"issues"`
	Image            string   `json:"image"`
}

// Map returns a fixed-size view centered on the latest observed section in
// the requested dimension, or on the explicit chunk coordinates.
func (l *LiveWorld) Map(ctx context.Context, dimension int32, center *[2]int32) (LiveMap, error) {
	w := l.world
	m := LiveMap{Dimension: dimension, WindowChunks: liveWindowChunks, Applied: l.applied,
		SkippedFlows: l.skipped, Issues: len(w.issues), Dimensions: []int32{}}
	dims := map[int32]bool{}
	var sections []*sectionState
	for _, s := range w.order {
		dims[s.Dimension] = true
		if s.Dimension == dimension {
			sections = append(sections, s)
			m.Center = [2]int32{s.Position[0], s.Position[2]}
		}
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
	for _, kind := range kinds {
		switch kind {
		case 0:
			m.UnknownPixels++
		case 1:
			m.AirPixels++
		case 2:
			m.UnresolvedPixels++
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		return m, err
	}
	m.Image = "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())
	return m, nil
}
