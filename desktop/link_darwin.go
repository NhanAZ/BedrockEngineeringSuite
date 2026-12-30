//go:build darwin && cgo

package main

// Wails references UTType on macOS. Link its framework for the application
// and test binaries.
/*
#cgo LDFLAGS: -framework UniformTypeIdentifiers
*/
import "C"
