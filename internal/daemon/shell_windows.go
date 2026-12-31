//go:build windows

package daemon

import (
	"os/exec"
	"syscall"
)

func runShell(cmd string) error {
	c := exec.Command("cmd")
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `/C ` + cmd}
	return c.Run()
}
