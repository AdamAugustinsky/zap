package aiaccess

import (
	"bytes"
	"time"

	"gonativeui/platform"
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/agent"
	"zapfast/format"
	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	"zapfast/ui/screen"
)

// beginColumn starts the AI tab's scrollable settings column. The width is
// the space for controls inside a card, after any legacy scroll bar.
func beginColumn(e *screen.Env, r screen.Rect, key string, scroll *base.ScrollState) (base.ScrollView, float32) {
	k, c := e.K.Kit, e.C()
	e.Begin(r, key)
	e.TabInBuildOrder()
	v := k.BeginScroll(i18n.T("AI access"), scroll, base.ScrollVertical)
	room := r.W
	if b := c.Rect(v.Inner); b[2] > b[0] {
		room = min(room, b[2]-b[0])
	}
	side := e.Pt(16)
	if room < e.Pt(400) {
		side = e.Pt(12)
	}
	side = max(side, theme.Snap((room-e.Pt(640))/2))
	c.NextPadding(side, e.Pt(16), side, e.Pt(24))
	c.NextAxis(ui.AxisY)
	c.NextGap(e.Pt(12))
	c.NextSize(ui.Pct(1), ui.Children(1))
	c.Push(c.Box(0, "ai settings column"))
	return v, max(0, room-2*side-2*e.Pt(rexui.CardLook.Pad))
}

// endColumn closes the settings column and its scroll view.
func endColumn(e *screen.Env, v base.ScrollView) {
	k := e.K.Kit
	e.C().Pop()
	k.CloseScrollContent(&v)
	rexui.ScrollBars(k, &v)
	k.CloseScroll(&v)
	e.End()
}

// controlRow begins a wrapping title and trailing control in an AI card.
// End it with k.EndContainer.
func controlRow(k *base.Kit, title string) {
	k.NextGap(8)
	k.BeginContainer(ui.AxisX, ui.CrossCenter, title, ui.Pct(1), ui.Children(1), 0)
	rexui.LabelBytes(k, base.StrBytes(title), rexui.LabelOpts{Style: rexui.TextSemibold, Wrap: true})
}

// detail draws the explanation below an AI control.
func detail(k *base.Kit, text string) {
	rexui.LabelBytes(k, base.StrBytes(text), rexui.LabelOpts{Style: rexui.TextCallout, Color: rexui.Of(theme.Label2), Wrap: true})
}

// Editor edits one chat's permission, wake policy and instructions in the AI
// tab, independently of which conversation is open.
type Editor struct {
	// Inspector identifies the chat in the scroll view when the toolbar
	// shows only the AI title, as it does beside a split conversation.
	Inspector bool
	scroll    base.ScrollState
	brief     *rexui.TextAreaState
	owner     state.AcctRef
	jid       []byte
	loaded    string // saved instructions when loaded
	initial   string // the drawn fallback normalizes newlines to spaces
	granted   bool
	levels    [3]string
	stamp     []byte
}

// Init makes the instructions editor once per window. A drawn field is
// available even when the window cannot provide a hosted text view.
func (x *Editor) Init(e *screen.Env) {
	x.release()
	var w *platform.Window
	if e.A != nil {
		w = e.A.Win
	}
	x.brief, _ = rexui.NewTextArea(w, rexui.TextAreaSetup{
		Placeholder: i18n.T("What should it do in this chat?"), MaxLen: agent.BriefMax,
		MinLines: 3, MaxLines: 8,
	})
	e.S.OnLock(x, func(*state.State) { x.Leave() })
	e.S.OnQuit(x, func(*state.State) { x.release() })
	e.S.OnAccountGone(x, func(_ *state.State, serial uint64) {
		if x.owner.A != nil && x.owner.Serial == serial {
			x.drop()
		}
	})
}

func (x *Editor) release() {
	if x.brief != nil {
		x.Leave()
		x.brief.Release()
		x.brief = nil
	}
}

