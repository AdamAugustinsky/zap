// Package spotlight is ⌘K: one field that finds a chat, a person, a message
// or a file across every linked account, and an action of the app's (the
// space's colours), over the main window, as macOS's Spotlight does. Chats and people match in the model as the text changes;
// messages match first in the conversations already loaded (at once), then
// in each account's archive (Command SearchMessages, 150 ms after the typing
// rests). A message that is a document, a picture, a video or a link goes
// under Files and links. It is rexui's command palette: ↑ ↓, Page Up and
// Page Down move (the selection kept in view), Enter opens, Escape or a
// click outside closes.
package spotlight

import (
	"bytes"
	"strings"
	"time"

	"gonativeui/icon"
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/abi"
	"zapfast/format"
	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	ztheme "zapfast/theme"
	"zapfast/ui/screen"
)

// section is a group of results, in the order they show.
type section uint8

const (
	secRecent  section = iota // the empty field: the chats used last
	secActions                // what the app does, by its name or a word for it
	secChats
	secPeople
	secMessages
	secFiles
	numSections
)

// caps are how many results a section shows.
var caps = [numSections]int{secRecent: 6, secActions: 2, secChats: 5, secPeople: 4, secMessages: 8, secFiles: 6}

// result is one row.
type result struct {
	sec    section
	acct   int    // its account's index in State.Accounts
	serial uint64 // the account that occupied that index
	key    ui.Key // stable across reordering, even if the displayed name changes
	jid    []byte // the chat's (or the person's) id
	msg    []byte // a message's id
	title  string
	sub    string
	ts     int64
	ic     icon.ID // a file's or a link's kind; 0: the chat's picture
	person bool
	act    action // an action's row: what Enter does
}

// action is what an action's row does.
type action uint8

const (
	actNone        action = iota
	actSpaceColour        // the theme creator on the space on screen (View → Space colour…)
)

// spaceColourWords are words that find Space colour besides its translated
// name, which finds it in every language.
const spaceColourWords = "colour color theme tint grain appearance"

// Screen is the overlay.
type Screen struct {
	pal     rexui.PaletteState
	split   splitPicker
	query   string
	needle  string
	changed time.Time // when the text last changed
	sent    string    // the text the accounts were asked for
	gens    []resultSource
	locale  i18n.Locale
	rows    []result
	// items are the palette's rows: a section's header (-1 - its section)
	// or a result's index in rows
	items []int
	pics  []state.ImageHit // pictures found by their text, reused
	ic    struct{ doc, photo, video, link, msg, palette icon.ID }
}

// resultSource changes when a row's visibility, name or search answer changes.
type resultSource struct {
	serial                    uint64
	linked                    bool
	chats, contacts, me, hits uint32
}

// New is the overlay, closed.
func New() *Screen { return &Screen{} }

// Init readies its icons.
func (s *Screen) Init(e *screen.Env) error {
	k := e.K
	s.pal.Nav.Selectable = s.selectable
	s.ic.doc = k.AddIcon(ztheme.ToolIcon("file-text"))
	s.ic.photo = k.AddIcon(ztheme.ToolIcon("image"))
	s.ic.video = k.AddIcon(ztheme.ToolIcon("video"))
	s.ic.link = k.AddIcon(ztheme.ToolIcon("link"))
	s.ic.msg = k.AddIcon(ztheme.ToolIcon("message-square-text"))
	s.ic.palette = k.AddIcon(ztheme.ToolIcon("palette"))
	return nil
}

// debounce is how long the typing rests before the archives are asked.
const debounce = 150 * time.Millisecond

// rowPt is a result's height.
const rowPt = 44

