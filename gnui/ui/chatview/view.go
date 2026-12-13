// Package chatview is a chat's light pane, bound to the chat it is given
// rather than to the account's open one: its transcript, as quiet bubbles
// with their day, sender, quote and time, and a composer of its own (the
// native text view, its draft the chat's). The chat floating over the
// desktop (Pip) and the peek use the same transcript rows. It has
// none of the full conversation's menus, selection, search or players:
// media shows as what it is. (The split view's panes are the whole
// conversation: ui/shell/split.go.)
package chatview

import (
	"strings"
	"time"

	"gonativeui/platform"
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
	"zapfast/ui/conversation/av"
	"zapfast/ui/conversation/kinds"
	"zapfast/ui/conversation/mkey"
	"zapfast/ui/screen"
)

// maxText is the most bytes a message's text takes, as the main composer's.
const maxText = 65536

// shownMax is the most messages a pane lays out, the newest.
const shownMax = 400

// View is one light pane's state: its chat, its scroll and its composer.
type View struct {
	name   string // its boxes' identity: two panes of one window differ
	comp   *rexui.ComposerState
	scroll base.ScrollState
	rows   Rows

	acct *state.Account
	ref  model.ChatRef
	chat []byte // the bound chat's ID: its draft

	age        int     // frames since the chat was bound: the scroll to its end
	count      int     // messages last frame: a new one at the foot follows
	first      []byte  // the oldest message last frame: older ones above keep the place
	fromBottom float32 // how far above its foot the reader was last frame, pixels
	keep       int     // frames to hold that place while older messages come in
	label      string  // the composer's: "Reply to" the chat, its identity the pane's
	title      string
	lang       i18n.Locale
}

// New is a pane whose boxes are named name ("split", "pip").
func New(name string) *View { return &View{name: name} }

// Init makes the composer in the window (a native text view; the drawn
// field offscreen), at the window's Init.
func (v *View) Init(e *screen.Env) error {
	var w *platform.Window
	if e.A != nil {
		w = e.A.Win
	}
	st, err := rexui.NewComposer(w, rexui.ComposerSetup{Placeholder: i18n.T("Type a message"), MaxLen: maxText, Enter: enterPolicy(e.S)})
	v.comp = st
	if v.acct != nil && len(v.chat) > 0 {
		_ = st.SetText(v.acct.Model.Draft(v.chat))
	}
	return err
}

// Release keeps the draft and frees the composer's view: its window closed.
func (v *View) Release() {
	v.Unbind()
	if v.comp != nil {
		v.comp.Release()
		v.comp = nil
	}
}

func enterPolicy(st *state.State) platform.EnterPolicy {
	if st.Settings.EnterSends {
		return platform.EnterSends
	}
	return platform.CmdEnterSends
}

// Bind makes ch of a the pane's chat: the draft of the chat it had is kept,
// and ch's comes into the composer.
func (v *View) Bind(a *state.Account, ch model.Chat) {
	title := Title(a, ch)
	if v.label == "" || v.title != string(title) || v.lang != i18n.Current() {
		v.title, v.lang = string(title), i18n.Current()
		v.label = i18n.Format(i18n.T("Reply to {chat}"), "{chat}", v.title) + "###" + v.name + " composer"
	}
	if v.acct == a && v.ref == ch.Ref() {
		return
	}
	v.Unbind()
	v.acct, v.ref = a, ch.Ref()
	v.chat = append(v.chat[:0], ch.ID()...)
	v.age, v.count, v.keep, v.fromBottom = 0, 0, 0, 0
	v.first = v.first[:0]
	v.scroll = base.ScrollState{}
	if v.comp != nil {
		_ = v.comp.SetText(a.Model.Draft(ch.ID()))
	}
}

