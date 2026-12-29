package main

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/wailsapp/wails/v2/pkg/options"
	windowOptions "github.com/wailsapp/wails/v2/pkg/options/windows"
	"golang.org/x/sys/windows"
)

func configurePlatform(app *options.App, root string) {
	app.Windows = &windowOptions.Options{Theme: windowOptions.Dark, WebviewUserDataPath: filepath.Join(root, "WebView")}
}

func executableName(name string) string { return name + ".exe" }

func configureTask(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_CONSOLE}
}

// A same-directory move without replacement never overwrites a file.
func publish(source, target string) error {
	from, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, 0)
}

// Each child owns a new hidden console. Never broadcast to an inherited console.
func interrupt(pid int) (result error) {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	if ok, _, err := kernel.NewProc("AttachConsole").Call(uintptr(pid)); ok == 0 {
		return fmt.Errorf("attach to task console: %w", err)
	}
	defer func() {
		if ok, _, err := kernel.NewProc("FreeConsole").Call(); ok == 0 {
			result = errors.Join(result, fmt.Errorf("detach from task console: %w", err))
		}
	}()
	if ok, _, err := kernel.NewProc("SetConsoleCtrlHandler").Call(0, 1); ok == 0 {
		return err
	}
	return windows.GenerateConsoleCtrlEvent(windows.CTRL_C_EVENT, 0)
}
