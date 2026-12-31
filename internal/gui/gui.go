// Package gui shows the Web GUI in a native window (system web view), falling back to the default browser.
//
//   - Windows: WebView2 (pure Go, no cgo; the runtime ships with Windows 10/11 and Edge).
//   - Linux/macOS: webview (cgo) when built with `-tags gui` (needs webkit2gtk-4.1 + gtk3 headers on Linux).
//   - Otherwise, or when no web view is available at run time: the default browser.
package gui

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/daemon"
)

// ErrNoNative means this build/machine cannot show a native window.
var ErrNoNative = fmt.Errorf("native window unavailable")

// Run opens the GUI: it uses a running daemon, or serves in-process for the lifetime of the window.
// logf receives status lines.
func Run(ctx context.Context, version string, logf func(string, ...any)) error {
	info, owned, stop, err := ensureServer(ctx, version, logf)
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

func ensureServer(ctx context.Context, version string, logf func(string, ...any)) (info daemon.Info, owned bool, stop func(), err error) {
	if i, ok := daemon.Running(); ok {
		return i, false, func() {}, nil
	}
	sctx, cancel := context.WithCancel(ctx)
	errc := make(chan error, 1)
	go func() { errc <- daemon.Run(sctx, version, "127.0.0.1:0", logf) }()
	for i := 0; i < 100; i++ {
		select {
		case e := <-errc:
			cancel()
			return info, false, nil, e
		case <-time.After(100 * time.Millisecond):
		}
		if in, ok := daemon.Running(); ok {
			// daemon.json is removed by Run when sctx ends
			return in, true, func() { cancel(); <-errc }, nil
		}
	}
	cancel()
	return info, false, nil, fmt.Errorf("the embedded server did not start")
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
