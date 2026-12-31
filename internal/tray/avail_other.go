//go:build !linux

package tray

// Available: Windows and macOS always have a notification area / menu bar.
func Available() bool { return true }
