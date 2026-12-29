package main

import (
	"fmt"
	"os/exec"
	"syscall"

	"github.com/wailsapp/wails/v2/pkg/options"
	"golang.org/x/sys/unix"
)

func configurePlatform(_ *options.App, _ string) {}

func executableName(name string) string { return name }

func configureTask(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func publish(source, target string) error {
	return unix.Renameat2(unix.AT_FDCWD, source, unix.AT_FDCWD, target, unix.RENAME_NOREPLACE)
}

func interrupt(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid task process ID %d", pid)
	}
	return unix.Kill(-pid, unix.SIGINT)
}
