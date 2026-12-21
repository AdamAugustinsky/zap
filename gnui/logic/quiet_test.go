package logic_test

import (
	"testing"
	"time"

	"zapfast/abi"
	"zapfast/state"
)

// aroundNow is a daily period from an hour before the clock to an hour after.
func aroundNow(now time.Time, phone bool) state.QuietHours {
	m := uint16(now.Hour()*60 + now.Minute())
	return state.QuietHours{Daily: true, From: (m + 1440 - 60) % 1440, To: (m + 60) % 1440, MuteOnPhone: phone}
}

func TestQuietHoursHoldNotificationsBack(t *testing.T) {
	const grace, eve = "2@s.whatsapp.net", "6@s.whatsapp.net"
	r := newRig(t, []abi.Chat{{ID: []byte(ada), Name: []byte("Ada")}, {ID: []byte(grace), Name: []byte("Grace")}, {ID: []byte(eve), Name: []byte("Eve")}})
	r.s.Focused = true
	id := r.a.NewFolder("Trabalho", "")
	r.a.MoveToFolder([]byte(grace), r.a.FolderByID(id))
	r.a.SetQuiet(id, nil, aroundNow(r.clock, false))
	r.emit(unread(grace, "Grace", 1), incoming(grace, "g1", r.clock.Unix()))
	if len(r.s.Notices) != 0 {
		t.Fatalf("a quiet folder's chat notified: %+v", r.s.Notices)
	}
	r.emit(unread(eve, "Eve", 1), incoming(eve, "e1", r.clock.Unix()))
	if len(r.s.Notices) != 1 {
		t.Fatalf("a chat outside the folder did not notify: %d", len(r.s.Notices))
	}
	// two hours later the period is over
	r.clock = r.clock.Add(2 * time.Hour)
	r.emit(unread(grace, "Grace", 2), incoming(grace, "g2", r.clock.Unix()))
	if len(r.s.Notices) != 2 {
		t.Fatalf("after the period: %d notices", len(r.s.Notices))
	}
	if len(r.sent(abi.CommandTagSetMuted)) != 0 {
		t.Error("quiet hours without the phone switch muted on WhatsApp")
	}
}

func TestQuietHoursMuteOnWhatsApp(t *testing.T) {
	const grace, eve = "2@s.whatsapp.net", "6@s.whatsapp.net"
	r := newRig(t, []abi.Chat{{ID: []byte(ada), Name: []byte("Ada")}, {ID: []byte(grace), Name: []byte("Grace")},
		{ID: []byte(eve), Name: []byte("Eve"), MutedUntil: 0, HasMutedUntil: true}})
	id := r.a.NewFolder("Trabalho", "")
	for _, c := range []string{grace, eve} {
		r.a.MoveToFolder([]byte(c), r.a.FolderByID(id))
	}
	q := aroundNow(r.clock, true)
	r.a.SetQuiet(id, nil, q)
	r.l.Frame(r.s)
	r.s.Pump(0)
	muted := r.sent(abi.CommandTagSetMuted)
	_, end := q.At(r.clock)
	if len(muted) != 1 || string(muted[0].SetMuted.Chat) != grace || !muted[0].SetMuted.HasUntil || muted[0].SetMuted.Until != end.Unix() {
		t.Fatalf("muted %+v, want Grace until %d (Eve is muted for ever)", muted, end.Unix())
	}
	// once a period
	r.clock = r.clock.Add(time.Minute)
	r.s.Req.QuietChanged = true
	r.l.Frame(r.s)
	if n := len(r.sent(abi.CommandTagSetMuted)); n != 1 {
		t.Fatalf("muted again: %d commands", n)
	}
	// the core applied it; turning the switch off lifts it
	r.emit(ev(abi.EventTagChatUpdated, func(e *abi.Event) {
		e.ChatUpdated.Chat = abi.Chat{ID: []byte(grace), Name: []byte("Grace"), MutedUntil: end.Unix(), HasMutedUntil: true}
	}))
	q.MuteOnPhone = false
	r.a.SetQuiet(id, nil, q)
	r.l.Frame(r.s)
	all := r.sent(abi.CommandTagSetMuted)
	if len(all) != 2 || string(all[1].SetMuted.Chat) != grace || all[1].SetMuted.HasUntil {
		t.Fatalf("not unmuted: %+v", all)
	}
}
