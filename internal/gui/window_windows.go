//go:build windows

package gui

import (
	"fmt"

	"github.com/jchv/go-webview2"
)

func openWindow(url, title string) error {
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus:     true,
		WindowOptions: webview2.WindowOptions{Title: title, Width: 1180, Height: 780, Center: true},
	})
	if w == nil {
		return fmt.Errorf("%w: WebView2 runtime not found", ErrNoNative)
	}
	defer w.Destroy()
	w.Navigate(url)
	w.Run()
	return nil
}
