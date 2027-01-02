//go:build windows

package tray

// SetIconName is not available on Windows (fyne.io/systray only defines it on Unix), and Windows
// tray hosts read the IconPixmap we set in onReady, so there is no IconName fallback needed here.
func setFallbackIconName() {}
