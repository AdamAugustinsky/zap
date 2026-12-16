package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gonativeui/app/selfupdate"
	"gonativeui/ui"
	"gonativeui/widget/widgettest"

	"zapfast/state"
	"zapfast/ui/screen"
	"zapfast/ui/settings"
)

// inertSelf stands in for app/selfupdate in the tests, so that none of them
// asks the real one anything.
type inertSelf struct{}

func (inertSelf) Supported() error { return errors.ErrUnsupported }
func (inertSelf) Prepare(string) (settings.StagedUpdate, error) {
	return nil, errors.New("the tests install nothing")
}
func (inertSelf) Started()                      {}
func (inertSelf) LastResult() selfupdate.Result { return selfupdate.Result{} }

// testScreens is screens with the updater on inertSelf.
func testScreens(demo bool) *screen.Set {
	set := screens(demo)
	set.Updates.(*settings.Updates).SetSystem(inertSelf{})
	return set
}

// With tabs and the split button present, an unsupported installation
// still has exactly one working entry point to the manual installer.
func TestTitlebarUpdateOptions(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "latest.json"), []byte(`{"version":"99.0.0"}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZAPFAST_UPDATE_FEED", dir)
	r, _ := keyRig(t)
	r.open(adaJID)
	r.open(graceJID)
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		if _, ok := r.Find(ui.RoleButton, "Update options…"); ok {
			break
		}
		time.Sleep(time.Millisecond)
		r.Frame()
	}
	if _, ok := r.Find(ui.RoleButton, "Update"); ok {
		t.Fatal("the chat still has a second update action")
	}
	r.Click(ui.RoleButton, "Update options…")
	if !r.s.Win.Want[state.WinSettings] || !r.s.Req.ShowUpdates {
		t.Fatal("clicking the titlebar did not request the Updates section")
	}
	scr := r.sh.Set.Settings
	win := screen.NewWindow(r.s, state.WinSettings, scr, r.sh.Set.Theme, r.sh)
	w := widgettest.Open(t, scr.Config(r.s), 760, 640, 1, win)
	w.Frames(4)
	w.Must(ui.RoleButton, "Download from GitHub")
	if _, ok := w.Find(ui.RoleComboBox, "Theme"); ok || r.s.Req.ShowUpdates {
		t.Fatal("the titlebar opened the full form instead of Updates")
	}
}
