package bedrock

import (
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

// A sequence number is meaningful only within one directed socket flow.
type datagramFlow struct {
	session, connection, channel, stage string
	hop                                 int
	direction                           capture.Direction
	source, destination                 capture.Endpoint
}

func frameFlow(e capture.Event) (datagramFlow, bool) {
	if e.SessionID == "" || e.ConnectionID == "" || e.Source == nil || e.Destination == nil ||
		e.Source.Address == "" || e.Destination.Address == "" || *e.Source == *e.Destination ||
		len(e.SessionID)+len(e.ConnectionID)+len(e.Channel)+len(e.Stage)+len(e.Source.Address)+len(e.Source.Network)+len(e.Destination.Address)+len(e.Destination.Network) > 1024 ||
		(e.Direction != capture.DirectionClientToServer && e.Direction != capture.DirectionServerToClient) {
		return datagramFlow{}, false
	}
	return datagramFlow{e.SessionID, e.ConnectionID, e.Channel, e.Stage, e.Hop, e.Direction, *e.Source, *e.Destination}, true
}

func (f datagramFlow) reverse() datagramFlow {
	f.source, f.destination = f.destination, f.source
	if f.direction == capture.DirectionClientToServer {
		f.direction = capture.DirectionServerToClient
	} else {
		f.direction = capture.DirectionClientToServer
	}
	return f
}

type ackObservation struct {
	sequence uint64
	class    string
	flow     datagramFlow
	scoped   bool
	ranges   []ackRange
}

type ackRelation struct {
	Kind             string `json:"kind"`
	Class            string `json:"class"`
	AckSequence      uint64 `json:"ack_sequence"`
	DatagramSequence uint32 `json:"datagram_sequence"`
	SourceSequence   uint64 `json:"source_sequence"`
}

func (r *FrameReport) observeDatagram(e capture.Event, sequence uint32) {
	flow, ok := frameFlow(e)
	if !ok {
		return
	}
	if r.datagrams == nil {
		r.datagrams = make(map[datagramFlow]map[uint32][]uint64)
	}
	if r.datagrams[flow] == nil {
		r.datagrams[flow] = make(map[uint32][]uint64)
	}
	r.datagrams[flow][sequence] = append(r.datagrams[flow][sequence], e.Sequence)
}

func (r *FrameReport) observeAcknowledgement(e capture.Event, raw []byte) error {
	r.ackBytes += len(raw)
	if r.ackBytes > 64<<20 {
		return errors.New("frame selection exceeds 64 MiB of acknowledgements")
	}
	var fields WireFields
	var ranges []ackRange
	fields.walkUDPRecords(raw, nil, func(a ackRange) { ranges = append(ranges, a) })
	if fields.Issue != "" || fields.Limited || len(ranges) == 0 {
		r.reject(e.Sequence, "invalid, empty or over-limit acknowledgement")
		return nil
	}
	// The pinned receiver limits expanded acknowledgement records to 8192.
	var count uint64
	for _, a := range ranges {
		count += uint64(a.Last-a.First) + 1
	}
	if count > 8192 {
		r.reject(e.Sequence, "acknowledgement exceeds 8192 sequence numbers")
		return nil
	}
	sorted := slices.Clone(ranges)
	slices.SortFunc(sorted, func(a, b ackRange) int {
		if a.First < b.First {
			return -1
		}
		if a.First > b.First {
			return 1
		}
		return 0
	})
	for i := 1; i < len(sorted); i++ {
		if sorted[i].First <= sorted[i-1].Last {
			r.reject(e.Sequence, "overlapping acknowledgement ranges")
			return nil
		}
	}
	flow, scoped := frameFlow(e)
	class := "ack"
	if raw[0]&0x60 == 0x20 {
		class = "nack"
	}
	r.acks = append(r.acks, ackObservation{e.Sequence, class, flow.reverse(), scoped, ranges})
	return nil
}

func (r *FrameReport) linkAcknowledgements() error {
	r.relations = nil
	var work int
	keys := make(map[datagramFlow][]uint32, len(r.datagrams))
	for flow, values := range r.datagrams {
		for number := range values {
			keys[flow] = append(keys[flow], number)
		}
		slices.Sort(keys[flow])
	}
	for _, ack := range r.acks {
		if !ack.scoped {
			r.reject(ack.sequence, "acknowledgement lacks connection identity, endpoints or direction")
			continue
		}
		numbers := keys[ack.flow]
		var unmatched, ambiguous int
		for _, span := range ack.ranges {
			work++
			if work > 2<<20 {
				return errors.New("acknowledgement lookup exceeds 2097152 steps, narrow the selection")
			}
			start := sort.Search(len(numbers), func(i int) bool { return numbers[i] >= span.First })
			matched := 0
			for i := start; i < len(numbers) && numbers[i] <= span.Last; i++ {
				work++
				if work > 2<<20 {
					return errors.New("acknowledgement lookup exceeds 2097152 steps, narrow the selection")
				}
				n := numbers[i]
				observations := r.datagrams[ack.flow][n]
				if len(observations) != 1 {
					ambiguous++
					matched++
					continue
				}
				if observations[0] >= ack.sequence {
					continue
				}
				if len(r.relations) >= 131072 {
					return errors.New("acknowledgement relations exceed 131072, narrow the selection")
				}
				r.relations = append(r.relations, ackRelation{"frames.acknowledgement", ack.class, ack.sequence, n, observations[0]})
				matched++
			}
			// Ranges remain bounded and are never expanded into allocations.
			unmatched += int(span.Last-span.First) + 1 - matched
		}
		if ambiguous != 0 || unmatched != 0 {
			r.reject(ack.sequence, fmt.Sprintf("acknowledgement has %d ambiguous and %d unobserved or later sequences", ambiguous, unmatched))
		}
	}
	return nil
}
