package analysis

import (
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

func TestObservedEndpointFilters(t *testing.T) {
	event := capture.Event{
		Source:      &capture.Endpoint{Network: "udp", Address: "192.0.2.1:19132"},
		Destination: &capture.Endpoint{Network: "udp", Address: "[2001:db8::1]:65535"},
	}
	for expr, want := range map[string]bool{
		`source.ip == "192.0.2.1" and source.port == 19132`:                  true,
		`destination.ip == "2001:0db8:0:0::1" and destination.port >= 65535`: true,
		`source.address == "192.0.2.1:19132"`:                                true,
		`destination.address contains "db8"`:                                 true,
		`source.port == 0 or destination.port < 1`:                           false,
		`source.ip != "192.0.2.1" or destination.ip != "::1"`:                true,
	} {
		f, err := ParseDisplayFilter(expr)
		if err != nil || f.NeedsData() || f.Matches(&event) != want {
			t.Errorf("%s want %t: %v", expr, want, err)
		}
	}
	for _, address := range []string{"", "unix-socket", "2001:db8::1", "host:99999", "host:0"} {
		event.Source = &capture.Endpoint{Address: address}
		for expr, want := range map[string]bool{
			`source.ip == "2001:db8::1"`: address == "2001:db8::1",
			`source.ip != "192.0.2.1"`:   address == "2001:db8::1",
			"source.port == 0":           address == "host:0",
			"source.port != 0":           false,
		} {
			f, err := ParseDisplayFilter(expr)
			if err != nil || f.Matches(&event) != want {
				t.Errorf("%s on %q: %v", expr, address, err)
			}
		}
	}
	event.Source = nil
	f, err := ParseDisplayFilter(`source.port != 1 or source.ip != "127.0.0.1" or source.address != "x"`)
	if err != nil || f.Matches(&event) {
		t.Fatalf("missing endpoint: %v", err)
	}
}

func TestInvalidEndpointFilters(t *testing.T) {
	for _, expr := range []string{
		`source.ip == "not-an-ip"`, `destination.ip contains "::1"`, `source.port == 65536`,
		`destination.port == -1`, `source.port == "80"`, `source.address > "x"`,
	} {
		if _, err := ParseDisplayFilter(expr); err == nil {
			t.Errorf("accepted %s", expr)
		}
	}
}