// Build builds the overlay while State.Spotlight.
func (s *Screen) Build(e *screen.Env) {
	st := e.S
	if !st.Spotlight || st.Lock.Locked {
		st.SplitPicker = false
		if s.pal.Open || s.split.serial != 0 {
			s.reset()
		}
		return
	}
	k := e.K
	name, hint := i18n.T("Search everything"), i18n.T("Chats, people, messages, files")
	if st.SplitPicker {
		if s.pal.Open && s.split.serial == 0 {
			s.reset()
		}
		if !s.split.prepare(st.Acct()) {
			s.close(e)
			return
		}
		name, hint = i18n.T("Open beside the open chat"), i18n.T("Search chats")
	} else if s.split.serial != 0 {
		s.reset()
	}
	s.pal.Show(string(st.Req.SpotlightText)) // opens it, and adds what a key typed
	st.Req.SpotlightText = st.Req.SpotlightText[:0]
	// Keep the search field and its keyboard hints in view even when the
	// window is short. Only the results between them should scroll.
	_, height := e.C().Size()
	windowPt := float32(height) / k.Scale()
	top := min(rexui.PaletteLook.Top, windowPt/10)
	p, ok := rexui.BeginPalette(k.Kit, name+"###spotlight", &s.pal, rexui.PaletteOpts{
		Placeholder: hint,
		Top:         top,
		MaxHeight:   min(rexui.PaletteLook.MaxHeight, max(rowPt, windowPt-top-104)),
	})
	if !ok { // a click outside closed it
		s.close(e)
		return
	}
	if st.SplitPicker {
		s.buildSplit(e, &p)
		return
	}
	if p.QueryChanged {
		s.query = strings.TrimSpace(p.Query)
		s.needle = format.Fold(s.query)
		s.changed = time.Now()
	}
	s.ask(e)
	if s.sourcesChanged(e) || p.QueryChanged {
		s.refresh(e, p.QueryChanged)
	}
	p.Results(len(s.items))
	for i, it := range s.items {
		if it < 0 {
			p.Header(i, sectionName(section(-1-it)))
			continue
		}
		s.row(e, &p, i, &s.rows[it])
	}
	sig := rexui.EndPalette(k.Kit, &p)
	switch {
	case sig.Activated && sig.Row >= 0 && sig.Row < len(s.items) && s.items[sig.Row] >= 0:
		s.open(e, s.rows[s.items[sig.Row]])
	case sig.Closed:
		s.close(e)
	}
}

// Header positions can change as sections appear and disappear. Navigation
// must use the current sections even on their first frame.
func (s *Screen) selectable(i int) bool {
	if s.split.serial != 0 {
		return i > 0 // a single heading above the chats and paging controls
	}
	return i >= 0 && i < len(s.items) && s.items[i] >= 0
}

// The search field may have already accepted Enter for the previous frame's
// selection. Follow that result when live updates move it to another row.
func (s *Screen) refresh(e *screen.Env, newQuery bool) {
	nav := &s.pal.Nav
	var selected ui.Key
	if !newQuery && s.selectable(nav.Sel) {
		selected = s.rows[s.items[nav.Sel]].key
	}
	s.collect(e)
	if selected == 0 {
		return
	}
	for i, it := range s.items {
		if it >= 0 && s.rows[it].key == selected {
			if i != nav.Sel {
				nav.Select(i)
			}
			return
		}
	}
	// Drop the pending activation too. With no rows the palette skips
	// Nav.End, so otherwise Enter could activate a later search result.
	*nav = base.ListNav{Sel: -1, Selectable: s.selectable}
}

// row builds result rw as the palette's row i.
func (s *Screen) row(e *screen.Env, p *rexui.Palette, i int, rw *result) {
	c, k := e.C(), e.K.Kit
	r := k.Theme()
	row := p.Row(i, c.Fmt().Str(rw.title).Str("###result").Uint64(uint64(rw.key)).String(), rexui.ListRowOpts{Height: rowPt, Gap: theme.Space3})
	side := e.Pt(28)
	c.NextSize(ui.Px(side), ui.Px(side))
	c.NextAxis(ui.AxisX)
	c.NextCross(ui.CrossCenter)
	c.NextJustify(ui.JustifyCenter)
	c.Push(c.Box(0, "lead"))
	if rw.ic != 0 {
		k.Icon(rw.ic, r.Colors[theme.Label2])
	} else if a := s.acct(e, rw.acct); a != nil {
		rexui.Avatar(k, rw.title, rexui.AvatarOpts{Size: 28, Image: screen.Avatar(e.K.Images(), a, rw.jid, false, int32(side))})
	}
	c.Pop()
	c.NextAxis(ui.AxisY)
	c.NextSize(ui.Grow(1), ui.Children(1))
	c.Push(c.Box(0, "text"))
	k.NextWidth(ui.Pct(1))
	rexui.Label(k, rw.title, rexui.LabelOpts{Color: row.Text()})
	if rw.sub != "" {
		k.NextWidth(ui.Pct(1))
		rexui.Label(k, rw.sub, rexui.LabelOpts{Style: rexui.TextCaption, Color: row.Text2()})
	}
	c.Pop()
	if meta := s.meta(e, rw); meta != "" {
		rexui.Label(k, meta, rexui.LabelOpts{Color: row.Text2(), MetaPt: ztheme.T.MetaPt})
	}
	p.EndRow()
}

