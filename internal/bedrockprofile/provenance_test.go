package bedrockprofile

import "testing"

func TestCaptureProvenance(t *testing.T) {
	want := Provenance{ProfileID: "stable-1.2.3", GameVersion: "1.2.3", Protocol: 123, RuntimeID: "suite-123", DecoderRevision: "revision"}
	got, ok := ProvenanceFromValues(want.CaptureValues())
	if !ok || got != want {
		t.Fatalf("round trip: %+v, %v", got, ok)
	}
	for _, values := range []map[string]string{nil, {"protocol_id": "123", "game_version": "1.2.3"}, {"bedrock_profile_id": "unknown", "game_version": "1.2.3", "protocol_id": "bad"}} {
		if _, ok := ProvenanceFromValues(values); ok {
			t.Fatalf("incomplete provenance accepted: %v", values)
		}
	}
}
