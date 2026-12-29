package analysis

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

func TestTypedDisplayData(t *testing.T) {
	event := capture.Event{Kind: "packet.decoded", Data: json.RawMessage(
		`{"fields":{"a/b":{"~key":[null,true,9007199254740993,1.25,"hello world",{"x":1}]},"empty":[]}}`)}
	for expr, want := range map[string]bool{
		`exists("/fields/a~1b/~0key/0")`:                                     true,
		`missing("/fields/a~1b/~0key/06")`:                                   true,
		`field("/fields/a~1b/~0key/0") == null`:                              true,
		`field("/fields/a~1b/~0key/1") == true`:                              true,
		`field("/fields/a~1b/~0key/2") > 9007199254740992`:                   true,
		`field("/fields/a~1b/~0key/3") == 1.250e0`:                           true,
		`field("/fields/a~1b/~0key/4") contains "world"`:                     true,
		`field("/fields/a~1b/~0key") contains 9007199254740993`:              true,
		`field("/fields/a~1b/~0key") contains null`:                          true,
		`length("/fields/a~1b/~0key") >= 6 and length("/fields/empty") == 0`: true,
		`field("/fields/a~1b/~0key/1") != "true"`:                            false,
		`field("/fields/a~1b/~0key/2") == 9007199254740992`:                  false,
		`field("/fields/absent") != null`:                                    false,
		`length("/fields/a~1b") == 1`:                                        false,
		`kind == "packet.decoded" and exists("") and not missing("/fields")`: true,
	} {
		filter, err := ParseDisplayFilter(expr)
		if err != nil || !filter.NeedsData() || filter.Matches(&event) != want {
			t.Errorf("%s want %t, error %v", expr, want, err)
		}
	}
	for _, raw := range []string{"", "{", "null trailing", strings.Repeat(" ", maxFilterData+1)} {
		event.Data = json.RawMessage(raw)
		for _, expr := range []string{`missing("/x")`, `exists("")`, `field("/x") == null`} {
			filter, err := ParseDisplayFilter(expr)
			if err != nil || filter.Matches(&event) {
				t.Fatalf("invalid data matched %s: %v", expr, err)
			}
		}
	}
}

func TestInvalidTypedDisplayData(t *testing.T) {
	for _, expr := range []string{
		`exists("bad")`, `exists("/~2")`, `missing("/~")`, `field("/x") > "abc"`,
		`field("/x") < true`, `field("/x") >= null`, `length("/x") == -1`,
		`length("/x") contains 1`, `length("/x") == "1"`, `field("/x") == 1e99999999`,
		`field("/x") == []`, `field("/x") == {}`, `exists("/x") == true`,
		`field("/x") == invalid`, `exists("/` + strings.Repeat("x", maxPointerBytes) + `")`,
		`exists("` + strings.Repeat("/x", maxPointerDepth+1) + `")`,
	} {
		if _, err := ParseDisplayFilter(expr); err == nil {
			t.Errorf("accepted %s", expr)
		}
	}
	filter, err := ParseDisplayFilter("failed or id == 0x13")
	if err != nil || filter.NeedsData() {
		t.Fatalf("metadata filter: %v", err)
	}
}

func TestLargeTypedDisplayArray(t *testing.T) {
	event := capture.Event{Data: json.RawMessage(`{"items":[` + strings.Repeat("0,", 20000) + `42]}`)}
	for _, expr := range []string{`length("/items") == 20001`, `field("/items/20000") == 42`} {
		filter, err := ParseDisplayFilter(expr)
		if err != nil || !filter.Matches(&event) {
			t.Fatalf("%s: %v", expr, err)
		}
	}
}
