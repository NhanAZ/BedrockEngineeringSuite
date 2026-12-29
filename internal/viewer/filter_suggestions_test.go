package viewer

import (
	"encoding/json"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/analysis"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrock"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

func TestSessionFilterKeepsConcurrentClientsSeparate(t *testing.T) {
	event := capture.Event{SessionID: "session-2", ConnectionID: "session-2/downstream-1", Kind: "session.spawned"}
	filter, err := analysis.ParseDisplayFilter(`session == "session-2" and connection == "session-2/downstream-1"`)
	if err != nil {
		t.Fatal(err)
	}
	matcher := eventFilter{display: filter}
	row := makeRow(event)
	if !matcher.matches(&row, nil) {
		t.Fatal("session filter did not match indexed event")
	}
	event.SessionID = "session-1"
	row = makeRow(event)
	if matcher.matches(&row, nil) {
		t.Fatal("session filter matched another session")
	}
	for _, suggestion := range eventFilterSuggestions(event) {
		if suggestion.Expression == `session == "session-1"` {
			return
		}
	}
	t.Fatal("missing session filter suggestion")
}

func TestFilterSuggestionsUseParserAndObservedValues(t *testing.T) {
	values := filterValues{Kinds: []string{"packet.\"decoded"}, Packets: []string{"UpdateBlock"},
		Directions: []string{"server_to_client", "unknown"}}
	if got := captureFilterSuggestions(values, false); len(got) != 0 {
		t.Fatalf("unverified suggestions: %+v", got)
	}
	for _, item := range captureFilterSuggestions(values, true) {
		if _, err := analysis.ParseDisplayFilter(item.Expression); err != nil {
			t.Fatalf("invalid suggestion %+v: %v", item, err)
		}
	}
	if _, ok := suggestion("unknown", "unknown == 1"); ok {
		t.Fatal("unknown field accepted")
	}
	event := capture.Event{Packet: &capture.PacketInfo{Name: "UpdateBlock"}}
	fields := &bedrock.WireFields{Size: 4, Spans: []bedrock.WireSpan{
		{Path: "/Value", Offset: 0, Length: 2},
		{Path: "/Nested/0/Flag", Offset: 2, Length: 1},
		{Path: "/Nested", Offset: 3, Length: 1},
		{Path: "/Missing", Offset: 3, Length: 1},
	}}
	view := &bedrock.WireView{Fields: json.RawMessage(`{"Value":9007199254740993,"Nested":[{"Flag":true}]}`)}
	items := wireFilterSuggestions(event, fields, view)
	if len(items) != 2 {
		t.Fatalf("unexpected fields: %+v", items)
	}
	for path, data := range map[string]string{
		"/Value":         `{"fields":{"Value":9007199254740993}}`,
		"/Nested/0/Flag": `{"fields":{"Nested":[{"Flag":true}]}}`,
	} {
		filter, err := analysis.ParseDisplayFilter(items[path].Expression)
		if err != nil || !filter.Matches(&capture.Event{Kind: "packet.decoded", Packet: event.Packet, Data: json.RawMessage(data)}) {
			t.Fatalf("suggestion %s failed: %v", path, err)
		}
		if filter.Matches(&event) {
			t.Fatalf("raw event matched decoded filter %s", path)
		}
	}
}
