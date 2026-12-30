//go:build darwin && cgo

package main

/*
#cgo LDFLAGS: -framework UniformTypeIdentifiers
*/
import "C"

// Wails references UTType on macOS. Link its framework for the application
// and test binaries.
