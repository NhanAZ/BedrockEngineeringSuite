package viewer

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

func TestProxyPassCorrelationScope(t *testing.T) {
	origin := uint64(1)
	base := capture.Event{Kind: "packet.raw", Direction: capture.DirectionClientToServer,
		Channel: "proxypass.received", Stage: "RECEIVED", ParentSequence: &origin,
		Data: json.RawMessage(`{"observation":{"stage":"RECEIVED","correlation":9007199254740993}}`)}
	key := importedProxyCorrelation(base)
	if key == nil || key.correlation != 9007199254740993 {
		t.Fatalf("correlation lost precision: %+v", key)
	}
	for _, change := range []func(*capture.Event){
		func(e *capture.Event) { e.SessionID = "other" },
		func(e *capture.Event) { e.ConnectionID = "other" },
		func(e *capture.Event) { e.Hop = 1 },
		func(e *capture.Event) { e.Direction = capture.DirectionServerToClient },
		func(e *capture.Event) { other := uint64(2); e.ParentSequence = &other },
	} {
		event := base
		change(&event)
		other := importedProxyCorrelation(event)
		if other == nil || *other == *key {
			t.Fatalf("scope was not preserved: %+v", event)
		}
	}
	for _, change := range []func(*capture.Event){
		func(e *capture.Event) { e.ParentSequence = nil },
		func(e *capture.Event) { e.Channel = "bridge" },
		func(e *capture.Event) { e.Stage = "ENCODED" },
		func(e *capture.Event) { e.Data = json.RawMessage(`{"observation":{"stage":"RECEIVED"}}`) },
		func(e *capture.Event) {
			e.Data = json.RawMessage(`{"observation":{"stage":"RECEIVED","correlation":1.5}}`)
		},
	} {
		event := base
		change(&event)
		if got := importedProxyCorrelation(event); got != nil {
			t.Fatalf("unexpected correlation: %+v", got)
		}
	}
}

func TestProxyPassRelatedPreservesOrderAndSourceValue(t *testing.T) {
	root := t.TempDir()
	recorder, err := capture.New(root, capture.Options{CaptureID: "proxy-related",
		GeneratorName: "bedrock-engineering-suite-import", Values: map[string]string{"source_format": "proxypass"}})
	if err != nil {
		t.Fatal(err)
	}
	origin, err := recorder.Record(t.Context(), capture.Record{Event: capture.Event{Kind: "import.source"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		stage     string
		id        string
		direction capture.Direction
	}{
		{"RECEIVED", "9007199254740993", capture.DirectionClientToServer},
		{"ENCODED", "9007199254740993", capture.DirectionClientToServer},
		{"RECEIVED", "9007199254740993", capture.DirectionServerToClient},
		{"ENCODED", "0", capture.DirectionClientToServer},
		{"ENCODED", "9007199254740993", capture.DirectionClientToServer},
	} {
		channel := "proxypass.received"
		if row.stage == "ENCODED" {
			channel = "proxypass.encoded"
		}
		data := json.RawMessage(`{"observation":{"stage":"` + row.stage + `","correlation":` + row.id + `}}`)
		if _, err := recorder.Record(t.Context(), capture.Record{Event: capture.Event{
			Kind: "packet.raw", Channel: channel, Stage: row.stage, Direction: row.direction,
			ParentSequence: &origin.Sequence, Data: data,
		}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := recorder.Close("closed", nil); err != nil {
		t.Fatal(err)
	}
	view, err := Open(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	handler := view.Handler("test")
	request := func(path string, target any, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/test/"+path, nil))
		if w.Code != status {
			t.Fatalf("%s: status %d, body %s", path, w.Code, w.Body.String())
		}
		if target != nil {
			if err := json.Unmarshal(w.Body.Bytes(), target); err != nil {
				t.Fatal(err)
			}
		}
	}
	var detail eventResponse
	request("api/events/2", &detail, http.StatusOK)
	if detail.ProxyPassCorrelation != "9007199254740993" {
		t.Fatalf("source value = %q", detail.ProxyPassCorrelation)
	}
	var related proxyRelatedResponse
	request("api/proxypass-related?sequence=2&limit=1", &related, http.StatusOK)
	if related.Total != 2 || len(related.Rows) != 1 || related.Rows[0].Sequence != 3 {
		t.Fatalf("first page = %+v", related)
	}
	request("api/proxypass-related?sequence=2&offset=1", &related, http.StatusOK)
	if related.Total != 2 || len(related.Rows) != 1 || related.Rows[0].Sequence != 6 {
		t.Fatalf("second page = %+v", related)
	}
	request("api/proxypass-related?sequence=5", &related, http.StatusOK)
	if related.Total != 0 || len(related.Rows) != 0 {
		t.Fatalf("zero correlation linked: %+v", related)
	}
	request("api/proxypass-related?sequence=2&limit=101", nil, http.StatusBadRequest)
	request("api/proxypass-related?sequence=999", nil, http.StatusNotFound)
}
