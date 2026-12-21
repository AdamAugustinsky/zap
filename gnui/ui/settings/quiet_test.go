package settings

import (
	"image/png"
	"os"
	"testing"
	"time"

	"gonativeui/ui"
	"gonativeui/widget/widgettest"

	"zapfast/core/fake"
	"zapfast/state"
)

// Quiet hours are edited in Settings: the period's start and end, the
// WhatsApp switch, removing it.
func TestQuietHoursInSettings(t *testing.T) {
	r := newRig(t, 760, 1400, func(s *state.State, f *fake.Core, scr *Screen) {
		a := s.Accounts[0]
		id := a.NewFolder("Trabalho", "")
		a.SetQuiet(id, nil, state.QuietPresets[0])
	})
	connect(r)
	r.Play(widgettest.Click(ui.RoleSearchField, "Search settings"), widgettest.Type("Quiet hours"), widgettest.Idle(2))
	a := r.s.Accounts[0]
	if dir := os.Getenv("ZF_SHOTS"); dir != "" {
		f, _ := os.Create(dir + "/quiet0.png")
		png.Encode(f, r.Image())
		f.Close()
	}
	r.choose("Starts on", "Every day")
	if q := a.Settings.Quiet[0]; !q.Daily {
		t.Fatalf("choosing every day: %+v", q)
	}
	r.choose("Ends at", "09:00")
	if q := a.Settings.Quiet[0]; q.To != 9*60 {
		t.Fatalf("choosing 09:00: %+v", q)
	}
	if dir := os.Getenv("ZF_SHOTS"); dir != "" {
		a.SetQuiet(a.Settings.Quiet[0].Folder, nil, state.QuietHours{FromDay: time.Friday, From: 18 * 60, ToDay: time.Monday, To: 8 * 60, MuteOnPhone: true})
		r.pump()
		f, _ := os.Create(dir + "/quiet.png")
		png.Encode(f, r.Image())
		f.Close()
	}
	r.click(ui.RoleButton, "Remove")
	if len(a.Settings.Quiet) != 0 {
		t.Fatalf("not removed: %+v", a.Settings.Quiet)
	}
}
