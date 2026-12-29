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

func TestTypedDisplayFilterCLIViewerParity(t *testing.T) {
	root, _ := inspectionFixture(t)
	v, err := viewer.Open(root, viewer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for expr, want := range map[string][]uint64{
		`field("/nested/0/a~1b") == 9007199254740993`:                    {3},
		`exists("/nested") and length("/nested") == 1`:                   {3},
		`field("/nested/0/a~1b") == 9007199254740992`:                    {},
		`kind == "packet.decode_error" or field("/secret") == "PRIVATE"`: {3, 6},
	} {
		t.Run(expr, func(t *testing.T) {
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
			var browser []uint64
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
			for _, row := range result.Rows {
				browser = append(browser, row.Sequence)
			}
			if !reflect.DeepEqual(cli, browser) || len(cli) != len(want) ||
				len(want) > 0 && !reflect.DeepEqual(cli, want) {
				t.Fatalf("CLI=%v viewer=%v want=%v", cli, browser, want)
			}
			w = httptest.NewRecorder()
			v.Handler("demo").ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet,
				"/demo/api/traffic?display_filter="+url.QueryEscape(expr), nil))
			var traffic struct {
				Matched int `json:"matched"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &traffic); err != nil || w.Code != http.StatusOK || traffic.Matched != len(cli) {
				t.Fatalf("traffic %d %s: %v", w.Code, w.Body, err)
			}
		})
	}
}
