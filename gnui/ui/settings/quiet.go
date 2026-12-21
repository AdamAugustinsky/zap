package settings

import (
	"time"

	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"

	"zapfast/format"
	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	"zapfast/ui/screen"
)

// Quiet hours (state/quiet.go): each folder's or chat's weekly period,
// when it starts and ends, WhatsApp's mute too, and removing it. They are
// set from a folder's or chat's menu.

// quietStep is the times the pop-ups offer: every half hour.
const quietStep = 30

// quietOpts are the pop-ups' options in the interface's language.
type quietOpts struct {
	loc    i18n.Locale
	twelve bool
	done   bool
	from   []string // "Every day", then Sunday…Saturday
	days   []string // Sunday…Saturday
	times  []string // 00:00, 00:30…
}

func (o *quietOpts) ensure() {
	loc, twelve := i18n.Current(), format.Hour12()
	if o.done && o.loc == loc && o.twelve == twelve {
		return
	}
	o.done, o.loc, o.twelve = true, loc, twelve
	o.days = o.days[:0]
	for d := time.Sunday; d <= time.Saturday; d++ {
		o.days = append(o.days, format.WeekdayName(loc, d))
	}
	o.from = append(append(o.from[:0], i18n.T("Every day")), o.days...)
	o.times = o.times[:0]
	for m := 0; m < 24*60; m += quietStep {
		o.times = append(o.times, string(format.AppendTimeOfDay(nil, m/60, m%60, twelve)))
	}
}

// quietName is the name of q's folder or chat.
func quietName(a *state.Account, q *state.QuietHours) string {
	if q.Chat != nil {
		if ch, ok := a.Model.Chats.Get(a.Model.Chats.Find(q.Chat)); ok {
			if ch.Locked() {
				return i18n.T("Locked chat")
			}
			return model.S(a.Model.ChatName(ch))
		}
		return model.S(a.Model.DisplayName(q.Chat))
	}
	if i := a.FolderByID(q.Folder); i >= 0 {
		return a.Settings.Folders[i].Name
	}
	return q.Folder
}

func (s *Screen) quietBlock(e *screen.Env) {
	k := e.K.Kit
	rexui.Label(k, i18n.T("Quiet hours"), rexui.LabelOpts{Style: rexui.TextSemibold})
	rexui.Label(k, i18n.T("Notifications from a folder or chat hold back during its quiet hours, every week. Set them from its menu in the chat list."),
		rexui.LabelOpts{Style: rexui.TextCallout, Color: rexui.Of(theme.Label2), Wrap: true})
	n := 0
	for _, a := range e.S.Accounts {
		for i := range a.Settings.Quiet {
			n++
			if s.quietRow(e, a, i, n) {
				return // removed: the list changed under us
			}
		}
	}
}

// quietRow builds a's period i, the n-th listed; it reports a removal.
func (s *Screen) quietRow(e *screen.Env, a *state.Account, i, n int) bool {
	k := e.K.Kit
	c := e.C()
	q := a.Settings.Quiet[i]
	o := &s.quiet
	k.NextGap(8)
	k.NextPadding(0, 8, 0, 0)
	k.BeginContainer(ui.AxisY, ui.CrossStart, c.Fmt().Str("quiet ").Int(n).String(), ui.Pct(1), ui.Children(1), 0)

	k.BeginContainer(ui.AxisX, ui.CrossCenter, "head", ui.Pct(1), ui.Children(1), 0)
	rexui.Label(k, quietName(a, &q), rexui.LabelOpts{})
	k.Spacer()
	removed := button(e, i18n.T("Remove")+"###remove")
	k.EndContainer()

	changed := false
	// from: a day (or every day) and a time
	k.NextGap(8)
	k.BeginContainer(ui.AxisX, ui.CrossCenter, "from", ui.Pct(1), ui.Children(1), 0)
	k.NextWidth(k.Fixed(56))
	rexui.Label(k, i18n.T("From"), rexui.LabelOpts{Color: rexui.Of(theme.Label2)})
	day := 0
	if !q.Daily {
		day = 1 + int(q.FromDay)
	}
	k.NextWidth(k.Fixed(s.ctrlW(e, 140)))
	if e.K.Select(i18n.T("Starts on"), &day, o.from).Changed {
		q.Daily = day == 0
		if !q.Daily {
			q.FromDay = time.Weekday(day - 1)
		}
		changed = true
	}
	t := int(q.From) / quietStep
	k.NextWidth(k.Fixed(s.ctrlW(e, 100)))
	if e.K.Select(i18n.T("Starts at"), &t, o.times).Changed {
		q.From, changed = uint16(t*quietStep), true
	}
	k.EndContainer()

	// until: a day (weekly only) and a time
	k.NextGap(8)
	k.BeginContainer(ui.AxisX, ui.CrossCenter, "until", ui.Pct(1), ui.Children(1), 0)
	k.NextWidth(k.Fixed(56))
	rexui.Label(k, i18n.T("Until"), rexui.LabelOpts{Color: rexui.Of(theme.Label2)})
	if !q.Daily {
		to := int(q.ToDay)
		k.NextWidth(k.Fixed(s.ctrlW(e, 140)))
		if e.K.Select(i18n.T("Ends on"), &to, o.days).Changed {
			q.ToDay, changed = time.Weekday(to), true
		}
	}
	t = int(q.To) / quietStep
	k.NextWidth(k.Fixed(s.ctrlW(e, 100)))
	if e.K.Select(i18n.T("Ends at"), &t, o.times).Changed {
		q.To, changed = uint16(t*quietStep), true
	}
	k.EndContainer()

	k.BeginContainer(ui.AxisX, ui.CrossCenter, "phone", ui.Pct(1), ui.Children(1), 0)
	k.NextGap(0)
	k.BeginContainer(ui.AxisY, ui.CrossStart, "words", ui.Pct(0.75), ui.Children(1), 0)
	rexui.Label(k, i18n.T("Mute on WhatsApp too"), rexui.LabelOpts{})
	rexui.Label(k, i18n.T("Your phone stays quiet as well. Zap must be running when the hours start; WhatsApp lifts the mute when they end."),
		rexui.LabelOpts{Style: rexui.TextCaption, Color: rexui.Of(theme.Label2), Wrap: true})
	k.EndContainer()
	k.Spacer()
	if rexui.Switch(k, c.Fmt().Str("###phone").Int(n).String(), &q.MuteOnPhone, rexui.SwitchOpts{}).Changed {
		changed = true
	}
	k.EndContainer()
	k.EndContainer()

	switch {
	case removed:
		a.ClearQuiet(q.Folder, q.Chat)
		return true
	case changed:
		a.SetQuiet(q.Folder, q.Chat, q)
	}
	return false
}
