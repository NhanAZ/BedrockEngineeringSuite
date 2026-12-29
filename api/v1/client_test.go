package v1

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("BES_SDK_FIXTURE") == "1" {
		if os.Getenv("BES_SDK_WAIT") == "1" {
			time.Sleep(time.Minute)
		}
		var want []string
		if err := json.Unmarshal([]byte(os.Getenv("BES_SDK_ARGS")), &want); err != nil || !reflect.DeepEqual(want, os.Args[1:]) {
			os.Exit(90)
		}
		input, err := io.ReadAll(os.Stdin)
		if err != nil || string(input) != os.Getenv("BES_SDK_INPUT") {
			os.Exit(91)
		}
		_, _ = io.WriteString(os.Stdout, os.Getenv("BES_SDK_OUTPUT"))
		_, _ = io.WriteString(os.Stderr, "private diagnostic")
		if os.Getenv("BES_SDK_FAIL") == "1" {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fixtureClient(t *testing.T, args []string, input, output string, fail bool) *Client {
	t.Helper()
	t.Setenv("BES_SDK_FIXTURE", "1")
	data, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("BES_SDK_ARGS", string(data))
	t.Setenv("BES_SDK_INPUT", input)
	t.Setenv("BES_SDK_OUTPUT", output)
	if fail {
		t.Setenv("BES_SDK_FAIL", "1")
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	client, err := New(executable)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestVerifyAndAnalyzeContracts(t *testing.T) {
	t.Run("failed verification retains result", func(t *testing.T) {
		client := fixtureClient(t, []string{"verify", "capture"}, "",
			`{"capture_id":"fixture","status":"closed","events":2,"blobs":1,"issues":["bad blob"]}`, true)
		result, err := client.Verify(t.Context(), "capture")
		var command *CommandError
		if !errors.As(err, &command) || command.ExitCode != 1 || command.Diagnostics != "private diagnostic" ||
			result.Events != 2 || len(result.Issues) != 1 || strings.Contains(err.Error(), "private diagnostic") {
			t.Fatalf("result=%+v error=%v", result, err)
		}
	})
	t.Run("analysis", func(t *testing.T) {
		client := fixtureClient(t, []string{"analyze", "capture"}, "",
			`{"schema":"bedrockdebugproxy.capture.v1","capture_id":"fixture","observed_events":3,"complete":true}`, false)
		result, err := client.Analyze(t.Context(), "capture")
		if err != nil || result.Schema != CaptureSchema || result.ObservedEvents != 3 || !result.Complete {
			t.Fatalf("result=%+v error=%v", result, err)
		}
	})
	t.Run("unknown schema", func(t *testing.T) {
		client := fixtureClient(t, []string{"analyze", "capture"}, "", `{"schema":"future"}`, false)
		if _, err := client.Analyze(t.Context(), "capture"); err == nil {
			t.Fatal("accepted an unknown schema")
		}
	})
}

func TestNetworkContract(t *testing.T) {
	args := []string{"--bedrock-version", "stable-1.2.3", "golem", "network", "--server", "localhost:19132", "--follow-transfers=false", "--auth", "none"}
	input := "{\"op\":\"report\",\"id\":\"r\"}\n{\"op\":\"quit\"}\n"
	output := "{\"schema\":\"" + NetworkSchema + "\",\"id\":\"connect\",\"ok\":true}\n" +
		"{\"schema\":\"" + NetworkSchema + "\",\"id\":\"r\",\"ok\":false,\"error\":\"failed\"}\n"
	client := fixtureClient(t, args, input, output, true)
	responses, err := client.Network(t.Context(), NetworkOptions{
		Server: "localhost:19132", Profile: ProfileSelection{ID: "stable-1.2.3"}, AuthMode: "none",
	}, []NetworkRequest{{Op: Report, ID: "r"}, {Op: Quit}})
	var responseErr *ResponseError
	var commandErr *CommandError
	if len(responses) != 2 || !errors.As(err, &responseErr) || responseErr.ID != "r" ||
		!errors.As(err, &commandErr) || commandErr.ExitCode != 1 {
		t.Fatalf("responses=%+v error=%v", responses, err)
	}
}

func TestNetworkSelectionAndCancellation(t *testing.T) {
	client, err := New("unused")
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []ProfileSelection{{}, {ID: "stable-1", CurrentDefault: true}} {
		if _, err := client.Network(t.Context(), NetworkOptions{Server: "local", Profile: profile}, nil); err == nil {
			t.Fatal("accepted ambiguous selection")
		}
	}
	if _, err := client.Network(t.Context(), NetworkOptions{Server: "local", Profile: ProfileSelection{CurrentDefault: true}},
		[]NetworkRequest{{Op: "unknown"}}); err == nil {
		t.Fatal("accepted unknown operation")
	}
	client = fixtureClient(t, []string{"verify", "capture"}, "", "", false)
	t.Setenv("BES_SDK_WAIT", "1")
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := client.Verify(ctx, "capture"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestOutputLimit(t *testing.T) {
	b := &boundedBuffer{limit: 2}
	if _, err := b.Write([]byte("ab")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Write([]byte("c")); err == nil {
		t.Fatal("accepted output over the limit")
	}
}
