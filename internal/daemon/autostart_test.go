package daemon

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPlanAutostart(t *testing.T) {
	a, _ := PlanAutostart("linux", "/opt/omm bin/omm", "/home/u", "/data/omm", true)
	if a.Kind != "systemd" || !strings.HasSuffix(filepath.ToSlash(a.Path), ".config/systemd/user/omm.service") ||
		!strings.Contains(a.Content, `ExecStart="/opt/omm bin/omm" serve`) || !strings.Contains(a.Content, `OMM_HOME=/data/omm`) {
		t.Fatalf("%+v", a)
	}
	a, _ = PlanAutostart("linux", "/o/omm", "/home/u", "/home/u/.oh-my-mise", false)
	if strings.Contains(a.Content, "OMM_HOME") {
		t.Fatal("default home must not be pinned")
	}
	a, _ = PlanAutostart("darwin", "/o/omm", "/Users/u", "/h", false)
	if a.Kind != "launchd" || !strings.Contains(a.Content, "<string>serve</string>") {
		t.Fatalf("%+v", a)
	}
	a, _ = PlanAutostart("windows", `C:\o\omm.exe`, `C:\Users\u`, "", false)
	if a.Kind != "schtasks" || !strings.Contains(a.Content, "ONLOGON") || a.Path != "" {
		t.Fatalf("%+v", a)
	}
	if _, err := PlanAutostart("plan9", "x", "y", "z", false); err == nil {
		t.Fatal("unsupported OS accepted")
	}
}
