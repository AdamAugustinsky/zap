package state

import (
	"encoding/json"
	"testing"
	"time"
)

func TestQuietHoursPeriods(t *testing.T) {
	weekend := QuietPresets[0] // Friday 18:00 to Monday 08:00
	at := func(day, hour, minute int) time.Time {
		// 2026-11-15 is a Sunday
		return time.Date(2026, 11, 15+day, hour, minute, 0, 0, time.UTC)
	}
	cases := []struct {
		t    time.Time
		on   bool
		next time.Time
	}{
		{at(5, 17, 59), false, at(5, 18, 0)},
		{at(5, 18, 0), true, at(8, 8, 0)},
		{at(6, 3, 0), true, at(8, 8, 0)},
		{at(7, 23, 59), true, at(8, 8, 0)},
		{at(8, 7, 59), true, at(8, 8, 0)},
		{at(8, 8, 0), false, at(12, 18, 0)},
		{at(3, 12, 30), false, at(5, 18, 0)},
	}
	for _, c := range cases {
		on, next := weekend.At(c.t)
		if on != c.on || !next.Equal(c.next) {
			t.Errorf("%s: on %v next %s, want %v %s", c.t.Format("Mon 15:04"), on, next.Format("Mon 02 15:04"), c.on, c.next.Format("Mon 02 15:04"))
		}
	}
	nights := QuietPresets[1] // 22:00 to 07:00
	if on, next := nights.At(at(2, 23, 0)); !on || !next.Equal(at(3, 7, 0)) {
		t.Errorf("nights at 23:00: %v %s", on, next)
	}
	if on, next := nights.At(at(2, 12, 0)); on || !next.Equal(at(2, 22, 0)) {
		t.Errorf("nights at noon: %v %s", on, next)
	}
	day := QuietHours{Daily: true, From: 9 * 60, To: 17 * 60}
	if on, _ := day.At(at(1, 9, 0)); !on {
		t.Error("a daytime period is not on at its start")
	}
	if on, _ := (QuietHours{Daily: true, From: 60, To: 60}).At(at(1, 1, 0)); on {
		t.Error("an empty period is on")
	}
}

func TestQuietHoursCoverFoldersAndChats(t *testing.T) {
	s := New()
	a := s.AddAccount("1", nil, nil)
	id := a.NewFolder("Trabalho", "")
	a.MoveToFolder([]byte("boss"), a.FolderByID(id))
	a.SetQuiet(id, nil, QuietPresets[0])
	sat := time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local)
	if !a.QuietNow([]byte("boss"), sat) || a.QuietNow([]byte("mum"), sat) {
		t.Fatal("the folder's period does not cover its chats only")
	}
	// a chat's own period wins over its folder's
	a.SetQuiet("", []byte("boss"), QuietPresets[1])
	if a.QuietNow([]byte("boss"), sat) {
		t.Error("the folder's period overrode the chat's own")
	}
	if q, ok := a.QuietOf(id, nil); !ok || !q.SamePeriod(QuietPresets[0]) {
		t.Error("the folder lost its period")
	}
	a.ClearQuiet("", []byte("boss"))
	a.DeleteFolder(a.FolderByID(id))
	if len(a.Settings.Quiet) != 0 {
		t.Errorf("a deleted folder kept its period: %+v", a.Settings.Quiet)
	}
}

func TestQuietHoursInTheSettingsFile(t *testing.T) {
	a := DefaultAccountSettings()
	a.Quiet = []QuietHours{
		{Folder: "f1", FromDay: time.Friday, From: 18 * 60, ToDay: time.Monday, To: 8 * 60, MuteOnPhone: true},
		{Chat: []byte("1@s.whatsapp.net"), Daily: true, From: 22*60 + 30, To: 7 * 60},
	}
	b, err := json.Marshal(a.toFile())
	if err != nil {
		t.Fatal(err)
	}
	var f accountFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	got := f.settings().Quiet
	if len(got) != 2 || !got[0].SamePeriod(a.Quiet[0]) || got[0].Folder != "f1" || !got[0].MuteOnPhone ||
		!got[1].SamePeriod(a.Quiet[1]) || string(got[1].Chat) != "1@s.whatsapp.net" {
		t.Fatalf("read back %+v from %s", got, b)
	}
	bad := quietFromFile([]quietFile{{Folder: "x", Days: "fri-xyz", From: "18:00", To: "08:00"}, {Days: "daily", From: "1:00", To: "2:00"}, {Folder: "y", Days: "daily", From: "25:00", To: "2:00"}})
	if len(bad) != 0 {
		t.Errorf("unreadable periods kept: %+v", bad)
	}
}
