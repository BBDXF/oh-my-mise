package cache

import (
	"os"
	"testing"
	"time"
)

func TestStaleTouchClean(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	if !Stale("mirrors", time.Hour) {
		t.Fatal("missing item must be stale")
	}
	_ = os.MkdirAll(Path("mirrors")+"d", 0o755)
	if err := os.WriteFile(Path("mirrors"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !Stale("mirrors", time.Hour) {
		t.Fatal("present but never touched must be stale")
	}
	_ = Touch("mirrors")
	if Stale("mirrors", time.Hour) {
		t.Fatal("fresh item reported stale")
	}
	if Stale("mirrors", 0) {
		t.Fatal("ttl 0 means only-if-missing")
	}
	if !Stale("mirrors", time.Nanosecond) {
		time.Sleep(2 * time.Millisecond)
		if !Stale("mirrors", time.Nanosecond) {
			t.Fatal("old item not stale")
		}
	}
	st := Status()
	if len(st) != 4 {
		t.Fatalf("status entries: %d", len(st))
	}
	if err := Clean("mirrors"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path("mirrors")); err == nil {
		t.Fatal("not removed")
	}
	if !Stale("mirrors", 0) {
		t.Fatal("cleaned item must be stale")
	}
}
