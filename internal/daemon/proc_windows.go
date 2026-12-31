//go:build windows

package daemon

import (
	"os"
	"os/exec"
	"syscall"
)

const (
	detachedProcess  = 0x00000008
	createNewProcGrp = 0x00000200
)

func detach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | createNewProcGrp, HideWindow: true}
}

// Windows has no SIGTERM for detached processes; the daemon removes daemon.json itself only on a clean
// exit, so Kill is the portable choice (daemon.json is then cleaned by the next Running() check).
func terminate(p *os.Process) error { return p.Kill() }
