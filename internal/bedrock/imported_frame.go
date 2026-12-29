package bedrock

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/netip"
	"strconv"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/captureimport"
)

// FrameReference points to the source bytes without implying a connection or
// a client/server direction.
type FrameReference struct {
	SourceSHA256 string `json:"source_sha256"`
	Record       uint64 `json:"record,string"`
	SourceOffset uint64 `json:"source_offset,string"`
	DataOffset   uint64 `json:"data_offset,string"`
	LinkType     uint32 `json:"link_type"`
}

type FrameNetwork struct {
	IPVersion int       `json:"ip_version"`
	Protocol  uint8     `json:"ip_protocol"`
	Source    string    `json:"source_ip"`
	Target    string    `json:"destination_ip"`
	UDP       *FrameUDP `json:"udp,omitempty"`
}

type FrameUDP struct {
	SourcePort uint16 `json:"source_port"`
	TargetPort uint16 `json:"destination_port"`
	Offset     int    `json:"offset"`
	Length     int    `json:"length"`
}

// traceImportedFrame reads only headers present in a captured link-layer
// frame. It never reassembles IP fragments or supplies missing headers.
func (f *WireFields) traceImportedFrame(metadata json.RawMessage, raw []byte) {
	var frame struct {
		Schema string `json:"schema"`
		captureimport.FrameMetadata
	}
	if err := json.Unmarshal(metadata, &frame); err != nil || frame.Schema != captureimport.FrameSchema || frame.Record == 0 {
		f.Issue = "invalid imported frame metadata"
		return
	}
	f.Frame = &FrameReference{frame.SourceSHA256, frame.Record, frame.SourceOffset, frame.DataOffset, frame.LinkType}
	be := binary.BigEndian
	pos := 0
	var etherType uint16
	switch frame.LinkType {
	case 1: // Ethernet II
		if len(raw) < 14 {
			f.Issue = "short Ethernet header"
			return
		}
		etherType, pos = be.Uint16(raw[12:14]), 14
		f.add("/Ethernet/Type", "be16", 12, 2, fmt.Sprintf("0x%04x", etherType))
	case 113: // Linux cooked v1
		if len(raw) < 16 {
			f.Issue = "short Linux cooked header"
			return
		}
		etherType, pos = be.Uint16(raw[14:16]), 16
		f.add("/LinuxSLL/Protocol", "be16", 14, 2, fmt.Sprintf("0x%04x", etherType))
	case 276: // Linux cooked v2
		if len(raw) < 20 {
			f.Issue = "short Linux cooked v2 header"
			return
		}
		etherType, pos = be.Uint16(raw[:2]), 20
		f.add("/LinuxSLL2/Protocol", "be16", 0, 2, fmt.Sprintf("0x%04x", etherType))
	case 101, 228, 229: // Raw IP, IPv4, IPv6
		if len(raw) == 0 {
			f.Issue = "empty raw IP frame"
			return
		}
		if raw[0]>>4 == 4 && frame.LinkType != 229 {
			etherType = 0x0800
		} else if raw[0]>>4 == 6 && frame.LinkType != 228 {
			etherType = 0x86dd
		} else {
			f.Issue = "raw IP version disagrees with link type"
			return
		}
	default:
		f.Issue = fmt.Sprintf("unsupported link type %d", frame.LinkType)
		return
	}
	for tags := 0; etherType == 0x8100 || etherType == 0x88a8; tags++ {
		if tags == 4 || len(raw)-pos < 4 {
			f.Issue = "too many or truncated VLAN tags"
			return
		}
		etherType = be.Uint16(raw[pos+2 : pos+4])
		f.add(fmt.Sprintf("/VLAN/%d/Type", tags), "be16", pos+2, 2, fmt.Sprintf("0x%04x", etherType))
		pos += 4
	}
	var ipEnd int
	network := new(FrameNetwork)
	switch etherType {
	case 0x0800:
		if len(raw)-pos < 20 || raw[pos]>>4 != 4 {
			f.Issue = "short or invalid IPv4 header"
			return
		}
		header := int(raw[pos]&15) * 4
		total := int(be.Uint16(raw[pos+2 : pos+4]))
		if header < 20 || total < header || total > len(raw)-pos {
			f.Issue = "invalid or truncated IPv4 length"
			return
		}
		network.IPVersion, network.Protocol = 4, raw[pos+9]
		network.Source = netip.AddrFrom4([4]byte(raw[pos+12 : pos+16])).String()
		network.Target = netip.AddrFrom4([4]byte(raw[pos+16 : pos+20])).String()
		f.add("/IPv4/Source", "ipv4", pos+12, 4, network.Source)
		f.add("/IPv4/Destination", "ipv4", pos+16, 4, network.Target)
		f.add("/IPv4/Protocol", "u8", pos+9, 1, strconv.Itoa(int(network.Protocol)))
		f.Network = network
		if be.Uint16(raw[pos+6:pos+8])&0x3fff != 0 {
			f.Issue = "fragmented IPv4 requires reassembly"
			return
		}
		ipEnd = pos + total
		pos += header
	case 0x86dd:
		if len(raw)-pos < 40 || raw[pos]>>4 != 6 {
			f.Issue = "short or invalid IPv6 header"
			return
		}
		length := int(be.Uint16(raw[pos+4 : pos+6]))
		if length == 0 || length > len(raw)-pos-40 {
			f.Issue = "unsupported or truncated IPv6 payload length"
			return
		}
		network.IPVersion, network.Protocol = 6, raw[pos+6]
		network.Source = netip.AddrFrom16([16]byte(raw[pos+8 : pos+24])).String()
		network.Target = netip.AddrFrom16([16]byte(raw[pos+24 : pos+40])).String()
		f.add("/IPv6/Source", "ipv6", pos+8, 16, network.Source)
		f.add("/IPv6/Destination", "ipv6", pos+24, 16, network.Target)
		f.Network = network
		ipEnd = pos + 40 + length
		pos += 40
		for extensions := 0; ; extensions++ {
			next := network.Protocol
			if next != 0 && next != 43 && next != 44 && next != 60 {
				break
			}
			if extensions >= 8 || ipEnd-pos < 8 {
				f.Issue = "too many or truncated IPv6 extensions"
				return
			}
			size := (int(raw[pos+1]) + 1) * 8
			if next == 44 {
				size = 8
				if be.Uint16(raw[pos+2:pos+4])&0xfff9 != 0 {
					f.Issue = "fragmented IPv6 requires reassembly"
					return
				}
			}
			if size > ipEnd-pos {
				f.Issue = "invalid IPv6 extension length"
				return
			}
			network.Protocol = raw[pos]
			pos += size
		}
	default:
		f.Issue = fmt.Sprintf("unsupported network type 0x%04x", etherType)
		return
	}
	if network.Protocol != 17 {
		f.Issue = fmt.Sprintf("IP protocol %d is not UDP", network.Protocol)
		return
	}
	if ipEnd-pos < 8 {
		f.Issue = "short UDP header"
		return
	}
	udp := &FrameUDP{SourcePort: be.Uint16(raw[pos : pos+2]), TargetPort: be.Uint16(raw[pos+2 : pos+4]),
		Offset: pos, Length: int(be.Uint16(raw[pos+4 : pos+6]))}
	if udp.Length < 8 || udp.Length > ipEnd-pos {
		f.Issue = "invalid or truncated UDP length"
		return
	}
	network.UDP = udp
	f.add("/UDP/SourcePort", "be16", pos, 2, strconv.Itoa(int(udp.SourcePort)))
	f.add("/UDP/DestinationPort", "be16", pos+2, 2, strconv.Itoa(int(udp.TargetPort)))
	f.add("/UDP/Length", "be16", pos+4, 2, strconv.Itoa(udp.Length))
	payload := raw[pos+8 : pos+udp.Length]
	if !rakNetCandidate(payload) {
		f.Issue = "UDP payload has no recognized RakNet header"
		return
	}
	f.Packet = "RakNet candidate"
	udpFields := WireFields{Spans: []WireSpan{}}
	udpFields.traceUDP(payload)
	for _, span := range udpFields.Spans {
		f.add("/RakNet"+span.Path, span.Encoding, pos+8+span.Offset, span.Length, span.Value)
	}
	f.Issue = udpFields.Issue
	f.Limited = f.Limited || udpFields.Limited
}

func rakNetCandidate(payload []byte) bool {
	if len(payload) == 0 {
		return false
	}
	if payload[0]&0x80 != 0 {
		return true
	}
	// Offline messages carry a fixed magic value at a message-specific offset.
	start := 0
	switch payload[0] {
	case 1, 2:
		start = 9
	case 5, 6, 7, 8:
		start = 1
	case 0x19:
		start = 2
	case 0x1c:
		start = 17
	default:
		return false
	}
	magic := []byte{0, 0xff, 0xff, 0, 0xfe, 0xfe, 0xfe, 0xfe, 0xfd, 0xfd, 0xfd, 0xfd, 0x12, 0x34, 0x56, 0x78}
	return len(payload) >= start+len(magic) && bytes.Equal(payload[start:start+len(magic)], magic)
}
