package artifacts

import (
	"errors"
	"fmt"
	"os"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/captureimport"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// DeriveImportedSkins creates the same disposable skin files as the live
// writer, using only verified, linked BTCP decode records. It never changes
// the canonical capture or processes pack archives.
func DeriveImportedSkins(root string) (result error) {
	check, err := capture.Verify(root)
	if err != nil {
		return err
	}
	m := check.Manifest
	if len(check.Issues) != 0 || m.Status != "closed" || !captureimport.SelectedBTCPProfile(m) {
		return errors.New("skin derivation requires a verified, closed BTCP capture with the selected local profile")
	}
	source, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, source.Close()) }()
	if err := source.Mkdir("artifacts", 0o700); err != nil {
		return err
	}
	output, err := source.OpenRoot("artifacts")
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, output.Close()) }()
	w := &Live{
		source: source, output: output, streams: make(map[string]outputStream),
		status: Status{
			Schema: Schema, CaptureID: m.CaptureID, Generator: m.Generator,
			ProtocolID: protocol.CurrentProtocol, State: "open", ProfileOverride: m.Options.Values["decode_profile_override"],
			Limits:      map[string]int{"skin_packet_bytes": maxSkinPacketBytes, "image_pixels": maxImagePixels},
			Limitations: []string{"BTCP profile is an operator override. Source may omit packets and connection identity. Only completely decoded PlayerSkin and PlayerList records are used."},
		},
	}
	if err := w.writeStatus(); err != nil {
		return err
	}
	var pairs captureimport.DecodedPairs
	err = capture.ScanEvents(root, func(e capture.Event) error {
		w.status.LastSequence = e.Sequence
		raw, ok := pairs.Observe(e)
		if !ok || (raw.Packet.ID != packet.IDPlayerSkin && raw.Packet.ID != packet.IDPlayerList) {
			return nil
		}
		var deriveErr error
		if e.Kind != "packet.decoded" || e.Packet.DecodeStatus != "decoded" {
			deriveErr = errors.New("source skin record did not decode completely")
		} else {
			deriveErr = w.packetSkins(raw)
		}
		if deriveErr != nil {
			w.status.Errors++
			return w.appendJSON("errors.jsonl", map[string]any{"source_sequence": raw.Sequence, "decoded_sequence": e.Sequence, "error": deriveErr.Error()})
		}
		return nil
	})
	for _, stream := range w.streams {
		err = errors.Join(err, stream.buffer.Flush(), stream.file.Close())
	}
	w.status.State = "complete"
	if err != nil {
		w.status.State, w.status.Failure = "failed", err.Error()
	} else if w.status.Errors != 0 {
		w.status.State = "complete_with_errors"
		err = fmt.Errorf("%d skin view derivations failed", w.status.Errors)
	}
	return errors.Join(err, w.writeStatus())
}
