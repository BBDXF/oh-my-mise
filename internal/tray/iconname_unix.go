//go:build !windows

package tray

import "fyne.io/systray"

// fallbackIconName is a freedesktop-standard icon name present in essentially every icon theme
// (hicolor ships it). Some SNI hosts (XFCE's libsystray, MATE, GNOME without an icon pixmap
// renderer) prefer IconName over IconPixmap and draw a blank slot for a pixmap-only icon, so we
// also set IconName as a fallback; hosts that honour IconPixmap keep the generated icon.
const fallbackIconName = "application-x-executable"

// setFallbackIconName sets the IconName property so hosts that ignore IconPixmap still show an icon.
func setFallbackIconName() { systray.SetIconName(fallbackIconName) }