// Unbind leaves the chat: its draft goes to the archive, where the main
// composer and a restart find it.
func (v *View) Unbind() {
	a := v.acct
	if a == nil || len(v.chat) == 0 {
		v.acct, v.ref = nil, 0
		return
	}
	var text []byte
	if v.comp != nil {
		text = v.comp.Text()
	}
	if !hasContent(text) {
		text = nil
	}
	a.Model.SetDraft(v.chat, text)
	cmd := a.Cmd(abi.CommandTagSaveDraft)
	cmd.SaveDraft.Chat, cmd.SaveDraft.Text = v.chat, text
	a.Send(cmd)
	v.acct, v.ref = nil, 0
	v.rows = Rows{}
	v.chat = v.chat[:0]
}

// Chat is the bound chat's account and ref.
func (v *View) Chat() (*state.Account, model.ChatRef) { return v.acct, v.ref }

// Transcript builds the chat's messages in a scroll view that takes the
// height the parent leaves, w pixels wide.
func (v *View) Transcript(e *screen.Env, a *state.Account, ch model.Chat, w float32) {
	k := e.K
	c := k.Context()
	v.age++
	cv := a.Model.Conversation(ch.ID())
	k.NextHeight(ui.Grow(1))
	k.NextWidth(ui.Pct(1))
	sv := k.BeginScroll(v.name+" messages", &v.scroll, base.ScrollVertical)
	c.NextAxis(ui.AxisY)
	c.NextGap(e.Pt(ztheme.T.RowGap))
	pad := e.Pt(theme.Space4)
	c.NextPadding(pad, e.Pt(theme.Space3), pad, e.Pt(theme.Space3))
	c.NextSize(ui.Pct(1), ui.Children(1))
	c.Push(c.Box(0, "list"))
	n := 0
	if cv == nil || cv.Len() == 0 {
		rexui.Label(k.Kit, i18n.T("Loading…"), rexui.LabelOpts{Color: rexui.Of(theme.Label2)})
	} else {
		n = cv.Len()
		if cv.LoadingOlder() {
			rexui.Label(k.Kit, i18n.T("Loading…"), rexui.LabelOpts{Color: rexui.Of(theme.Label2), Style: rexui.TextCaption})
		}
		maxW := (w - 2*pad) * 0.78
		v.rows.Build(e, a, ch, cv, shownMax, maxW)
	}
	c.Pop()
	k.CloseScrollContent(&sv)
	v.place(e, a, ch, cv, sv, n)
	rexui.ScrollBars(k.Kit, &sv)
	k.CloseScroll(&sv)
}

// place keeps the scroll where the reader wants it: at the foot when the
// chat opens and when a message comes in while they are there (their own
// always), where they were when older messages come in above, and it asks
// for older ones when they reach the top.
func (v *View) place(e *screen.Env, a *state.Account, ch model.Chat, cv *model.Conversation, sv base.ScrollView, n int) {
	c := e.C()
	content, view := c.ScrollExtent(sv.Inner)
	_, y := c.Scroll(sv.Inner)
	var oldest []byte
	newMine := false
	if cv != nil && n > 0 {
		oldest = cv.At(0).ID()
		newMine = n > v.count && cv.At(n-1).FromMe()
	}
	switch {
	case v.age <= 3:
		c.SetScroll(sv.Inner, 0, 1e9)
	case len(v.first) > 0 && string(oldest) != string(v.first) && n > v.count:
		v.keep = 3 // older messages came in above
	case n != v.count && (v.fromBottom < e.Pt(48) || newMine):
		c.SetScroll(sv.Inner, 0, 1e9)
	}
	if v.keep > 0 {
		v.keep--
		c.SetScroll(sv.Inner, 0, float64(max(content[1]-view[1]-v.fromBottom, 0)))
	} else {
		v.fromBottom = max(content[1]-view[1]-float32(y), 0)
	}
	if v.age > 3 && v.keep == 0 && y < float64(e.Pt(24)) && content[1] > view[1] && cv != nil && !cv.LoadingOlder() {
		a.LoadOlderIn(ch.ID(), true)
	}
	v.count = n
	v.first = append(v.first[:0], oldest...)
}

