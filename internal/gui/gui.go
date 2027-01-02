// Package gui shows the Web GUI in a native window (system web view), falling back to the default browser.
//
//   - Windows: WebView2 (pure Go, no cgo; the runtime ships with Windows 10/11 and Edge).
//   - Linux/macOS: webview (cgo) when built with `-tags gui` (needs webkit2gtk-4.1 + gtk3 headers on Linux).
//   - Otherwise, or when no web view is available at run time: the default browser.
//
// The GUI never serves the web content itself: it connects to a real `omm` server (a running daemon,
// or one it starts as a short-lived child for the window's lifetime), so it always shows exactly what
// `omm serve` / `omm daemon` would serve, no matter how old this omm-gui binary is.
package gui

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/daemon"
)

// ErrNoNative means this build/machine cannot show a native window.
var ErrNoNative = fmt.Errorf("native window unavailable")

// Run opens the GUI: it uses a running daemon, or starts an `omm` server as a child for the lifetime
// of the window (and removes it afterwards). logf receives status lines.
func Run(ctx context.Context, version string, logf func(string, ...any)) error {
	info, owned, stop, err := EnsureServer(ctx, version, logf)
	if err != nil {
		return err
	}
	defer stop()
	url := info.LoginURL()
	if err := openWindow(url, "oh-my-mise"); err != nil {
		logf("%v; opening the default browser instead", err)
		if err := OpenBrowser(url); err != nil {
			return fmt.Errorf("cannot open a browser: %w (open %s yourself)", err, url)
		}
		if owned { // no window to wait for: keep serving until interrupted
			logf("serving at %s (Ctrl+C to stop)", info.Addr)
			<-ctx.Done()
		}
	}
	return nil
}

// EnsureServer returns a live `omm` server for the GUI to show. It prefers a running daemon; when none
// is running it starts `omm serve` as a child process for this GUI's lifetime, so the content is always
// the `omm` binary's own (never a copy embedded in this process).
//
// owned=false when an existing daemon was reused (stop is a no-op); owned=true when a child was started.
func EnsureServer(ctx context.Context, version string, logf func(string, ...any)) (info daemon.Info, owned bool, stop func(), err error) {
	if i, ok := daemon.Running(); ok {
		return i, false, func() {}, nil
	}
	return spawnOmmServer(ctx, logf)
}

// spawnOmmServer starts `omm serve --addr 127.0.0.1:0` as a child (random free port, exactly like a
// foreground server would use) and waits until it publishes daemon.json with its PID.
func spawnOmmServer(ctx context.Context, logf func(string, ...any)) (daemon.Info, bool, func(), error) {
	bin, err := ommBinary()
	if err != nil {
		return daemon.Info{}, false, nil, err
	}
	cmd := exec.Command(bin, "serve", "--addr", "127.0.0.1:0")
	if logf != nil {
		pr, pw := io.Pipe()
		cmd.Stdout, cmd.Stderr = pw, pw
		go func() { // surface the child's own diagnostics (a failed start, a proxy warning, ...)
			defer pr.Close()
			b, _ := io.ReadAll(pr)
			if s := string(b); len(s) > 0 {
				logf("%s", s)
			}
		}()
	} else {
		cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	}
	if err := cmd.Start(); err != nil {
		return daemon.Info{}, false, nil, fmt.Errorf("start %s: %w", bin, err)
	}
	stop := func() {
		if cur, ok := daemon.Running(); ok && cur.PID == cmd.Process.Pid {
			_ = daemon.Stop() // graceful: POST /api/shutdown, fallback to signal
		}
		_ = cmd.Process.Kill() // no-op if already gone; the child never outlives the window
		_ = cmd.Wait()
	}
	for i := 0; i < 100; i++ {
		if cur, ok := daemon.Running(); ok && cur.PID == cmd.Process.Pid {
			if logf != nil {
				logf("omm server running (pid %d, http://%s)", cur.PID, cur.Addr)
			}
			return cur, true, stop, nil
		}
		select {
		case <-ctx.Done():
			stop()
			return daemon.Info{}, false, nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	stop()
	return daemon.Info{}, false, nil, fmt.Errorf("%s did not come up; run `omm serve` to see the error", bin)
}

// ommBinary finds the `omm` companion binary: a sibling of this executable, or on PATH.
func ommBinary() (string, error) {
	name := "omm"
	if runtime.GOOS == "windows" {
		name = "omm.exe"
	}
	exe, err := os.Executable()
	if err == nil {
		p := filepath.Join(filepath.Dir(exe), name)
		if st, serr := os.Stat(p); serr == nil && !st.IsDir() {
			return p, nil
		}
	}
	if p, perr := exec.LookPath(name); perr == nil {
		return p, nil
	}
	return "", fmt.Errorf("cannot find the %s binary next to this executable or on PATH", name)
}

// OpenBrowser opens url with the OS default handler.
func OpenBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}

// Window shows url in a native window only (no server); used by `omm-gui --window <url>`.
func Window(url string) error { return openWindow(url, "oh-my-mise") }
