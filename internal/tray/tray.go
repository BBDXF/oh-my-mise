// Package tray is the system-tray front end of omm-gui: an icon with a menu (open the GUI, refresh caches,
// check for a new omm, quit). The window itself is a separate process (`omm-gui --window <url>`), which keeps the
// tray and the web view on their own main threads on every OS and lets the window be closed without ending
// the tray. Windows and Linux (StatusNotifierItem over D-Bus) need no cgo; macOS does.
package tray

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"

	"fyne.io/systray"
	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/daemon"
	"github.com/BBDXF/oh-my-mise/internal/gui"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/selfupdate"
)

type Options struct {
	Version string
	Logf    func(string, ...any)
	// OpenOnStart opens the window as soon as the tray is up.
	OpenOnStart bool
}

// fallbackIconName is a freedesktop-standard icon name present in essentially every icon theme
// (hicolor ships it). We also set the IconName property in addition to the custom IconPixmap, because
// hosts that prefer IconName (XFCE's libsystray, MATE, ...) otherwise draw a blank slot for our
// code-generated icon while hosts that read IconPixmap still show the custom icon.
const fallbackIconName = "application-x-executable"

// Run blocks until the user picks "退出" (or the process is interrupted). The web is served by a real
// `omm` server: an existing daemon is reused, otherwise a short-lived `omm serve` child is started and
// stopped with this process (an existing daemon is left running).
func Run(ctx context.Context, o Options) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	_, owned, stop, err := gui.EnsureServer(ctx, o.Version, o.Logf)
	if err != nil {
		if o.Logf != nil {
			o.Logf("start the omm server: %v", err)
		}
		owned, stop = false, func() {} // tray still runs; window/refresh will report "server not ready"
	}
	t := &trayApp{exe: exe, o: o, ctx: ctx, cancel: cancel}
	var stopOnce sync.Once
	systray.Run(t.onReady, func() {
		cancel()
		if owned {
			stopOnce.Do(stop)
		}
	})
	return nil
}

type trayApp struct {
	exe    string
	o      Options
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
	win    *exec.Cmd
}

func (t *trayApp) onReady() {
	png := iconPNG(32)
	if runtime.GOOS == "windows" {
		systray.SetIcon(icoFromPNG(png, 32))
	} else {
		systray.SetIcon(png)
		// Some SNI hosts (XFCE's libsystray, MATE, GNOME without an icon pixmap
		// renderer) prefer IconName over IconPixmap and draw a blank slot for a
		// pixmap-only icon. Set a standard theme icon name as a fallback so those
		// hosts still show something; hosts that honour IconPixmap keep our own icon.
		systray.SetIconName(fallbackIconName)
	}
	systray.SetTitle("omm")
	systray.SetTooltip("oh-my-mise " + t.o.Version)

	open := systray.AddMenuItem("打开界面", "Open the omm window")
	refreshItem := systray.AddMenuItem("刷新缓存", "Refresh package indexes now")
	update := systray.AddMenuItem("检查 omm 更新", "Look for a newer omm release")
	systray.AddSeparator()
	quit := systray.AddMenuItem("退出", "Stop omm")

	go func() {
		if t.o.OpenOnStart {
			t.openWindow()
		}
		for {
			select {
			case <-open.ClickedCh:
				t.openWindow()
			case <-refreshItem.ClickedCh:
				go t.refresh(refreshItem)
			case <-update.ClickedCh:
				go t.checkUpdate(update)
			case <-quit.ClickedCh:
				t.cancel()
				systray.Quit()
				return
			case <-t.ctx.Done():
				return
			}
		}
	}()
}

func (t *trayApp) logf(f string, a ...any) {
	if t.o.Logf != nil {
		t.o.Logf(f, a...)
	}
}

// openWindow starts `omm-gui --window <login url>` unless a window of ours is still open.
func (t *trayApp) openWindow() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.win != nil && t.win.ProcessState == nil {
		return // already open
	}
	info, ok := waitInfo(t.ctx)
	if !ok {
		t.logf("server is not ready")
		return
	}
	cmd := exec.Command(t.exe, "--window", info.LoginURL())
	if err := cmd.Start(); err != nil {
		t.logf("cannot open window: %v", err)
		return
	}
	t.win = cmd
	go func() { _ = cmd.Wait() }()
}

func waitInfo(ctx context.Context) (daemon.Info, bool) {
	for i := 0; i < 50; i++ {
		if in, ok := daemon.Running(); ok {
			return in, true
		}
		select {
		case <-ctx.Done():
			return daemon.Info{}, false
		case <-sleep():
		}
	}
	return daemon.Info{}, false
}

func (t *trayApp) refresh(item *systray.MenuItem) {
	item.Disable()
	defer item.Enable()
	in, ok := daemon.Running()
	if !ok {
		return
	}
	item.SetTitle("刷新缓存（进行中…）")
	c := &daemon.Client{Info: in, HTTP: httpClient()}
	err := c.Submit(t.ctx, "/api/update", map[string]any{"items": []string{}}, io.Discard)
	if err != nil {
		item.SetTitle("刷新缓存（失败）")
		t.logf("refresh: %v", err)
		return
	}
	item.SetTitle("刷新缓存（已完成）")
}

func (t *trayApp) checkUpdate(item *systray.MenuItem) {
	cfg, _ := config.Load()
	tag, newer, err := selfupdate.Check(t.ctx, selfupdate.Options{Repo: os.Getenv("OMM_UPDATE_REPO"), Current: t.o.Version, Rewrite: refresh.Rewriter(cfg)})
	switch {
	case err != nil:
		item.SetTitle("检查 omm 更新（失败）")
		t.logf("update check: %v", err)
	case newer:
		item.SetTitle(fmt.Sprintf("有新版本 %s（运行 omm self-update）", tag))
	default:
		item.SetTitle("已是最新版 (" + tag + ")")
	}
}
