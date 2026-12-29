//go:build !windows && !unix

package bedrockprofile

import (
	"errors"
	"os"
)

func lockFile(_ *os.File) (func(), error) {
	return nil, errors.New("runtime management is unsupported on this platform")
}
