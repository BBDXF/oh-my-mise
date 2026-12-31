package daemon

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"time"
)

func pid() int { return os.Getpid() }

// Start launches `omm serve` detached, logging to daemon.log, and waits until it answers.
func Start(args ...string) (Info, error) {
	if i, ok := Running(); ok {
		return i, fmt.Errorf("already running (pid %d)", i.PID)
	}
	exe, err := os.Executable()
	if err != nil {
		return Info{}, err
	}
	logf, err := os.OpenFile(LogPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return Info{}, err
	}
	defer logf.Close()
	cmd := exec.Command(exe, append([]string{"serve"}, args...)...)
	cmd.Stdout, cmd.Stderr = logf, logf
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return Info{}, err
	}
	_ = cmd.Process.Release()
	for i := 0; i < 50; i++ {
		time.Sleep(100 * time.Millisecond)
		if info, ok := Running(); ok {
			return info, nil
		}
	}
	return Info{}, fmt.Errorf("daemon did not come up; see %s", LogPath())
}

// Stop asks the daemon to exit and waits for daemon.json to disappear.
func Stop() error {
	i, ok := Running()
	if !ok {
		return fmt.Errorf("daemon is not running")
	}
	// graceful first (same on every OS, lets the daemon clean up); signal/kill only if the API refuses
	c := &Client{Info: i, HTTP: &http.Client{Timeout: 3 * time.Second}}
	if err := c.do(context.Background(), http.MethodPost, "/api/shutdown", map[string]any{}, nil); err != nil {
		p, perr := os.FindProcess(i.PID)
		if perr != nil {
			return perr
		}
		if err := terminate(p); err != nil {
			return err
		}
	}
	for k := 0; k < 50; k++ {
		time.Sleep(100 * time.Millisecond)
		if _, ok := ReadInfo(); !ok {
			return nil
		}
	}
	return fmt.Errorf("daemon (pid %d) did not exit in time", i.PID)
}
