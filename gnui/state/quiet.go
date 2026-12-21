package state

import (
	"bytes"
	"time"
)

// Quiet hours: a weekly period in which a folder (a space is a folder) or
// a chat stays quiet, as "Work" from Friday 18:00 to Monday 08:00. Zap's
// own notifications hold back while it lasts (logic/notify.go); with
// MuteOnPhone, Zap also mutes the chats on WhatsApp when it starts, until it
// ends, which needs Zap running at that moment (logic/quiet.go). The
// periods are Zap's own, in the account's settings, like its folders.

// QuietHours is one target's weekly quiet period. FromDay and ToDay are
// ignored when Daily: the period is then every day from From to To.
type QuietHours struct {
	Folder      string // a folder's ID (Folder.ID); "" when Chat is set
	Chat        []byte // a chat's JID; nil when Folder is set
	Daily       bool
	FromDay     time.Weekday
	ToDay       time.Weekday
	From, To    uint16 // minutes after midnight, 0..1439
	MuteOnPhone bool   // also mute the chats on WhatsApp while it lasts
}

const (
	minutesPerDay  = 24 * 60
	minutesPerWeek = 7 * minutesPerDay
)

// QuietPresets are the periods the menus offer: weekends, from Friday
// evening to Monday morning, and nights.
var QuietPresets = [...]QuietHours{
	{FromDay: time.Friday, From: 18 * 60, ToDay: time.Monday, To: 8 * 60},
	{Daily: true, From: 22 * 60, To: 7 * 60},
}

// SamePeriod reports whether q and o are quiet at the same times.
func (q QuietHours) SamePeriod(o QuietHours) bool {
	if q.Daily != o.Daily || q.From != o.From || q.To != o.To {
		return false
	}
	return q.Daily || q.FromDay == o.FromDay && q.ToDay == o.ToDay
}

// span is the period in minutes of its cycle (a day or a week) and the
// cycle's length.
func (q QuietHours) span() (start, end, cycle int) {
	if q.Daily {
		return int(q.From) % minutesPerDay, int(q.To) % minutesPerDay, minutesPerDay
	}
	return int(q.FromDay%7)*minutesPerDay + int(q.From)%minutesPerDay,
		int(q.ToDay%7)*minutesPerDay + int(q.To)%minutesPerDay, minutesPerWeek
}

// At reports whether the period lasts at t (in t's location) and, if so,
// when it ends; if not, when it next starts. A period that starts when it
// ends is never quiet.
func (q QuietHours) At(t time.Time) (on bool, next time.Time) {
	start, end, cycle := q.span()
	if start == end {
		return false, time.Time{}
	}
	now := t.Hour()*60 + t.Minute()
	if cycle == minutesPerWeek {
		now += int(t.Weekday()) * minutesPerDay
	}
	in := start < end && now >= start && now < end || start > end && (now >= start || now < end)
	to := start
	if in {
		to = end
	}
	d := ((to-now)%cycle + cycle) % cycle
	// Adding minutes, not days of the calendar: across a change of the
	// clock the period ends an hour early or late, which is what a timer
	// would do too.
	return in, t.Truncate(time.Minute).Add(time.Duration(d) * time.Minute)
}

// QuietFor is the quiet period that covers chat: the chat's own, else its
// folder's; ok is false when neither has one.
func (a *Account) QuietFor(chat []byte) (QuietHours, bool) {
	for _, q := range a.Settings.Quiet {
		if q.Chat != nil && bytes.Equal(q.Chat, chat) {
			return q, true
		}
	}
	if i := a.FolderOf(chat); i >= 0 {
		id := a.Settings.Folders[i].ID
		for _, q := range a.Settings.Quiet {
			if q.Chat == nil && q.Folder == id {
				return q, true
			}
		}
	}
	return QuietHours{}, false
}

// QuietNow reports whether chat is in its quiet period at t.
func (a *Account) QuietNow(chat []byte, t time.Time) bool {
	q, ok := a.QuietFor(chat)
	if !ok {
		return false
	}
	on, _ := q.At(t)
	return on
}

// quietIndex is the index in Settings.Quiet of folder's or chat's period, or -1.
func (a *Account) quietIndex(folder string, chat []byte) int {
	for i, q := range a.Settings.Quiet {
		if chat != nil && bytes.Equal(q.Chat, chat) || chat == nil && q.Chat == nil && q.Folder == folder {
			return i
		}
	}
	return -1
}

// QuietOf is folder's (chat nil) or chat's own period.
func (a *Account) QuietOf(folder string, chat []byte) (QuietHours, bool) {
	if i := a.quietIndex(folder, chat); i >= 0 {
		return a.Settings.Quiet[i], true
	}
	return QuietHours{}, false
}

// SetQuiet gives folder (chat nil) or chat the period q, keeping its
// MuteOnPhone choice when it had one.
func (a *Account) SetQuiet(folder string, chat []byte, q QuietHours) {
	q.Folder, q.Chat = "", nil
	if chat != nil {
		q.Chat = append([]byte(nil), chat...)
	} else {
		q.Folder = folder
	}
	if i := a.quietIndex(folder, chat); i >= 0 {
		a.Settings.Quiet[i] = q
	} else {
		a.Settings.Quiet = append(a.Settings.Quiet, q)
	}
	a.quietChanged()
}

// ClearQuiet removes folder's (chat nil) or chat's period.
func (a *Account) ClearQuiet(folder string, chat []byte) {
	if i := a.quietIndex(folder, chat); i >= 0 {
		a.Settings.Quiet = append(a.Settings.Quiet[:i], a.Settings.Quiet[i+1:]...)
		a.quietChanged()
	}
}

// pruneQuiet drops the periods of folders that are gone.
func (a *Account) pruneQuiet() {
	out := a.Settings.Quiet[:0]
	for _, q := range a.Settings.Quiet {
		if q.Chat != nil || a.FolderByID(q.Folder) >= 0 {
			out = append(out, q)
		}
	}
	a.Settings.Quiet = out
}

func (a *Account) quietChanged() {
	if a.st != nil {
		a.st.Req.QuietChanged = true
	}
	a.SettingsChanged()
}