// meta is what a row says at its end: the time of a message, and the
// account when there are several.
func (s *Screen) meta(e *screen.Env, rw *result) string {
	var b strings.Builder
	if rw.ts > 0 {
		var stamp [64]byte
		b.Write(format.AppendChatStamp(stamp[:0], i18n.Current(), time.Unix(rw.ts, 0), e.S.Now()))
	}
	if len(e.S.Accounts) > 1 {
		if a := s.acct(e, rw.acct); a != nil {
			if b.Len() > 0 {
				b.WriteString("  ")
			}
			b.WriteString(model.S(accountName(a)))
		}
	}
	return b.String()
}

func accountName(a *state.Account) []byte {
	if n := a.Model.Me.Name(); len(n) > 0 {
		return n
	}
	return model.Phone(a.Model.Me.ID())
}

func sectionName(sec section) string {
	switch sec {
	case secRecent:
		return i18n.T("Recent")
	case secActions:
		return i18n.T("Actions")
	case secChats:
		return i18n.T("Chats")
	case secPeople:
		return i18n.T("People")
	case secMessages:
		return i18n.T("Messages")
	}
	return i18n.T("Files and links")
}

func (s *Screen) acct(e *screen.Env, i int) *state.Account {
	if i < 0 || i >= len(e.S.Accounts) {
		return nil
	}
	return e.S.Accounts[i]
}

// ask sends the text to every account's archive once the typing rests.
func (s *Screen) ask(e *screen.Env) {
	if s.query == s.sent {
		return
	}
	if wait := debounce - time.Since(s.changed); wait > 0 {
		e.C().WakeIn(int64(wait))
		return
	}
	s.sent = s.query
	for _, a := range e.S.Accounts {
		a.Model.Answer(abi.EventTagSearchHits).Clear()
		if s.query == "" || !a.Model.Linked() {
			continue
		}
		cmd := a.Cmd(abi.CommandTagSearchMessages)
		cmd.SearchMessages.Query = []byte(s.query)
		a.Send(cmd)
	}
}

func (s *Screen) sourcesChanged(e *screen.Env) bool {
	n := len(e.S.Accounts)
	changed := s.locale != i18n.Current() || len(s.gens) != n
	s.locale = i18n.Current()
	if len(s.gens) != n {
		s.gens = make([]resultSource, n)
	}
	for i, a := range e.S.Accounts {
		m := a.Model
		g := resultSource{serial: a.Serial, linked: m.Linked(), chats: m.Chats.Gen(), contacts: m.Contacts.Gen(), me: m.Me.Gen(), hits: m.Answer(abi.EventTagSearchHits).Gen()}
		if g != s.gens[i] {
			s.gens[i], changed = g, true
		}
	}
	return changed
}

