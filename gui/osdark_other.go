//go:build !linux

package main

// watchOSTheme has no desktop color scheme source outside Linux; the window
// stays dark.
func watchOSTheme(onChange func(dark bool)) (dark bool, stop func()) {
	return true, func() {}
}
