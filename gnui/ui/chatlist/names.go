package chatlist

import (
	"bytes"
	"strconv"
	"unicode"

	"zapfast/state"
)

func itoa(n int) string { return strconv.Itoa(n) }

// shortName is the name WhatsApp shows where room is short: the first name
// saved with the contact, else the first word (zf:src/app.rs:2453).
func (s *Screen) shortName(a *state.Account, who []byte) string {
	return string(s.shortNameBytes(a, who))
}

// shortNameBytes is shortName as a view of the store or of who.
func (s *Screen) shortNameBytes(a *state.Account, who []byte) []byte {
	if len(who) == 0 {
		return nil
	}
	m := a.Model
	name := who
	if bytes.IndexByte(who, '@') >= 0 {
		if ci := m.Contacts.Find(who); ci >= 0 {
			if first := bytes.TrimSpace(m.Contacts.At(ci).FirstName()); len(first) > 0 {
				return first
			}
		}
		name = m.DisplayName(who)
	}
	if bytes.HasPrefix(name, []byte("+")) {
		return name
	}
	// the first of bytes.Fields(name), without its slice
	if f := bytes.TrimLeftFunc(name, unicode.IsSpace); len(f) > 0 {
		if i := bytes.IndexFunc(f, unicode.IsSpace); i >= 0 {
			f = f[:i]
		}
		return f
	}
	return name
}

// draftFor updates the row's draft: the text of the chat's unsent message,
// on one line, except in the chat that is open (zf:src/app.rs:2996).
func (s *Screen) draftFor(a *state.Account, in *rowInfo, id []byte) {
	if a.Open != 0 {
		if open, ok := a.Model.Chats.Get(a.Open); ok && bytes.Equal(open.ID(), id) {
			in.draftOf, in.draftSrc = "", in.draftSrc[:0]
			return
		}
	}
	if d := a.Model.Draft(id); len(d) > 0 {
		if !bytes.Equal(d, in.draftSrc) {
			in.draftSrc = append(in.draftSrc[:0], d...)
			in.draftOf = oneLine(d)
		}
		return
	}
	in.draftSrc = in.draftSrc[:0]
	in.draftOf = ""
}
