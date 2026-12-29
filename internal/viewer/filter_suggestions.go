package viewer

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/analysis"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrock"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

type filterSuggestion struct {
	Label      string `json:"label"`
	Expression string `json:"expression"`
}

func filterLiteral(value any) string {
	b, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(b)
}

func suggestion(label, expression string) (filterSuggestion, bool) {
	if _, err := analysis.ParseDisplayFilter(expression); err != nil {
		return filterSuggestion{}, false
	}
	return filterSuggestion{Label: label, Expression: expression}, true
}

func captureFilterSuggestions(values filterValues, verified bool) []filterSuggestion {
	if !verified {
		return nil
	}
	var result []filterSuggestion
	for _, group := range []struct {
		field  string
		values []string
	}{
		{"kind", values.Kinds}, {"name", values.Packets}, {"channel", values.Channels},
	} {
		for _, value := range group.values[:min(8, len(group.values))] {
			if item, ok := suggestion(group.field+" = "+value, group.field+" == "+filterLiteral(value)); ok {
				result = append(result, item)
			}
		}
	}
	for _, direction := range values.Directions {
		expr := map[string]string{"client_to_server": "sent", "server_to_client": "received"}[direction]
		if item, ok := suggestion(direction, expr); ok {
			result = append(result, item)
		}
	}
	return result
}

func eventFilterSuggestions(e capture.Event) []filterSuggestion {
	var result []filterSuggestion
	add := func(field, value string) {
		if value != "" {
			if item, ok := suggestion(field+" = "+value, field+" == "+filterLiteral(value)); ok {
				result = append(result, item)
			}
		}
	}
	add("kind", e.Kind)
	add("channel", e.Channel)
	add("stage", e.Stage)
	add("severity", string(e.Severity))
	add("session", e.SessionID)
	add("connection", e.ConnectionID)
	if e.Packet != nil {
		add("name", e.Packet.Name)
		add("status", e.Packet.DecodeStatus)
		if item, ok := suggestion("id = "+strconv.FormatUint(uint64(e.Packet.ID), 10), "id == "+strconv.FormatUint(uint64(e.Packet.ID), 10)); ok {
			result = append(result, item)
		}
	}
	if e.Blob != nil && e.Blob.Size >= 0 {
		size := strconv.FormatInt(e.Blob.Size, 10)
		if item, ok := suggestion("frame.len = "+size, "frame.len == "+size); ok {
			result = append(result, item)
		}
	}
	if expr := map[capture.Direction]string{capture.DirectionClientToServer: "sent", capture.DirectionServerToClient: "received"}[e.Direction]; expr != "" {
		if item, ok := suggestion(expr, expr); ok {
			result = append(result, item)
		}
	}
	if e.Source != nil {
		add("source.address", e.Source.Address)
	}
	if e.Destination != nil {
		add("destination.address", e.Destination.Address)
	}
	return result
}

// wireValue follows the measured path in the same bounded wire view.
func wireValue(root any, path string) (any, bool) {
	if !strings.HasPrefix(path, "/") {
		return nil, false
	}
	for _, part := range strings.Split(path[1:], "/") {
		key := strings.NewReplacer("~1", "/", "~0", "~").Replace(part)
		switch value := root.(type) {
		case map[string]any:
			var ok bool
			root, ok = value[key]
			if !ok {
				return nil, false
			}
		case []any:
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(value) || strconv.Itoa(i) != key {
				return nil, false
			}
			root = value[i]
		default:
			return nil, false
		}
	}
	return root, true
}

// A wire value is a suggestion for recorded decoded packets of the same name.
// It never asserts that a separate decoded event corresponds to this raw one.
func wireFilterSuggestions(e capture.Event, fields *bedrock.WireFields, view *bedrock.WireView) map[string]filterSuggestion {
	if e.Packet == nil || e.Packet.Name == "" || fields == nil || view == nil {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(view.Fields))
	decoder.UseNumber()
	var root any
	if decoder.Decode(&root) != nil {
		return nil
	}
	result := make(map[string]filterSuggestion)
	for _, span := range fields.Spans {
		if span.Length <= 0 || span.Offset < 0 || int64(span.Offset) > fields.Size-int64(span.Length) {
			continue
		}
		value, ok := wireValue(root, span.Path)
		if !ok {
			continue
		}
		switch value.(type) {
		case nil, bool, string, json.Number:
		default:
			continue
		}
		expr := `kind == "packet.decoded" and name == ` + filterLiteral(e.Packet.Name) +
			" and field(" + filterLiteral("/fields"+span.Path) + ") == " + filterLiteral(value)
		if item, valid := suggestion(span.Path, expr); valid {
			result[span.Path] = item
		}
	}
	return result
}
