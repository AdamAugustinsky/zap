package logic

import (
	"bytes"
	"time"

	"zapfast/abi"
	"zapfast/state"
)

// Quiet hours on WhatsApp (state/quiet.go): when a period with MuteOnPhone
// starts while Zap runs, its chats are muted on WhatsApp until it ends, so
// the phone stays quiet too and WhatsApp itself lifts the mute at the end,
// whether Zap still runs or not. A chat muted for longer already is left
// alone. A period turned off or changed while it lasts unmutes the chats Zap
// muted for it, those whose mute still ends when it would have.

// quietEvery is how often the periods are looked at between their starts.
const quietEvery = 30 * time.Second

// quietMute is one period's mute on WhatsApp: its account and target, when
// it ends, and the chats muted.
type quietMute struct {
	account, folder string
	chat            []byte
	end             time.Time
	chats           [][]byte
}

// afterFunc wakes the app at the next start of a period (time.AfterFunc;
// tests swap it); it returns the timer's Stop.
var afterFunc = func(d time.Duration, f func()) func() bool {
	return time.AfterFunc(d, f).Stop
}

// quietFrame applies the periods' mutes on WhatsApp, at most every
// quietEvery unless forced.
func (l *Logic) quietFrame(s *state.State) {
	now := s.Now()
	if s.Req.QuietChanged {
		s.Req.QuietChanged = false
		l.quietAt = time.Time{}
	}
	if now.Before(l.quietAt) {
		return
	}
	l.quietAt = now.Add(quietEvery)
	var soonest time.Time
	keep := l.quietMutes[:0:0]
	for _, a := range s.Accounts {
		if a.Conn == nil || !a.Model.Link.Connected() {
			// keep what was muted until it can be looked at again
			for _, m := range l.quietMutes {
				if m.account == a.ID {
					keep = append(keep, m)
				}
			}
			continue
		}
		for _, q := range a.Settings.Quiet {
			on, next := q.At(now)
			if !on && q.MuteOnPhone && (soonest.IsZero() || next.Before(soonest)) {
				soonest = next
			}
			if !on || !q.MuteOnPhone {
				continue
			}
			if m, ok := l.quietMuted(a.ID, q, next); ok {
				keep = append(keep, m)
				continue
			}
			keep = append(keep, l.quietMute(a, q, now, next))
		}
		// periods gone, turned off or changed while they last
		for _, m := range l.quietMutes {
			if m.account != a.ID || now.After(m.end) || containsMute(keep, m) {
				continue
			}
			quietUnmute(a, m)
		}
	}
	l.quietMutes = keep
	if l.quietStop != nil {
		l.quietStop()
		l.quietStop = nil
	}
	if !soonest.IsZero() {
		// with no window open, frames come only from events: wake for it
		if soonest.Before(l.quietAt) {
			l.quietAt = soonest
		}
		wake := s.Wake
		l.quietStop = afterFunc(soonest.Sub(now)+time.Second, func() { wake() })
	}
}

func containsMute(ms []quietMute, m quietMute) bool {
	for _, o := range ms {
		if o.account == m.account && o.folder == m.folder && bytes.Equal(o.chat, m.chat) && o.end.Equal(m.end) {
			return true
		}
	}
	return false
}

// quietMuted is the mute already made for q's period ending at end.
func (l *Logic) quietMuted(account string, q state.QuietHours, end time.Time) (quietMute, bool) {
	for _, m := range l.quietMutes {
		if m.account == account && m.folder == q.Folder && bytes.Equal(m.chat, q.Chat) && m.end.Equal(end) {
			return m, true
		}
	}
	return quietMute{}, false
}

// quietTargets are the chats q covers.
func quietTargets(a *state.Account, q state.QuietHours) [][]byte {
	if q.Chat != nil {
		return [][]byte{q.Chat}
	}
	if i := a.FolderByID(q.Folder); i >= 0 {
		return a.Settings.Folders[i].Chats
	}
	return nil
}

// quietMute mutes q's chats on WhatsApp until end, but those muted longer.
func (l *Logic) quietMute(a *state.Account, q state.QuietHours, now, end time.Time) quietMute {
	m := quietMute{account: a.ID, folder: q.Folder, chat: q.Chat, end: end}
	for _, jid := range quietTargets(a, q) {
		ch, ok := a.Model.Chats.Get(a.Model.Chats.Find(jid))
		if !ok {
			continue
		}
		if until, muted := ch.MutedUntil(); muted && (until == 0 || until >= end.Unix()) {
			continue // muted for longer by the person
		}
		cmd := a.Cmd(abi.CommandTagSetMuted)
		cmd.SetMuted.Chat, cmd.SetMuted.Until, cmd.SetMuted.HasUntil = jid, end.Unix(), true
		if a.Send(cmd) == nil {
			m.chats = append(m.chats, append([]byte(nil), jid...))
		}
	}
	return m
}

// quietUnmute lifts m's mutes that are still Zap's.
func quietUnmute(a *state.Account, m quietMute) {
	for _, jid := range m.chats {
		ch, ok := a.Model.Chats.Get(a.Model.Chats.Find(jid))
		if !ok {
			continue
		}
		if until, muted := ch.MutedUntil(); !muted || until != m.end.Unix() {
			continue // changed since by the person
		}
		cmd := a.Cmd(abi.CommandTagSetMuted)
		cmd.SetMuted.Chat = jid
		a.Send(cmd)
	}
}
