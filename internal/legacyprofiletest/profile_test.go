//go:build bedrock2225

package legacyprofiletest

import (
	"bytes"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestLegacyProfileAndNetworkSettings(t *testing.T) {
	profile := bedrockprofile.BundledProfile()
	switch profile.GameVersion {
	case "1.26.60", "1.26.61", "1.26.62", "1.26.66":
	default:
		t.Fatalf("unexpected legacy version %q", profile.GameVersion)
	}
	if profile.Protocol != 2225 || protocol.CurrentProtocol != 2225 {
		t.Fatalf("unexpected protocol: profile %d, codec %d", profile.Protocol, protocol.CurrentProtocol)
	}
	if p, ok := bedrockprofile.ResolveBundled(profile.ID); !ok || p.ID != profile.ID || p.Protocol != profile.Protocol {
		t.Fatal("legacy profile did not resolve")
	}
	var data bytes.Buffer
	request := &packet.RequestNetworkSettings{ClientProtocol: profile.Protocol}
	request.Marshal(protocol.NewWriter(&data, 0))
	if !bytes.Equal(data.Bytes(), []byte{0, 0, 8, 177}) {
		t.Fatalf("network settings bytes = %x", data.Bytes())
	}
	var decoded packet.RequestNetworkSettings
	decoded.Marshal(protocol.NewReader(&data, 0, true))
	if decoded.ClientProtocol != profile.Protocol || data.Len() != 0 {
		t.Fatalf("decoded request = %+v, remaining %d", decoded, data.Len())
	}
}
