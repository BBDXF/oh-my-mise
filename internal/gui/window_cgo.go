//go:build gui && !windows

package gui

import webview "github.com/webview/webview_go"

func openWindow(url, title string) error {
	w := webview.New(false)
	defer w.Destroy()
	w.SetTitle(title)
	w.SetSize(1180, 780, webview.HintNone)
	w.Navigate(url)
	w.Run()
	return nil
}
