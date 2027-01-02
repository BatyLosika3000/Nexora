package main

import (
	"os"
	"testing"
	"time"
)

// Optional live probe. It does not open a port, change a window, act on
// controls or print titles, control text, paths or pairing data.
func TestRemoteWindowsReadOnly(t *testing.T) {
	if os.Getenv("NEXORA_REMOTE_CHECK") != "1" {
		t.Skip("requires explicit opt-in on a Windows desktop")
	}
	sys := newWinRemote(new(Server))
	if sys == nil || !sys.unlocked() {
		t.Fatal("check the matching DLL and interactive non-elevated session")
	}
	t.Log("Bring the chosen test window to the foreground within five seconds.")
	time.Sleep(5 * time.Second)
	rows, err := sys.home()
	if err != nil {
		t.Fatal(err)
	}
	var selected remoteTarget
	var windows, pins, shortcuts int
	for _, item := range rows {
		switch item.Kind {
		case "window":
			windows++
			if item.Active {
				selected = item
			}
		case "pin":
			pins++
		case "desktop":
			shortcuts++
		}
	}
	t.Logf("windows=%d pins=%d shortcuts=%d", windows, pins, shortcuts)
	if selected.ID == "" || !sys.unlocked() {
		t.Fatal("no eligible foreground test window")
	}
	t.Logf("adapter=%s icon=%t", selected.ref, len(sys.icon(selected)) != 0)
	switch selected.ref {
	case "explorer":
		p := sys.folder(selected)
		if p == "" || !sys.localPath(p) {
			t.Fatal("no local folder in active Explorer tab")
		}
	case "browser":
		t.Log("Tab data needs a separately enabled Nexora extension")
	default:
		controls, e := sys.inspect(selected)
		if e != nil {
			t.Fatal(e)
		}
		var interactive, disabled int
		for _, c := range controls {
			if c.Off {
				disabled++
			} else if c.Actions != "" {
				interactive++
			}
		}
		t.Logf("controls=%d actionable=%d unavailable=%d", len(controls), interactive, disabled)
		if interactive == 0 {
			t.Fatal("no accessible actions on selected test window")
		}
	}
}
