//go:build !windows

package pathenv

import "fmt"

func ApplyWindows(bool, []string, map[string]string) error { return fmt.Errorf("Windows only") }