// Leave keeps the current draft on navigation, including when there will
// be no further frame in which the text area can observe losing focus.
func (x *Editor) Leave() {
	if x.owner.A == nil {
		return
	}
	if x.granted && x.owner.Valid() {
		a := x.owner.A
		if a.AITarget(a.Model.Chats.Find(x.jid)) {
			if ed := x.brief.Editor(); ed != nil {
				ed.CommitComposition()
			}
			x.save()
		}
	}
	x.drop()
}

func (x *Editor) drop() {
	x.owner = state.AcctRef{}
	x.jid = x.jid[:0]
	x.scroll = base.ScrollState{}
	x.load(agent.Grant{}, false)
}

func (x *Editor) load(g agent.Grant, ok bool) {
	x.loaded, x.granted = g.Brief, ok
	if err := x.brief.SetText([]byte(g.Brief)); err != nil {
		_ = x.brief.SetText(nil)
	}
	x.initial = string(x.brief.Text())
}

// Re-read before saving. A pending edit may neither recreate a revoked or
// expired grant nor undo other changes to this chat's permission.
func (x *Editor) save() {
	if string(x.brief.Text()) == x.initial {
		return
	}
	a := x.owner.A
	g, ok := a.AIGrant(x.jid)
	if !ok || g.Brief != x.loaded {
		return
	}
	g.Brief = string(x.brief.Text())
	a.SetAIGrant(x.jid, g)
	g, ok = a.AIGrant(x.jid)
	x.load(g, ok)
}

// Build draws controls for the selected chat below the AI tab's header.
func (x *Editor) Build(e *screen.Env, r screen.Rect, a *state.Account, ch model.Chat) {
	if !a.AITarget(ch.Ref()) {
		x.Leave()
		return
	}
	fresh := x.owner != a.Ref() || !bytes.Equal(x.jid, ch.ID())
	if fresh {
		x.Leave()
		x.owner = a.Ref()
		x.jid = append(x.jid[:0], ch.ID()...)
	}
	// A pending control press in one chat must never apply to the next.
	key := e.C().Fmt().Str("ai chat ").Uint64(a.Serial).Byte('/').Int(int(ch.Ref())).String()
	v, width := beginColumn(e, r, key, &x.scroll)
	if fresh {
		e.C().SetScroll(v.Inner, 0, 0)
	}
	if x.Inspector {
		k := e.K.Kit
		const size = 56
		image := screen.Avatar(k.Images(), a, ch.ID(), true, int32(e.Pt(size)))
		name := a.Model.ChatName(ch)
		k.NextGap(8)
		k.BeginContainer(ui.AxisY, ui.CrossCenter, "identity", ui.Pct(1), ui.Children(1), 0)
		rexui.Avatar(k, model.S(name), rexui.AvatarOpts{Size: size, Image: image})
		rexui.LabelBytes(k, name, rexui.LabelOpts{Style: rexui.TextHeadline})
		k.EndContainer()
	}
	g, ok := x.permission(e, a, width)
	if ok != x.granted || g.Brief != x.loaded {
		x.load(g, ok)
	}
	if ok {
		x.options(e, a, g)
		x.report(e, a)
	}
	if x.Inspector && rexui.Button(e.K.Kit, i18n.T("AI settings"), rexui.ButtonOpts{}).Clicked {
		e.S.OpenAI(a, 0)
	}
	endColumn(e, v)
}

