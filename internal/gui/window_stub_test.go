//go:build !gui && !windows

package gui

import (
	"strings"
	"testing"
)

func TestNoNativeWindowHintNamesDependencies(t *testing.T) {
	err := openWindow("http://127.0.0.1:1/", "test")
	if err == nil {
		t.Fatal("expected an error without a built-in web view")
	}
	msg := err.Error()
	for _, want := range []string{"libgtk-3-0", "libwebkit2gtk-4.1-0", "libgtk-3-dev", "libwebkit2gtk-4.1-dev", "pkg-config", "omm-gui"} {
		if !strings.Contains(msg, want) {
			t.Errorf("hint %q is missing %q", msg, want)
		}
	}
}