// collect builds the rows for the text.
func (s *Screen) collect(e *screen.Env) {
	s.rows = s.rows[:0]
	var count [numSections]int
	add := func(rw result) {
		if count[rw.sec] < caps[rw.sec] {
			count[rw.sec]++
			rw.serial = e.S.Accounts[rw.acct].Serial
			key := ui.KeyN(ui.Key(rw.serial), uint64(rw.sec))
			key = ui.KeyN(key, uint64(rw.act))
			rw.key = ui.HashString(ui.HashString(key, model.S(rw.jid)), model.S(rw.msg))
			s.rows = append(s.rows, rw)
		}
	}
	if s.query != "" && e.S.Acct() != nil && wordsMatch(i18n.T("Space colour")+" "+spaceColourWords, s.needle) {
		add(result{sec: secActions, acct: e.S.Active, act: actSpaceColour, title: i18n.T("Space colour…"), ic: s.ic.palette})
	}
	seen := map[string]bool{} // messages already listed: account and id
	for ai, a := range e.S.Accounts {
		m := a.Model
		if !m.Linked() {
			continue
		}
		order := m.Chats.Order()
		if s.query == "" {
			for _, ref := range order {
				ch := m.Chats.At(ref)
				if ch.Locked() || ch.Archived() {
					continue
				}
				add(result{sec: secRecent, acct: ai, jid: ch.ID(), title: model.S(title(a, ch)), sub: preview(ch)})
			}
			continue
		}
		// chats: the name first, its start before its middle
		var later []result
		for _, ref := range order {
			ch := m.Chats.At(ref)
			if ch.Locked() {
				continue
			}
			t := title(a, ch)
			folded := format.Fold(model.S(t))
			switch {
			case strings.HasPrefix(folded, s.needle):
				add(result{sec: secChats, acct: ai, jid: ch.ID(), title: model.S(t), sub: preview(ch)})
			case strings.Contains(folded, s.needle) || strings.Contains(format.Fold(model.S(m.GroupSearchNames(ch))), s.needle):
				later = append(later, result{sec: secChats, acct: ai, jid: ch.ID(), title: model.S(t), sub: preview(ch)})
			}
		}
		for _, rw := range later {
			add(rw)
		}
		// people with no chat yet
		for i := 0; i < m.Contacts.Len(); i++ {
			ct := m.Contacts.At(i)
			id := ct.ID()
			if m.Me.Is(id) || m.Chats.Find(id) != 0 || !strings.Contains(format.Fold(model.S(ct.DisplayName())), s.needle) {
				continue
			}
			add(result{sec: secPeople, acct: ai, jid: id, title: model.S(ct.DisplayName()), sub: model.S(format.AppendPhone(nil, model.S(model.Phone(id)))), person: true})
		}
		// messages in the conversations already loaded: at once
		for _, ref := range order {
			ch := m.Chats.At(ref)
			if ch.Locked() {
				continue
			}
			v := m.Conversation(ch.ID())
			if v == nil {
				continue
			}
			for i := v.Len() - 1; i >= 0; i-- {
				msg := v.At(i)
				if txt := msg.Text(); len(txt) > 0 && strings.Contains(format.Fold(model.S(txt)), s.needle) {
					key := a.ID + "/" + string(msg.ID())
					if !seen[key] {
						seen[key] = true
						s.addMessage(add, ai, a, ch, msg.ID(), msg.Kind(), txt, msg.Time())
					}
				}
			}
		}
		// and the archive's answer, once it has come
		ans := m.Answer(abi.EventTagSearchHits)
		if ev := ans.Event(); ans.Has() && ev != nil && string(ev.SearchHits.Query) == s.sent {
			for j := 0; j < ans.Len(); j++ {
				ev, x := ans.Item(j)
				if ev == nil {
					break
				}
				hm := &ev.SearchHits.Messages[x]
				key := a.ID + "/" + string(hm.ID)
				if seen[key] {
					continue
				}
				ref := m.Chats.Find(hm.Chat)
				ch, ok := m.Chats.Get(ref)
				if !ok || ch.Locked() {
					continue
				}
				seen[key] = true
				s.addMessage(add, ai, a, ch, hm.ID, hm.Content.Tag, hitText(hm), hm.Timestamp)
			}
		}
		// pictures by the text in them, read on this Mac (state/derived.go)
		s.pics = a.SearchImageText(s.pics[:0], []byte(s.needle), caps[secFiles])
		for _, h := range s.pics {
			key := a.ID + "/" + h.Msg
			ch, ok := m.Chats.Get(m.Chats.Find([]byte(h.Chat)))
			if seen[key] || !ok || ch.Locked() {
				continue
			}
			seen[key] = true
			s.addMessage(add, ai, a, ch, []byte(h.Msg), abi.ContentTagImage, []byte(h.Line), 0)
		}
	}
	// the sections in their order, stable within each, each under its
	// header
	sortSections(s.rows)
	s.items = s.items[:0]
	for i := range s.rows {
		if i == 0 || s.rows[i].sec != s.rows[i-1].sec {
			s.items = append(s.items, -1-int(s.rows[i].sec))
		}
		s.items = append(s.items, i)
	}
}

// addMessage adds a message hit: a file or a link under Files and links,
// the rest under Messages, with the chat and the matched text.
func (s *Screen) addMessage(add func(result), ai int, a *state.Account, ch model.Chat, id []byte, kind abi.ContentTag, txt []byte, ts int64) {
	rw := result{sec: secMessages, acct: ai, jid: ch.ID(), msg: append([]byte(nil), id...), ts: ts,
		title: model.S(title(a, ch)), sub: snippet(model.S(txt), s.needle)}
	switch kind {
	case abi.ContentTagDocument:
		rw.sec, rw.ic = secFiles, s.ic.doc
	case abi.ContentTagImage:
		rw.sec, rw.ic = secFiles, s.ic.photo
	case abi.ContentTagVideo:
		rw.sec, rw.ic = secFiles, s.ic.video
	default:
		if bytes.Contains(txt, []byte("http://")) || bytes.Contains(txt, []byte("https://")) {
			rw.sec, rw.ic = secFiles, s.ic.link
		}
	}
	if rw.sec == secFiles {
		// a file is named by itself (a link by its address), its chat under it
		rw.title, rw.sub = rw.sub, model.S(title(a, ch))
		if rw.ic == s.ic.link {
			rw.title = link(model.S(txt))
		}
	}
	add(rw)
}

