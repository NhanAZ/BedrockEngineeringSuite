package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/buildinfo"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/terminal"
)

const runtimeWorkerEnv = "BES_RUNTIME_WORKER"

const (
	workerProfileEnv = "BES_RUNTIME_PROFILE_ID"
	workerIDEnv      = "BES_RUNTIME_ID"
	workerDecoderEnv = "BES_RUNTIME_DECODER_REVISION"
)

func currentProfileProvenance() bedrockprofile.Provenance {
	p := bedrockprofile.BundledProfile()
	result := bedrockprofile.Provenance{
		ProfileID: p.ID, GameVersion: p.GameVersion, Protocol: p.Protocol,
		RuntimeID: p.RuntimeID, DecoderRevision: buildRevision(),
	}
	if os.Getenv(runtimeWorkerEnv) == "1" {
		// The host supplies the verified installed runtime identity. Older
		// hosts may omit it, in which case the identity remains unknown.
		result.RuntimeID = ""
		result.DecoderRevision = ""
		if os.Getenv(workerProfileEnv) == p.ID && os.Getenv(workerIDEnv) != "" {
			result.RuntimeID = os.Getenv(workerIDEnv)
			if validBuildRevision(os.Getenv(workerDecoderEnv)) {
				result.DecoderRevision = os.Getenv(workerDecoderEnv)
			}
		}
	}
	return result
}

func validBuildRevision(revision string) bool {
	if len(revision) != 40 && len(revision) != 64 {
		return false
	}
	_, err := hex.DecodeString(revision)
	return err == nil && revision == strings.ToLower(revision)
}

func buildRevision() string {
	if validBuildRevision(buildinfo.Commit) {
		return buildinfo.Commit
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		var revision, modified string
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				revision = setting.Value
			case "vcs.modified":
				modified = setting.Value
			}
		}
		if modified == "false" && validBuildRevision(revision) {
			return revision
		}
	}
	return ""
}

func runInstalledIfPreferred(selection string, args []string, stdout, stderr io.Writer) (int, bool) {
	if os.Getenv(runtimeWorkerEnv) == "1" {
		return 0, false
	}
	key, err := bedrockprofile.PublisherKey()
	if err != nil {
		return 0, false
	}
	root, err := bedrockprofile.RuntimeRoot()
	if err != nil {
		terminal.Log(stderr, "ERROR", "Locate installed runtimes - %v", err)
		return 1, true
	}
	resolved, err := bedrockprofile.ResolveFromRoot(root, selection, key)
	if errors.Is(err, bedrockprofile.ErrUnsupportedVersion) {
		return 0, false
	}
	if err != nil {
		terminal.Log(stderr, "ERROR", "Verify installed runtime - %v", err)
		return 1, true
	}
	return runVerifiedRuntime(resolved, args, stdout, stderr), true
}

func runSelectedRuntime(selection string, args []string, stdout, stderr io.Writer) int {
	unsupported := func() int {
		terminal.Log(stderr, "ERROR", "%v: %q", bedrockprofile.ErrUnsupportedVersion, selection)
		return 2
	}
	// A worker must recognize its own pinned profile. Never recursively launch
	// the same installation if its compiled profile disagrees with the manifest.
	if os.Getenv(runtimeWorkerEnv) == "1" {
		return unsupported()
	}
	key, err := bedrockprofile.PublisherKey()
	if err != nil {
		return unsupported()
	}
	root, err := bedrockprofile.RuntimeRoot()
	if err != nil {
		terminal.Log(stderr, "ERROR", "Locate installed runtimes - %v", err)
		return 1
	}
	resolved, err := bedrockprofile.ResolveFromRoot(root, selection, key)
	if errors.Is(err, bedrockprofile.ErrUnsupportedVersion) {
		return unsupported()
	}
	if err != nil {
		terminal.Log(stderr, "ERROR", "Verify installed runtime - %v", err)
		return 1
	}
	return runVerifiedRuntime(resolved, args, stdout, stderr)
}

func runVerifiedRuntime(resolved bedrockprofile.Resolved, args []string, stdout, stderr io.Writer) int {
	if err := checkRuntimeProfile(resolved); err != nil {
		terminal.Log(stderr, "ERROR", "Check installed runtime profile - %v", err)
		return 1
	}
	// The worker must recognize the exact profile ID, including its channel.
	workerArgs := append([]string{"--bedrock-version=" + resolved.Profile.ID}, args...)
	return runRuntime(resolved.Executable, workerArgs, stdout, stderr,
		workerProfileEnv+"="+resolved.Profile.ID, workerIDEnv+"="+resolved.Runtime.ID,
		workerDecoderEnv+"="+resolved.Runtime.DecoderRevision)
}

// Check the verified worker's compiled profile before it can open a session.
func checkRuntimeProfile(r bedrockprofile.Resolved) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// #nosec G204,G702 -- The executable was verified by ResolveFromRoot.
	cmd := exec.CommandContext(ctx, r.Executable, "--bedrock-version="+r.Profile.ID, "version")
	cmd.Env = append(os.Environ(), runtimeWorkerEnv+"=1")
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("query worker version: %w", err)
	}
	want := runtimeProfileDescription(r.Profile)
	if !strings.HasSuffix(strings.TrimSpace(string(output)), want) {
		return fmt.Errorf("worker does not identify as %s", want)
	}
	return nil
}

func runtimeProfileDescription(p bedrockprofile.Profile) string {
	return fmt.Sprintf("Bedrock %s protocol %d, profile %s (%s)", p.GameVersion, p.Protocol, p.ID, p.Channel)
}

// runRuntime starts one verified worker for the entire command. Console
// interrupts remain available to the worker so it can close its capture.
func runRuntime(executable string, args []string, stdout, stderr io.Writer, identity ...string) int {
	// #nosec G204,G702 -- The caller verifies the signed suite executable; arguments are passed without a shell.
	cmd := exec.CommandContext(context.Background(), executable, args...)
	cmd.Env = append(os.Environ(), runtimeWorkerEnv+"=1")
	cmd.Env = append(cmd.Env, identity...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(interrupt)
	if err := cmd.Start(); err != nil {
		terminal.Log(stderr, "ERROR", "Start installed runtime - %v", err)
		return 1
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case err := <-done:
			if err == nil {
				return 0
			}
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() >= 0 {
				return exit.ExitCode()
			}
			terminal.Log(stderr, "ERROR", "Installed runtime stopped - %v", err)
			return 1
		case sig := <-interrupt:
			// Windows delivers console interrupts to the worker directly.
			_ = cmd.Process.Signal(sig)
		}
	}
}
