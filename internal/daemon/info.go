// Package daemon: discovery of a running omm daemon (daemon.json), the HTTP client the CLI uses to
// forward commands to it, and process start/stop helpers.
package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/config"
)

// Info is what a running daemon publishes in $OMM_HOME/daemon.json (mode 0600: it holds the API token).
type Info struct {
	PID     int       `json:"pid"`
	Addr    string    `json:"addr"`
	Token   string    `json:"token"`
	Started time.Time `json:"started"`
}

func InfoPath() string { return filepath.Join(config.Home(), "daemon.json") }
func LogPath() string  { return filepath.Join(config.Home(), "daemon.log") }

func WriteInfo(i Info) error {
	if err := os.MkdirAll(config.Home(), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(i, "", " ")
	return os.WriteFile(InfoPath(), b, 0o600)
}

func ReadInfo() (Info, bool) {
	var i Info
	b, err := os.ReadFile(InfoPath())
	if err != nil || json.Unmarshal(b, &i) != nil || i.Addr == "" {
		return Info{}, false
	}
	return i, true
}

func RemoveInfo() { _ = os.Remove(InfoPath()) }

// Running returns the daemon info if its API answers (a stale daemon.json is removed).
func Running() (Info, bool) {
	i, ok := ReadInfo()
	if !ok {
		return Info{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+i.Addr+"/api/health", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		RemoveInfo()
		return Info{}, false
	}
	resp.Body.Close()
	return i, resp.StatusCode == 200
}