// hitText is the text a hit matched in: its text, a caption or a file name.
func hitText(m *abi.Message) []byte {
	c := &m.Content
	var text []byte
	switch c.Tag {
	case abi.ContentTagText:
		text = c.Text.Text
	case abi.ContentTagInteractive:
		text = c.Interactive.Text
	case abi.ContentTagDocument:
		text = c.Document.Caption
		if len(text) == 0 {
			text = c.Document.FileName
		}
	case abi.ContentTagImage:
		text = c.Image.Caption
	case abi.ContentTagVideo:
		text = c.Video.Caption
	}
	if len(text) > 0 {
		return text
	}
	return []byte(format.ContentSummary(c))
}

// snippet is a line of txt round the needle's first match: from the start
// of a word a little before it, so the match is in sight.
func snippet(txt, needle string) string {
	txt = strings.Join(strings.Fields(txt), " ")
	i := strings.Index(format.Fold(txt), needle)
	if i > 24 {
		// the folded text keeps the original's byte offsets for ASCII;
		// elsewhere this only moves the start of the line
		start := i - 18
		if sp := strings.LastIndexByte(txt[:start], ' '); sp >= 0 && start-sp < 12 {
			start = sp + 1
		}
		for start > 0 && txt[start]&0xC0 == 0x80 {
			start--
		}
		txt = "…" + txt[start:]
	}
	return txt
}

// link is the first address in txt, without its scheme: what a link row is
// named by.
func link(txt string) string {
	for _, f := range strings.Fields(txt) {
		for _, sch := range [...]string{"https://", "http://"} {
			if i := strings.Index(f, sch); i >= 0 {
				return strings.TrimSuffix(f[i+len(sch):], "/")
			}
		}
	}
	return txt
}

func sortSections(rows []result) {
	// insertion sort: the rows are few and nearly in order
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0 && rows[j].sec < rows[j-1].sec; j-- {
			rows[j], rows[j-1] = rows[j-1], rows[j]
		}
	}
}

func title(a *state.Account, ch model.Chat) []byte { return a.Model.ChatName(ch) }

func preview(ch model.Chat) string {
	if !ch.HasLast() {
		return ""
	}
	return model.S(ch.Preview())
}

// wordsMatch reports whether needle (folded) starts one of words' words.
func wordsMatch(words, needle string) bool {
	for _, w := range strings.Fields(format.Fold(words)) {
		if strings.HasPrefix(w, needle) {
			return true
		}
	}
	return strings.HasPrefix(format.Fold(words), needle) // more than one word typed
}

// open opens a result, in its account.
func (s *Screen) open(e *screen.Env, rw result) {
	st := e.S
	if st.Lock.Locked {
		return
	}
	if rw.act == actSpaceColour {
		s.close(e)
		st.Req.SpaceColour = true // the shell opens it (ui/shell/menu.go)
		st.Touch()
		return
	}
	a := s.acct(e, rw.acct)
	if a == nil || a.Serial != rw.serial || !a.Model.Linked() {
		return
	}
	ref := a.Model.Chats.Find(rw.jid)
	if rw.person {
		if ref != 0 || a.Model.Contacts.Find(rw.jid) < 0 {
			return
		}
	} else if ch, ok := a.Model.Chats.Get(ref); !ok || ch.Locked() || (rw.sec == secRecent && ch.Archived()) {
		return
	}
	s.close(e)
	if rw.acct != st.Active {
		st.SwitchAccount(rw.acct)
	}
	st.Page = state.PageChats
	switch {
	case rw.person:
		a.StartChat(rw.jid, []byte(rw.title), nil)
	case rw.msg != nil:
		st.OpenMessageIn(a.ID, rw.jid, rw.msg)
	default:
		a.SetMode(state.ListChats)
		a.OpenChat(ref)
	}
	// The palette is how one goes to a chat to write in it.
	st.Req.FocusComposer = true
	st.Touch()
}

// close closes the overlay.
func (s *Screen) close(e *screen.Env) {
	e.S.Spotlight = false
	e.S.SplitPicker = false
	e.C().SetFocus(0)
	e.S.Touch()
	s.reset()
}

func (s *Screen) reset() {
	s.pal.Hide()
	s.split = splitPicker{}
	s.query, s.needle, s.sent = "", "", ""
	s.rows, s.items = s.rows[:0], s.items[:0]
}