// Rows holds the text substitutes for media a compact transcript cannot draw.
type Rows struct {
	acct      uint64
	conv      *model.Conversation
	gen       uint32
	lang      i18n.Locale
	text      map[int]string
	quoteName []byte
	decoded   abi.Message
}

// Build draws the newest messages in a floating chat or peek. Each local
// day gets one divider and each bubble keeps its own send time.
func (rows *Rows) Build(e *screen.Env, a *state.Account, ch model.Chat, cv *model.Conversation, limit int, maxW float32) {
	if rows.acct != a.Serial || rows.conv != cv || rows.gen != cv.Gen() || rows.lang != i18n.Current() {
		clear(rows.text)
		rows.acct, rows.conv, rows.gen, rows.lang = a.Serial, cv, cv.Gen(), i18n.Current()
	}
	c := e.C()
	now := e.S.Now().Local()
	var prev model.Message
	var prevDay time.Time
	for i := max(cv.Len()-limit, 0); i < cv.Len(); i++ {
		m := cv.At(i)
		if m.Kind() == abi.ContentTagCall {
			continue
		}
		at := time.Unix(m.Time(), 0)
		newDay := prevDay.IsZero() || format.DaysSince(prevDay, at) != 0
		run := !newDay && prev.FromMe() == m.FromMe() && string(prev.Sender()) == string(m.Sender())
		if newDay {
			var day [96]byte
			c.NextSize(ui.Pct(1), ui.Children(1))
			c.Push(c.Box(0, c.Fmt().Str("day ").Int(i).String()))
			label := format.AppendDayLabel(day[:0], i18n.Current(), at, now)
			rexui.DateDivider(e.K.Kit, string(label), rexui.DateDividerOpts{Pill: true})
			c.Pop()
		} else if !run {
			c.NextSize(ui.Px(1), ui.Px(e.Pt(max(ztheme.T.RunGap-ztheme.T.RowGap, 0))))
			c.Box(0, c.Fmt().Str("gap ").Int(i).String())
		}
		rows.bubble(e, a, ch, m, i, !run, maxW, e.K.Theme())
		prev, prevDay = m, at
	}
}

// Composer builds the line to write in at the pane's foot; Enter (or the
// send button) sends to the bound chat. It reports whether it has the
// keyboard.
func (v *View) Composer(e *screen.Env, a *state.Account, ch model.Chat) bool {
	k := e.K
	c := k.Context()
	if v.comp == nil {
		return false
	}
	c.NextSize(ui.Pct(1), ui.Px(k.Theme().Lines.Hairline))
	c.NextBG(k.Theme().Colors[theme.Separator])
	c.Box(ui.DrawBackground, "composer line")
	pad := e.Pt(theme.Space3)
	c.NextPadding(pad, e.Pt(theme.Space2), pad, pad)
	c.NextSize(ui.Pct(1), ui.Children(1))
	c.Push(c.Box(0, "compose"))
	k.NextWidth(ui.Pct(1))
	if why := noSend(ch); why != "" {
		rexui.Label(k.Kit, why, rexui.LabelOpts{Color: rexui.Of(theme.Label2), Style: rexui.TextCaption})
		c.Pop()
		return false
	}
	sig := rexui.Composer(k.Kit, v.label, v.comp, rexui.ComposerOpts{})
	if sig.Changed && !sig.Composing {
		text := v.comp.Text()
		if hasContent(text) {
			a.Model.SetDraft(ch.ID(), text)
		} else if len(a.Model.Draft(ch.ID())) > 0 {
			a.Model.SetDraft(ch.ID(), nil)
		}
	}
	if sig.Submitted {
		if text := v.comp.Text(); hasContent(text) {
			if err := a.SendText(ch.Ref(), text); err == nil {
				_ = v.comp.SetText(nil)
				a.Model.SetDraft(ch.ID(), nil)
			}
		}
	}
	c.Pop()
	return sig.Focused
}

