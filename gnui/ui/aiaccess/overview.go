package aiaccess

import (
	"strconv"
	"strings"
	"time"

	"gonativeui/icon"
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/agent"
	"zapfast/format"
	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	ztheme "zapfast/theme"
	"zapfast/ui/screen"
)

// Overview holds the AI tab's app-wide controls and the saved permissions
// for individual chats across accounts.
type Overview struct {
	kit          *base.Kit
	scroll       base.ScrollState
	command      ui.TextBuffer
	commandDirty bool
	providers    [3]icon.ID
	mcp          string
	stamp        []byte
}

var aiCaps = [...]int{5, 10, 20, 50}

// Leave commits a command when navigating away, even if the field will
// never draw another frame to observe the focus change.
func (s *Overview) Leave(st *state.State) {
	if !s.commandDirty {
		return
	}
	s.commandDirty = false
	if v := strings.TrimSpace(s.command.String()); v != st.Settings.AIRunner.Command {
		st.Settings.AIRunner.Command = v
		st.SettingsChanged()
	}
}

// Build draws a scrollable column under the AI settings toolbar.
func (s *Overview) Build(e *screen.Env, r screen.Rect) {
	k, c := e.K.Kit, e.C()
	if s.kit != k {
		s.kit = k
		s.command.Max = 2000
		s.command.Reserve(2000)
		claude, codex := ztheme.BrandIcons(ztheme.ToolIcon)
		s.providers = [3]icon.ID{
			k.AddIcon(claude),
			k.AddIcon(codex),
			k.AddIcon(ztheme.ToolIcon("terminal")),
		}
		s.mcp = `"` + agent.MCPPath() + `" ` + agent.MCPArg
	}
	v, width := beginColumn(e, r, "ai overview", &s.scroll)
	st := &e.S.Settings
	card := rexui.BeginCard(k, "master", rexui.CardOpts{})
	title := i18n.T("Let AI agents use chosen chats")
	controlRow(k, title)
	sw := rexui.Switch(k, "###master", &st.AIAccess, rexui.SwitchOpts{})
	c.SetSemNameBytes(sw.ID, base.StrBytes(title))
	if sw.Changed {
		e.S.SettingsChanged()
	}
	k.EndContainer()
	detail(k, i18n.T("An agent you connect reads only the chats you turn this on for, and answers only where you allow it. What it reads there goes to that agent and the company that runs it."))
	rexui.EndCard(k, &card)

	s.aiChatsBlock(e)
	if st.AIAccess {
		s.aiConnectBlock(e)
		s.automation(e, width)
		s.aiActivityBlock(e)
	} else {
		s.Leave(e.S)
	}
	endColumn(e, v)
}

func (s *Overview) automation(e *screen.Env, width float32) {
	k, st := e.K.Kit, &e.S.Settings
	card := rexui.BeginCard(k, "automation", rexui.CardOpts{})
	title := i18n.T("Agent to start")
	runners := [...]string{i18n.P("agent", "None"), "Claude Code", i18n.T("Custom command")}
	sel := 0
	switch st.AIRunner.Kind {
	case agent.RunnerClaude:
		sel = 1
	case agent.RunnerCustom:
		sel = 2
	}
	controlRow(k, title)
	k.NextWidth(ui.Px(min(e.Pt(200), max(e.Pt(120), width*0.58))))
	if e.K.Select(title, &sel, runners[:]).Changed {
		s.Leave(e.S)
		st.AIRunner.Kind = [...]string{"", agent.RunnerClaude, agent.RunnerCustom}[sel]
		e.S.SettingsChanged()
	}
	k.EndContainer()
	detail(k, i18n.T("Started when a message arrives in a chat that asks for it. Claude Code runs with Zap's tools only: no files, no shell, no web."))
	if st.AIRunner.Kind == agent.RunnerCustom {
		if !s.commandDirty && string(s.command.Bytes()) != st.AIRunner.Command {
			s.command.SetString(st.AIRunner.Command)
		}
		k.NextWidth(ui.Pct(1))
		hint := `my-agent --mcp-config "$ZAP_MCP_CONFIG"`
		if width < e.Pt(320) {
			hint = `my-agent "$ZAP_MCP_CONFIG"`
		}
		sig := rexui.TextField(k, i18n.T("Custom command"), &s.command, hint, rexui.FieldOpts{})
		s.commandDirty = s.commandDirty || sig.Changed
		if sig.Submitted || !sig.Focused {
			s.Leave(e.S)
		}
		detail(k, i18n.T("Runs in your shell with the prompt on its standard input. Zap cannot limit what it does: give it nothing but Zap's tools."))
	}

	rexui.Separator(k, rexui.SeparatorOpts{Hairline: true})
	title = i18n.T("Replies per hour")
	controlRow(k, title)
	limit := st.AICap
	if limit <= 0 {
		limit = agent.DefaultCap
	}
	sel = 2
	var caps [len(aiCaps)]string
	for i, n := range aiCaps {
		caps[i] = strconv.Itoa(n)
		if n == limit {
			sel = i
		}
	}
	k.NextWidth(k.Fixed(96))
	if e.K.Select(title, &sel, caps[:]).Changed {
		st.AICap = aiCaps[sel]
		e.S.SettingsChanged()
	}
	k.EndContainer()
	detail(k, i18n.T("The most an agent sends to one chat in an hour without asking you."))
	rexui.EndCard(k, &card)
}

