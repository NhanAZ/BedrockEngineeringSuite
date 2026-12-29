package bedrock

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/packetview"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

var errItemContext = errors.New("item registry context is unavailable")

// Offline BTCP has no negotiated item registry. Stop before interpreting
// item user data whose shield layout depends on that registry.
type offlinePacketReader struct{ *protocol.Reader }

func (*offlinePacketReader) ItemInstance(*protocol.ItemInstance) { panic(errItemContext) }
func (*offlinePacketReader) Item(*protocol.ItemStack)            { panic(errItemContext) }

// DecodeImportedPacket derives a view of a retained BTCP body using this
// runtime's packet pool. The caller must select and record the profile.
func DecodeImportedPacket(rawEvent capture.Event, body []byte) capture.Event {
	e := capture.Event{Kind: "packet.decode_error", Severity: capture.SeverityError}
	if rawEvent.Packet == nil {
		e.Error = &capture.ErrorInfo{Operation: "offline.decode", Message: "Missing packet header"}
		return e
	}
	info := *rawEvent.Packet
	e.Packet = &info
	var factory func() packet.Packet
	switch rawEvent.Direction {
	case capture.DirectionClientToServer:
		factory = clientPackets[info.ID]
	case capture.DirectionServerToClient:
		factory = serverPackets[info.ID]
	}
	if factory == nil {
		info.DecodeStatus = "unknown"
		e.Kind, e.Severity = "packet.unknown", capture.SeverityInfo
		return e
	}
	p := factory()
	info.Name = reflect.TypeOf(p).Elem().Name()
	info.GoType = reflect.TypeOf(p).String()
	stream := bytes.NewReader(body)
	err := readOfflinePacket(p, stream)
	info.UnreadBytes = stream.Len()
	if err == nil && stream.Len() != 0 {
		err = fmt.Errorf("%d trailing bytes", stream.Len())
	}
	fields, notices, viewErr := packetview.Encode(p, packetview.Options{
		MaxDepth: 16, MaxCollectionItems: 512, BinaryPreviewBytes: 32,
	})
	if viewErr != nil {
		err = errors.Join(err, errors.New("decoded view could not be encoded"))
	}
	data, marshalErr := json.Marshal(struct {
		Fields  json.RawMessage     `json:"fields,omitempty"`
		Notices []packetview.Notice `json:"notices,omitempty"`
	}{fields, notices})
	if marshalErr != nil {
		err = errors.Join(err, errors.New("decoded view could not be serialized"))
	} else {
		e.Data = data
	}
	if err != nil {
		info.DecodeStatus = "partial"
		e.Error = &capture.ErrorInfo{Operation: "offline.decode", Message: err.Error()}
		return e
	}
	info.DecodeStatus = "decoded"
	e.Kind, e.Severity = "packet.decoded", capture.SeverityInfo
	return e
}

func readOfflinePacket(p packet.Packet, stream *bytes.Reader) (err error) {
	defer func() {
		if failure := recover(); failure != nil {
			if failureErr, ok := failure.(error); ok && errors.Is(failureErr, errItemContext) {
				err = errItemContext
			} else {
				err = fmt.Errorf("invalid or unsupported packet body at byte %d", stream.Size()-int64(stream.Len()))
			}
		}
	}()
	p.Marshal(&offlinePacketReader{protocol.NewReader(bodyReader{stream}, -1, true)})
	return nil
}
