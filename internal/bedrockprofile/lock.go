package bedrockprofile

import (
	"fmt"
	"os"
	"path/filepath"
)

// The lock file remains in place. The operating system releases its lock when
// the process exits, including after a crash.
func lockRuntimeRoot(root string) (func(), error) {
	if root == "" {
		return nil, fmt.Errorf("runtime root is required")
	}
	info, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("runtime root must be a directory")
	}
	path := filepath.Join(root, ".lock")
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("runtime lock must be a regular file")
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	release, err := lockFile(f)
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("runtime profile manager is busy: %w", err)
	}
	return func() {
		release()
		_ = f.Close()
	}, nil
}