// aiConnectBlock gives each provider its own local setup command.
func (s *Overview) aiConnectBlock(e *screen.Env) {
	k := e.K.Kit
	card := rexui.BeginCard(k, "connect", rexui.CardOpts{})
	rexui.Label(k, i18n.T("Connect an agent"), rexui.LabelOpts{Style: rexui.TextSemibold, Wrap: true})
	detail(k, i18n.T("Run one of these once in a terminal. The agent then finds Zap's tools by itself, while Zap is open."))
	claude, codex := BrandColors(k.Theme())
	for i, it := range [...]struct {
		name, prefix string
		ink          uint32
	}{
		{"Claude Code", "claude mcp add --scope user zap -- ", claude},
		{"Codex", "codex mcp add zap -- ", codex},
		{"opencode", "opencode mcp add --global zap -- ", k.Theme().Colors[theme.Label]},
	} {
		k.NextGap(8)
		k.BeginContainer(ui.AxisX, ui.CrossCenter, it.name, ui.Pct(1), ui.Children(1), 0)
		screen.IconSlot(k, s.providers[i], it.ink, 28)
		k.NextWidth(ui.Pct(1))
		rexui.Label(k, it.name, rexui.LabelOpts{})
		label := e.C().Fmt().Str(i18n.T("Copy command")).Str("###copy").Int(i).String()
		if rexui.Button(k, label, rexui.ButtonOpts{}).Clicked {
			if set := e.C().ClipboardSet; set != nil {
				set([]byte(it.prefix + s.mcp))
				e.S.Toast([]byte(i18n.T("Copied")), false)
			}
		}
		k.EndContainer()
	}
	rexui.EndCard(k, &card)
}

// aiGrantLine is what a chat's grant allows, in a line.
func aiGrantLine(g agent.Grant) string {
	line := grantMode(g).Summary()
	if g.Wake {
		line += " · " + i18n.T("starts your agent")
	}
	return line
}

// aiChatsBlock lists every chat with access, on every account, each with
// the button that takes it back.
func (s *Overview) aiChatsBlock(e *screen.Env) {
	k := e.K.Kit
	c := e.C()
	card := rexui.BeginCard(k, "grants", rexui.CardOpts{})
	defer rexui.EndCard(k, &card)
	var chats []aiChat
	for _, a := range e.S.Accounts {
		for _, jid := range sortedGrants(a) {
			g, ok := Grant(e, a, []byte(jid))
			if !ok {
				continue
			}
			name := jid
			ref := a.Model.Chats.Find([]byte(jid))
			if ch, loaded := a.Model.Chats.Get(ref); loaded {
				if ch.Locked() {
					continue
				}
				name = string(a.Model.ChatName(ch))
			}
			chats = append(chats, aiChat{a, ref, jid, name, g})
		}
	}
	controlRow(k, i18n.T("Chats with AI access"))
	if len(chats) > 0 && rexui.Button(k, i18n.T("Remove all"), rexui.ButtonOpts{Variant: rexui.ButtonDestructive}).Clicked {
		e.S.ClearAIGrants()
		chats = nil
	}
	k.EndContainer()
	if len(chats) == 0 {
		detail(k, i18n.T("Choose a chat to give it AI access."))
		return
	}
	if !e.S.Settings.AIAccess {
		detail(k, i18n.T("AI access is turned off for all chats."))
	}
	for _, chat := range chats {
		k.NextGap(8)
		key := c.Fmt().Str("ai chat ").Uint64(ui.HashString(chat.account.Serial, chat.jid)).String()
		k.BeginContainer(ui.AxisX, ui.CrossCenter, key, ui.Pct(1), ui.Children(1), 0)
		line := aiGrantLine(chat.grant)
		if len(e.S.Accounts) > 1 {
			line = chat.account.Name() + " · " + line
		}
		// A saved grant can be withdrawn even before the chat loads.
		k.BeginDisabled(chat.ref == 0)
		p := k.PressState("open", base.HoverOn)
		p.Name = chat.name
		c.NextSemValueBytes(base.StrBytes(line))
		c.NextAxis(ui.AxisY)
		c.NextRadius(e.Pt(rexui.ListRowLook.Radius))
		c.NextBG(theme.WithAlpha(rexui.ListRowLook.Hover.RGBA(k.Theme()), p.Hot))
		k.BeginPress(&p, ui.RoleButton, ui.Pct(1), ui.Children(1), ui.DrawBackground, nil)
		k.NextWidth(ui.Pct(1))
		rexui.LabelBytes(k, base.StrBytes(chat.name), rexui.LabelOpts{Color: rexui.Of(theme.Link)})
		k.NextWidth(ui.Pct(1))
		rexui.LabelBytes(k, base.StrBytes(line), rexui.LabelOpts{Style: rexui.TextCaption, Color: rexui.Of(theme.Label2), Wrap: true})
		k.FocusRing(p.ID, p.Visual, e.Pt(rexui.ListRowLook.Radius))
		open := k.EndPress(&p).Clicked
		k.EndDisabled()
		if open {
			s.Leave(e.S)
			e.S.OpenAI(chat.account, chat.ref)
		}
		if rexui.Button(k, i18n.T("Remove")+"###remove", rexui.ButtonOpts{}).Clicked {
			chat.account.ClearAIGrant([]byte(chat.jid))
		}
		k.EndContainer()
	}
}