func (x *Editor) permission(e *screen.Env, a *state.Account, width float32) (agent.Grant, bool) {
	k := e.K.Kit
	g, ok := Grant(e, a, x.jid)
	level := 0
	switch {
	case ok && g.Write:
		level = 2
	case ok:
		level = 1
	}
	card := rexui.BeginCard(k, "access", rexui.CardOpts{})
	title := i18n.T("What an AI agent may do in this chat")
	rexui.LabelBytes(k, base.StrBytes(title), rexui.LabelOpts{Style: rexui.TextSemibold, Wrap: true})
	x.levels = [3]string{i18n.T("Off"), i18n.T("Read only"), i18n.T("Read and reply")}
	fits := func(size theme.Size) bool {
		style := k.Theme().Sizes[size]
		room := width
		for _, label := range x.levels {
			room -= k.TextWidth(style.Font.Font, label) + 2*style.PadX
		}
		return room >= 0
	}
	size := theme.SizeRegular
	if !fits(size) {
		size = theme.SizeSmall
		if !fits(size) {
			x.levels[1] = i18n.P("AI access", "Read")
		}
	}
	if rexui.SegmentedControl(k, title, &level, x.levels[:], rexui.SegmentedOpts{Size: size}).Changed {
		if level == 0 {
			a.ClearAIGrant(x.jid)
		} else {
			g.Write = level == 2
			a.SetAIGrant(x.jid, g)
		}
		g, ok = a.AIGrant(x.jid)
	}
	if !ok {
		detail(k, i18n.T("An agent you connect reads only the chats you turn this on for, and answers only where you allow it. What it reads there goes to that agent and the company that runs it."))
	}
	rexui.EndCard(k, &card)
	return g, ok
}

func (x *Editor) options(e *screen.Env, a *state.Account, g agent.Grant) {
	k, c := e.K.Kit, e.C()
	card := rexui.BeginCard(k, "automation", rexui.CardOpts{})
	toggle := func(title string, on *bool) bool {
		controlRow(k, title)
		sw := rexui.Switch(k, "###toggle", on, rexui.SwitchOpts{})
		c.SetSemNameBytes(sw.ID, base.StrBytes(title))
		k.EndContainer()
		return sw.Changed
	}
	if g.Write {
		ask := !g.Auto
		if toggle(i18n.T("Ask me before each reply"), &ask) {
			g.Auto = !ask
			a.SetAIGrant(x.jid, g)
		}
		if g.Auto {
			detail(k, i18n.T("Replies go out from your account without you seeing them first."))
		} else {
			detail(k, i18n.T("Each reply waits above the message field until you send or discard it."))
		}
		rexui.Separator(k, rexui.SeparatorOpts{Hairline: true})
	}
	if toggle(i18n.T("Start my agent when a message arrives"), &g.Wake) {
		a.SetAIGrant(x.jid, g)
	}
	var warning string
	switch {
	case !e.S.Settings.AIAccess:
		warning = i18n.T("AI access is turned off for all chats.")
	case g.Wake && e.S.Settings.AIRunner.Kind == "":
		warning = i18n.T("Choose an agent in AI settings.")
	}
	if warning != "" {
		detail(k, warning)
		if !x.Inspector && rexui.Button(k, i18n.T("AI settings"), rexui.ButtonOpts{}).Clicked {
			e.S.OpenAI(a, 0)
		}
	}
	rexui.EndCard(k, &card)
	card = rexui.BeginCard(k, "brief", rexui.CardOpts{})
	title := i18n.T("Instructions for the agent")
	rexui.LabelBytes(k, base.StrBytes(title), rexui.LabelOpts{Style: rexui.TextSemibold, Wrap: true})
	f := rexui.TextArea(k, title, x.brief, rexui.TextAreaOpts{})
	if !f.Focused && !f.Composing {
		x.save()
	}
	rexui.EndCard(k, &card)
}

func (x *Editor) report(e *screen.Env, a *state.Account) {
	s := e.S.Agent
	if s == nil {
		return
	}
	k := e.K.Kit
	if s.Running(a.ID, string(x.jid)) {
		detail(k, i18n.T("Your agent is working on this chat…"))
	}
	if rep, ok := s.Report(a.ID, string(x.jid)); ok && rep.Text != "" {
		card := rexui.BeginCard(k, "report", rexui.CardOpts{})
		title := i18n.T("The agent's last report")
		if rep.Failed {
			title = i18n.T("The agent's last run failed")
		}
		x.stamp = format.AppendMomentStamp(x.stamp[:0], i18n.Current(), time.Unix(rep.At, 0), e.S.Now())
		rexui.Label(k, e.C().Fmt().Str(title).Str(" · ").Str(string(x.stamp)).String(), rexui.LabelOpts{Style: rexui.TextSemibold, Wrap: true})
		detail(k, rep.Text)
		rexui.EndCard(k, &card)
	}
}
