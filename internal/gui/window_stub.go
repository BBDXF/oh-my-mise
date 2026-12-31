//go:build !gui && !windows

package gui

import "fmt"

func openWindow(string, string) error {
	return fmt.Errorf("%w: this build has no web view (build with -tags gui)", ErrNoNative)
}
