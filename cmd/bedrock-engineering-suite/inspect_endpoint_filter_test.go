package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/viewer"
)

func TestEndpointFilterCLIViewerParity(t *testing.T) {
	root := t.TempDir()
	recorder, err := capture.New(root, capture.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range []capture.Event{
		{Kind: "transport.datagram", Source: &capture.Endpoint{Address: "192.0.2.1:19132"}, Destination: &capture.Endpoint{Address: "[2001:db8::1]:42"}},
		{Kind: "transport.datagram", Source: &capture.Endpoint{Address: "[2001:db8::2]:19132"}, Destination: &capture.Endpoint{Address: "192.0.2.1:42"}},
		{Kind: "packet.decoded", Data: json.RawMessage(`{"source":"192.0.2.1:19132"}`)},
	} {
		if _, err := recorder.Record(t.Context(), capture.Record{Event: event}); err != nil {
			t.Fatal(err)
		}
	}
	if err := recorder.Close("closed", nil); err != nil {
		t.Fatal(err)
	}
	v, err := viewer.Open(root, viewer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for expr, want := range map[string][]uint64{
		`source.port == 19132 and destination.ip == "2001:db8::1"`:    {1},
		`source.ip == "2001:db8::2" or destination.ip == "192.0.2.1"`: {2},
		`source.ip != "192.0.2.1"`:                                    {2},
		`not (source.port == 19132)`:                                  {3},
	} {
		data := inspectOutput(t, root, 0, "--format", "jsonl", "--display-filter", expr)
		decoder := json.NewDecoder(bytes.NewReader(data))
		var cli []uint64
		for {
			var event capture.Event
			err := decoder.Decode(&event)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			cli = append(cli, event.Sequence)
		}
		w := httptest.NewRecorder()
		v.Handler("demo").ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet,
			"/demo/api/events?display_filter="+url.QueryEscape(expr), nil))
		var result struct {
			Rows []struct {
				Sequence uint64 `json:"sequence"`
			} `json:"rows"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusOK {
			t.Fatalf("viewer %d %s: %v", w.Code, w.Body, err)
		}
		var browser []uint64
		for _, row := range result.Rows {
			browser = append(browser, row.Sequence)
		}
		if !reflect.DeepEqual(cli, want) || !reflect.DeepEqual(browser, want) {
			t.Errorf("%s CLI=%v viewer=%v want=%v", expr, cli, browser, want)
		}
	}
}
