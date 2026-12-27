package bedrock

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

func TestSkinImageDimensions12671(t *testing.T) {
	skin := func() protocol.Skin {
		return protocol.Skin{
			ProfileHash:    "synthetic",
			SkinImageWidth: 1, SkinImageHeight: 1, SkinData: []byte{1, 2, 3, 4},
			CapeImageWidth: 2, CapeImageHeight: 1, CapeData: make([]byte, 8),
			Animations: []protocol.SkinAnimation{{
				ImageWidth: 1, ImageHeight: 2, ImageData: make([]byte, 8),
			}},
		}
	}
	want := skin()
	var encoded bytes.Buffer
	want.Marshal(protocol.NewWriter(&encoded, 0))
	var got protocol.Skin
	got.Marshal(protocol.NewReader(bytes.NewReader(encoded.Bytes()), 0, true))
	if got.SkinImageWidth != want.SkinImageWidth || got.SkinImageHeight != want.SkinImageHeight ||
		!bytes.Equal(got.SkinData, want.SkinData) || got.CapeImageWidth != want.CapeImageWidth ||
		got.CapeImageHeight != want.CapeImageHeight || !bytes.Equal(got.CapeData, want.CapeData) ||
		len(got.Animations) != 1 || !bytes.Equal(got.Animations[0].ImageData, want.Animations[0].ImageData) {
		t.Fatalf("skin round trip = %#v, want %#v", got, want)
	}

	for _, test := range []struct {
		name   string
		change func(*protocol.Skin)
	}{
		{"skin", func(s *protocol.Skin) { s.SkinData = s.SkinData[:3] }},
		{"cape", func(s *protocol.Skin) { s.CapeData = s.CapeData[:7] }},
		{"animation", func(s *protocol.Skin) { s.Animations[0].ImageData = s.Animations[0].ImageData[:7] }},
	} {
		t.Run(test.name, func(t *testing.T) {
			defer func() {
				if v := recover(); v == nil || !strings.Contains(fmt.Sprint(v), "expected size of "+test.name) {
					t.Fatalf("expected %s dimension error, got %v", test.name, v)
				}
			}()
			invalid := skin()
			test.change(&invalid)
			invalid.Marshal(protocol.NewWriter(&bytes.Buffer{}, 0))
		})
	}
}
