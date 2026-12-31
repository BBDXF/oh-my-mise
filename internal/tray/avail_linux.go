//go:build linux

package tray

import "github.com/godbus/dbus/v5"

// Available reports whether a StatusNotifier host is on the session bus. Many desktops (e.g. stock GNOME) have
// none; then a tray icon would be invisible and omm-gui should behave like a plain window instead.
func Available() bool {
	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	var owner string
	for _, name := range []string{"org.kde.StatusNotifierWatcher", "org.freedesktop.StatusNotifierWatcher"} {
		if conn.BusObject().Call("org.freedesktop.DBus.GetNameOwner", 0, name).Store(&owner) == nil && owner != "" {
			return true
		}
	}
	return false
}