type aiChat struct {
	account   *state.Account
	ref       model.ChatRef
	jid, name string
	grant     agent.Grant
}

// sortedGrants are the ids of a's chats with access, in a steady order.
func sortedGrants(a *state.Account) []string {
	ids := make([]string, 0, len(a.Settings.AI))
	for jid := range a.Settings.AI {
		ids = append(ids, jid)
	}
	for i := 1; i < len(ids); i++ { // a few chats: insertion sort
		for j := i; j > 0 && ids[j] < ids[j-1]; j-- {
			ids[j], ids[j-1] = ids[j-1], ids[j]
		}
	}
	return ids
}

// aiDid says what an activity entry records.
func aiDid(d *agent.Did) string {
	switch d.Kind {
	case agent.DidRead:
		return i18n.Format(i18n.T("read {} messages"), "{}", strconv.Itoa(d.N))
	case agent.DidSearch:
		return i18n.T("searched the chat")
	case agent.DidSend:
		return i18n.T("sent a reply")
	case agent.DidPropose:
		return i18n.T("proposed a reply")
	case agent.DidApprove:
		return i18n.T("you sent its reply")
	case agent.DidDiscard:
		return i18n.T("you discarded its reply")
	case agent.DidEdit:
		return i18n.T("you rewrote its reply")
	case agent.DidRefuse:
		return i18n.T("was stopped by the hourly limit")
	case agent.RunStarted:
		return i18n.T("was started by a message")
	case agent.RunFinished:
		return i18n.T("finished")
	case agent.RunFailed:
		return i18n.T("failed")
	case agent.RunSkipped:
		return i18n.T("was not started: too many runs this hour")
	}
	return ""
}

// aiActivityShown is how many of the latest entries the section lists.
const aiActivityShown = 8

// aiActivityBlock is what agents did lately, newest first. It names chats
// and counts messages, and never shows what one said.
func (s *Overview) aiActivityBlock(e *screen.Env) {
	k := e.K.Kit
	c := e.C()
	card := rexui.BeginCard(k, "activity", rexui.CardOpts{})
	defer rexui.EndCard(k, &card)
	rexui.Label(k, i18n.T("Recent activity"), rexui.LabelOpts{Style: rexui.TextSemibold})
	var list []agent.Did
	if e.S.Agent != nil {
		list = e.S.Agent.Activity()
	}
	if len(list) == 0 {
		rexui.Label(k, i18n.T("Nothing yet."), rexui.LabelOpts{Style: rexui.TextCallout, Color: rexui.Of(theme.Label2)})
		return
	}
	now := e.S.Now()
	for i := range list[:min(len(list), aiActivityShown)] {
		d := &list[i]
		s.stamp = format.AppendMomentStamp(s.stamp[:0], i18n.Current(), time.Unix(d.At, 0), now)
		who := d.Agent
		if who == "" {
			who = i18n.T("An agent")
		}
		line := c.Fmt().Str(string(s.stamp)).Str(" · ").Str(d.Name).Str(" · ").Str(who).Str(" · ").Str(aiDid(d)).String()
		k.BeginContainer(ui.AxisX, ui.CrossCenter, c.Fmt().Str("ai did ").Int(i).String(), ui.Pct(1), ui.Children(1), 0)
		rexui.LabelBytes(k, base.StrBytes(line), rexui.LabelOpts{Style: rexui.TextCallout, Color: rexui.Of(theme.Label2), Wrap: true})
		k.EndContainer()
	}
}