// Focus gives the composer the keyboard.
func (v *View) Focus(e *screen.Env) {
	if v.comp != nil {
		v.comp.Focus(e.K.Kit)
	}
}

// noSend is why nothing can be sent in ch, as the main composer says it;
// "" when something can.
func noSend(ch model.Chat) string {
	switch {
	case ch.Kind() == abi.ChatKindBroadcast && ch.Left():
		return i18n.T("You left this channel")
	case ch.Kind() == abi.ChatKindBroadcast:
		return i18n.T("Channels are read-only in Zap")
	case ch.Locked():
		return i18n.T("Locked chats are read-only in Zap")
	case ch.Left():
		return i18n.T("You left this group")
	case ch.ReadOnly():
		return strings.Replace(i18n.T("Only {admins} can send messages"), "{admins}", i18n.T("admins"), 1)
	}
	return ""
}

func hasContent(b []byte) bool {
	for _, x := range b {
		if x != ' ' && x != '\n' && x != '\t' && x != '\r' {
			return true
		}
	}
	return false
}

// bubble is message m of chat ch, the i-th of its conversation: its sender
// (in a group, first of a run), the message it quotes, its text or what it
// is, and its time; at most maxW pixels wide.
func (rows *Rows) bubble(e *screen.Env, a *state.Account, ch model.Chat, m model.Message, i int, first bool, maxW float32, r *theme.Resolved) {
	k := e.K
	c := k.Context()
	mine := m.FromMe()
	c.NextSize(ui.Pct(1), ui.Children(1))
	c.NextAxis(ui.AxisX)
	if mine {
		c.NextJustify(ui.JustifyEnd)
	}
	c.Push(c.Box(0, c.Fmt().Str("row ").Int(i).String()))
	fill := rexui.BubbleLook.Incoming.RGBA(r)
	if mine {
		fill = rexui.BubbleLook.Outgoing.RGBA(r)
	}
	c.NextBG(fill)
	c.NextRadius(e.Pt(ztheme.T.BubbleRadius))
	c.NextPadding(e.Pt(ztheme.T.BubblePadX), e.Pt(ztheme.T.BubblePadY), e.Pt(ztheme.T.BubblePadX), e.Pt(ztheme.T.BubblePadY))
	c.NextAxis(ui.AxisY)
	c.NextGap(e.Pt(ztheme.T.NameGap))
	c.NextSize(ui.Children(1), ui.Children(1))
	c.Push(c.Box(ui.DrawBackground, "bubble"))
	if first && ch.Group() && !mine {
		who := a.Model.PersonName(m.Sender(), m.SenderName())
		rexui.Label(k.Kit, model.S(who), rexui.LabelOpts{Style: rexui.TextSemibold, Color: rexui.Of(theme.Label2)})
	}
	text := model.S(m.Text())
	media := false
	if a == e.Acct() && (kinds.Has(m) || av.Has(m)) {
		// the message's own block, as the transcript draws it: a photo, a
		// video or a GIF that plays, a voice note, a document, a place
		media = mediaBlock(e, a, ch, m, maxW)
		if media && kinds.Has(m) && kinds.Caption(m) == kinds.Nowhere {
			text = "" // the block shows its text itself
		}
	}
	if !media && m.Kind() != abi.ContentTagText && m.Kind() != abi.ContentTagInteractive {
		text = rows.fallback(m)
	}
	textW := min(maxW, k.TextWidth(r.Styles[theme.StyleBody].Font, text)+e.Pt(2))
	if _, _, summary, ok := m.Quote(); ok {
		rows.quoteName, _, _ = a.Model.AppendQuoteName(rows.quoteName[:0], m, &rows.decoded)
		rows.decoded.Release()
		textW = max(textW, quote(e, rows.quoteName, summary, maxW, r))
	}
	if text != "" {
		k.NextWidth(ui.Px(textW))
		rexui.Label(k.Kit, text, rexui.LabelOpts{Wrap: true})
	}
	c.NextSize(ui.Pct(1), ui.Children(1))
	c.NextAxis(ui.AxisX)
	c.NextJustify(ui.JustifyEnd)
	c.Push(c.Box(0, "foot"))
	var stamp [16]byte
	rexui.LabelBytes(k.Kit, format.AppendClock(stamp[:0], time.Unix(m.Time(), 0)), rexui.LabelOpts{Color: rexui.Of(theme.Label2), MetaPt: ztheme.T.BubbleTimePt})
	c.Pop()
	c.Pop()
	c.Pop()
}

