//go:build !windows

package daemon

import "os/exec"

func runShell(cmd string) error { return exec.Command("sh", "-c", cmd).Run() }
