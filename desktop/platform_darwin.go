package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/wailsapp/wails/v2/pkg/options"
	"golang.org/x/sys/unix"
)

func configurePlatform(_ *options.App, _ string) {
	// Finder launches do not normally inherit Homebrew's shell PATH.
	includePowerShellPath([]string{"/opt/homebrew/bin/pwsh", "/usr/local/bin/pwsh"})
}

func includePowerShellPath(candidates []string) {
	if _, err := exec.LookPath("pwsh"); err == nil {
		return
	}
	for _, candidate := range candidates {
		if _, err := exec.LookPath(candidate); err == nil {
			_ = os.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+filepath.Dir(candidate))
			return
		}
	}
}

func executableName(name string) string { return name }

func configureTask(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func publish(source, target string) error {
	return unix.RenamexNp(source, target, unix.RENAME_EXCL)
}

func interrupt(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid task process ID %d", pid)
	}
	return unix.Kill(-pid, unix.SIGINT)
}
