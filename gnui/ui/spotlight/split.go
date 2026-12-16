package spotlight

import (
	"slices"
	"strings"

	"gonativeui/rexui"
	"gonativeui/ui"

	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	"zapfast/ui/screen"
)

// The split picker shares Spotlight's field, navigation and dismissal, but
// only searches chat names on this account. An empty window takes two
// choices. Keep the first private to the picker so Escape leaves it unread.
type splitPicker struct {
	serial        uint64
	origin, first model.ChatRef
	gen, contacts uint32
	matches       []model.ChatRef
	start         int
}

func (p *splitPicker) prepare(a *state.Account) bool {
	if a == nil || !a.Model.Linked() {
		return false
	}
	if p.serial == 0 {
		p.serial, p.origin, p.first = a.Serial, a.Open, a.Open
	}
	if p.serial != a.Serial || p.origin != a.Open || len(a.Panes()) >= a.MaxPanes() {
		return false
	}
	if p.first != 0 {
		ch, ok := a.Model.Chats.Get(p.first)
		return ok && !ch.Locked()
	}
	return true
}

// A palette builds every row each frame. Page longer lists so an empty
// query still reaches every chat without fetching thousands of avatars.
const splitPage = 32

func (p *splitPicker) collect(a *state.Account, query string) {
	p.gen, p.contacts = a.Model.Chats.Gen(), a.Model.Contacts.Gen()
	p.matches = p.matches[:0]
	for _, ref := range a.Model.Chats.Order() {
		ch := a.Model.Chats.At(ref)
		if ref == p.first || a.InSplit(ref) || ch.Locked() {
			continue
		}
		if query == "" || rexui.Match(model.S(title(a, ch)), query) != rexui.MatchNone {
			p.matches = append(p.matches, ref)
		}
	}
	if p.start >= len(p.matches) {
		p.start = 0
	}
}

func (s *Screen) buildSplit(e *screen.Env, pal *rexui.Palette) {
	p, a := &s.split, e.Acct()
	query := strings.TrimSpace(pal.Query)
	if query != s.query {
		p.start = 0
		s.query = query
	}
	if pal.QueryChanged {
		p.collect(a, query)
	} else if p.gen != a.Model.Chats.Gen() || p.contacts != a.Model.Contacts.Gen() {
		// Keep the keyboard selection on the same chat when a new message
		// changes the order. Never redirect Enter to the row that took its place.
		at := p.start + s.pal.Nav.Sel - 1
		var selected model.ChatRef
		if at >= p.start && at < min(p.start+splitPage, len(p.matches)) {
			selected = p.matches[at]
		}
		p.collect(a, query)
		if selected != 0 {
			if i := slices.Index(p.matches, selected); i >= 0 {
				p.start = i / splitPage * splitPage
				s.pal.Nav.Select(i - p.start + 1)
			} else {
				s.pal.Nav.Select(-1)
			}
		}
	}
	heading := i18n.T("Choose the first chat")
	if p.first != 0 {
		heading = i18n.Format(i18n.T("Open beside {chat}"), "{chat}", model.S(title(a, a.Model.Chats.At(p.first))))
	}
	if len(p.matches) == 0 && query == "" {
		heading = i18n.T("No other chats available")
	}

	end := min(p.start+splitPage, len(p.matches))
	shown := p.matches[p.start:end]
	n := 1 + len(shown)
	var next, prev = -1, -1
	if end < len(p.matches) {
		next, n = n, n+1
	}
	if p.start > 0 {
		prev, n = n, n+1
	}
	if len(shown) == 0 && query != "" {
		pal.Results(0) // standard No results message
	} else {
		pal.Results(n)
		pal.Header(0, heading)
		for i, ref := range shown {
			ch := a.Model.Chats.At(ref)
			s.row(e, pal, i+1, &result{acct: a.Index, key: ui.KeyN(ui.Key(a.Serial), uint64(ref)), jid: ch.ID(), title: model.S(title(a, ch)), sub: preview(ch)})
		}
		if next >= 0 {
			s.row(e, pal, next, &result{acct: -1, key: ui.HashString(0, "split next"), title: i18n.T("Next")})
		}
		if prev >= 0 {
			s.row(e, pal, prev, &result{acct: -1, key: ui.HashString(0, "split previous"), title: i18n.T("Previous")})
		}
	}
	sig := rexui.EndPalette(e.K.Kit, pal)
	if !sig.Closed {
		return
	}
	if sig.Activated {
		switch {
		case sig.Row >= 0 && (sig.Row == next || sig.Row == prev):
			if sig.Row == next {
				p.start += splitPage
			} else {
				p.start -= splitPage
			}
			s.pal.Show(query)
			e.S.Touch()
			return
		case sig.Row > 0 && sig.Row <= len(shown):
			ref := shown[sig.Row-1]
			if p.first == 0 {
				p.first, p.start = ref, 0
				s.pal.Show("")
				e.S.Touch()
				return
			}
			if a.Open == 0 {
				// Opening either member of an old parked group would
				// otherwise restore that group before adding the second.
				a.CloseGroup()
				a.OpenChat(p.first)
			}
			if a.Open == p.first && a.OpenSplit(ref) {
				e.S.Page = state.PageChats
				e.S.Req.FocusComposer = true
			}
		}
	}
	s.close(e)
}