// fallback keeps the caption intact when a media block is unavailable.
func (rows *Rows) fallback(m model.Message) string {
	if text, ok := rows.text[m.Index()]; ok {
		return text
	}
	var msg abi.Message
	if m.Decode(&msg) != nil {
		return model.S(m.Text())
	}
	var text string
	if len(m.Text()) == 0 || m.Kind() == abi.ContentTagUnsupported {
		text = format.ContentSummary(&msg.Content)
	} else {
		text = format.ContentLabel(&msg.Content) + " · " + string(m.Text())
	}
	if rows.text == nil {
		rows.text = make(map[int]string)
	}
	rows.text[m.Index()] = text
	return text
}

// mediaBlock builds m's media in the bubble, at most maxW wide, as the
// transcript does (kinds, av), for chat ch, which need not be the open
// one; it reports whether there was a block to build.
func mediaBlock(e *screen.Env, a *state.Account, ch model.Chat, m model.Message, maxW float32) bool {
	mkey.EnterIn(a, ch.Ref())
	defer mkey.Enter(nil)
	isKinds := kinds.Has(m)
	var w, h float32
	if isKinds {
		w, h = kinds.Size(e, m, maxW)
	} else {
		w, h = av.Size(e, m, maxW)
	}
	if w < 1 || h < 1 {
		return false
	}
	c := e.C()
	c.NextSize(ui.Px(w), ui.Px(h))
	c.Push(c.Box(0, "block"))
	rr := screen.Rect{W: w, H: h}
	if isKinds {
		kinds.Build(e, m, rr)
	} else {
		av.Build(e, m, rr)
	}
	c.Pop()
	return true
}

// quote is the message a bubble answers: a bar, who wrote it and a line of
// it, in a nested plate. It returns its width.
func quote(e *screen.Env, name, summary []byte, maxW float32, r *theme.Resolved) float32 {
	k := e.K
	c := k.Context()
	who := model.S(name)
	line := model.S(summary)
	f := r.Styles[theme.StyleBody].Font
	inner := e.Pt(theme.Space2)
	w := min(maxW, max(k.TextWidth(f, who), k.TextWidth(f, line))+2*inner+e.Pt(theme.Space1))
	c.NextBG(theme.WithAlpha(r.Colors[theme.Label], 0.06))
	c.NextRadius(e.Pt(ztheme.Nested()))
	c.NextPadding(inner, e.Pt(theme.Space1), inner, e.Pt(theme.Space1))
	c.NextAxis(ui.AxisY)
	c.NextSize(ui.Px(w), ui.Children(1))
	c.Push(c.Box(ui.DrawBackground, "quote"))
	k.NextWidth(ui.Pct(1))
	rexui.Label(k.Kit, who, rexui.LabelOpts{Style: rexui.TextCaption, Color: rexui.Of(theme.Accent)})
	k.NextWidth(ui.Pct(1))
	rexui.Label(k.Kit, line, rexui.LabelOpts{Style: rexui.TextCaption, Color: rexui.Of(theme.Label2)})
	c.Pop()
	return w
}

// Title is a chat's name as the list writes it.
func Title(a *state.Account, ch model.Chat) []byte { return a.Model.ChatName(ch) }
