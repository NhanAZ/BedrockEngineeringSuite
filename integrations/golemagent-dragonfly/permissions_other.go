//go:build !windows

package dragonflyagent

import (
	"errors"
	"os"
)

func privateDirectory(path string) error {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("mailbox must be a directory, not a link")
	}
	return os.Chmod(path, 0o700)
}
