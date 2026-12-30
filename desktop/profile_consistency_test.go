package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
)

func TestDesktopProfileSelectionAcrossCommands(t *testing.T) {
	p := bedrockprofile.BundledProfile()
	dir := os.Getenv("BDP_DESKTOP_BIN")
	if dir == "" {
		t.Skip("the desktop build supplies the bundled CLI")
	}
	d := Desktop{dir: dir}
	config := t.TempDir()
	for _, command := range []string{"run", "golem network", "golem mcp"} {
		cmd, err := d.command(Request{Command: command, BedrockVersion: p.ID, Args: []string{"--help"}})
		if err != nil {
			t.Fatal(err)
		}
		if len(cmd.Args) < 3 || cmd.Args[1] != "--bedrock-version="+p.ID {
			t.Fatalf("%s: profile not forwarded: %v", command, cmd.Args)
		}
		cmd.Env = append(os.Environ(), "APPDATA="+config, "XDG_CONFIG_HOME="+config, "HOME="+config)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s selected profile: %v, %s", command, err, output)
		}
		capturePath := filepath.Join(config, strings.ReplaceAll(command, " ", "-")+"-capture")
		cmd, err = d.command(Request{Command: command, BedrockVersion: "unsupported", Args: []string{"--capture", capturePath}})
		if err != nil {
			t.Fatal(err)
		}
		cmd.Env = append(os.Environ(), "APPDATA="+config, "XDG_CONFIG_HOME="+config, "HOME="+config)
		output, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 2 || !strings.Contains(string(output), "unsupported Bedrock version") {
			t.Fatalf("%s unsupported profile: %v, %s", command, err, output)
		}
		if _, err := os.Stat(capturePath); !os.IsNotExist(err) {
			t.Fatalf("%s created capture for unsupported profile: %v", command, err)
		}
	}
}
