//go:build linux || darwin

package main

import "testing"

func prepareCaptureSmoke(t *testing.T) bool {
	t.Helper()
	return true
}
