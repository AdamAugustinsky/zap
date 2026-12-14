package aiaccess

import (
	"testing"

	"gonativeui/app"
	"gonativeui/ui"
	"gonativeui/widget/widgettest"

	"zapfast/abi"
	"zapfast/agent"
	"zapfast/core/fake"
	"zapfast/state"
	"zapfast/ui/screen"
)

// Exercise the AI tab's overview at the width available beside its chat list.
type overviewTestWindow struct{ Overview }

func (*overviewTestWindow) Init(*screen.Env) error               { return nil }
func (*overviewTestWindow) Config(*state.State) app.WindowConfig { return app.WindowConfig{} }
func (p *overviewTestWindow) Build(e *screen.Env) {
	w, h := e.C().Size()
	p.Overview.Build(e, screen.Rect{W: float32(w), H: float32(h)})
}

type overviewRig struct {
	*widgettest.Rig
	s     *state.State
	panel *Overview
}

func newOverviewRig(t *testing.T, width int) *overviewRig {
	t.Helper()
	s, p := state.New(), new(overviewTestWindow)
	s.AddAccount("1", nil, fake.New(nil))
	s.OpenAI(s.Acct(), 0)
	win := screen.NewWindow(s, state.WinSettings, p, nil, nil)
	r := &overviewRig{widgettest.Open(t, p.Config(s), width, 1300, 1, win), s, &p.Overview}
	r.Offscreen().UI.SetSystemAppearance(ui.Appearance{Known: true})
	r.Frames(4)
	return r
}

func (r *overviewRig) text(s string) bool {
	_, ok := r.Find(ui.RoleLabel, s)
	return ok
}

func (r *overviewRig) choose(name, option string) {
	r.Play(widgettest.Click(ui.RoleComboBox, name), widgettest.Idle(2), widgettest.Click(ui.RoleListItem, option), widgettest.Idle(2))
}

func (r *overviewRig) chats(chats ...abi.Chat) {
	r.s.Acct().Model.Event(&abi.Event{Tag: abi.EventTagChats, Chats: abi.EventChats{Batch: 1, Last: true, Chats: chats}})
	r.Frames(3)
}

func TestAIOverview(t *testing.T) {
	const ada = "393331234567@s.whatsapp.net"
	r := newOverviewRig(t, 720)
	r.s.Acct().Settings.AI = map[string]agent.Grant{ada: {Write: true, Wake: true}}
	r.Frames(2)
	if !r.text("Let AI agents use chosen chats") || r.text("Connect an agent") {
		t.Fatal("while off, the switch must remain visible and setup commands hidden")
	}
	// The chats that have a grant show while it is off too, so they can be
	// looked over before it is turned on.
	if !r.text("Chats with AI access") || !r.text("Reply with approval · starts your agent") {
		t.Fatalf("the chat with a grant is not listed")
	}
	r.Click(ui.RoleSwitch, "Let AI agents use chosen chats")
	if !r.s.Settings.AIAccess {
		t.Fatal("the switch did not turn AI access on")
	}
	r.Frames(2)
	for _, want := range []string{"Connect an agent", "Claude Code", "Codex", "opencode", "Agent to start", "Replies per hour", "Recent activity"} {
		if !r.text(want) {
			t.Errorf("on: no %q", want)
		}
	}
	if r.text("Custom command") {
		t.Error("the custom command shows with no custom agent chosen")
	}
	r.choose("Agent to start", "Claude Code")
	if r.s.Settings.AIRunner.Kind != agent.RunnerClaude {
		t.Fatalf("runner = %+v", r.s.Settings.AIRunner)
	}
	r.choose("Replies per hour", "5")
	if r.s.Settings.AICap != 5 {
		t.Errorf("hourly limit = %d", r.s.Settings.AICap)
	}
	r.Click(ui.RoleButton, "Remove")
	if len(r.s.Acct().Settings.AI) != 0 {
		t.Fatalf("the grant stayed: %+v", r.s.Acct().Settings.AI)
	}
	r.Frames(2)
	if !r.text("Choose a chat to give it AI access.") {
		t.Errorf("no empty state")
	}
}

func TestAIOverviewOpensGrantAndSavesCommand(t *testing.T) {
	const group = "100@g.us"
	r := newOverviewRig(t, 330)
	r.s.Acct().SetAIGrant([]byte(group), agent.Grant{Write: true})
	r.chats(abi.Chat{ID: []byte(group), Name: []byte("Engines"), Kind: abi.ChatKindGroup, GroupSubjectKnown: true})
	r.choose("Agent to start", "Custom command")
	r.AuditLayout("narrow AI overview")
	r.Play(widgettest.Click(ui.RoleTextField, "Custom command"), widgettest.Type("  example-agent  "), widgettest.Idle(2))
	r.panel.Leave(r.s)
	if got := r.s.Settings.AIRunner.Command; got != "example-agent" {
		t.Fatalf("leaving the pane lost a pending command: %q", got)
	}
	r.Click(ui.RoleButton, "Engines")
	if r.s.Page != state.PageAI || r.s.AIChat == 0 || r.s.AIChat != r.s.Acct().Model.Chats.Find([]byte(group)) || r.s.Acct().Open != 0 {
		t.Fatal("clicking a grant should open its permissions without entering the conversation")
	}
}

func TestAIOverviewOmitsExpiredLockedAndChannelGrants(t *testing.T) {
	r := newOverviewRig(t, 720)
	r.s.Acct().Settings.AI = map[string]agent.Grant{
		"1@s.whatsapp.net": {Write: true, Expires: r.s.Now().Unix() - 1},
		"2@s.whatsapp.net": {},
		"3@newsletter":     {},
	}
	r.chats(abi.Chat{ID: []byte("2@s.whatsapp.net"), Locked: true})
	if _, canRemove := r.Find(ui.RoleButton, "Remove"); !r.text("Choose a chat to give it AI access.") || canRemove {
		t.Error("unavailable grants counted as active chats")
	}
}

func TestAIOverviewOpensGrantOnItsOwnAccount(t *testing.T) {
	r := newOverviewRig(t, 330)
	jid := []byte("321@s.whatsapp.net")
	first := r.s.Acct()
	first.SetAIGrant(jid, agent.Grant{})
	r.chats(abi.Chat{ID: jid, Name: []byte("Ada")})
	other := r.s.AddAccount("2", nil, fake.New(nil))
	other.SetAIGrant(jid, agent.Grant{Write: true})
	other.Model.Event(&abi.Event{Tag: abi.EventTagChats, Chats: abi.EventChats{Batch: 1, Last: true, Chats: []abi.Chat{
		{ID: jid, Name: []byte("Ada at work")},
	}}})
	r.Frames(3)
	r.Click(ui.RoleButton, "Ada at work")
	if r.s.Acct() != other || r.s.AIChat == 0 || r.s.AIChat != other.Model.Chats.Find(jid) {
		t.Fatal("the same chat on two accounts must open the selected account's grant")
	}
	r.s.OpenAI(other, 0)
	r.Frames(3)
	r.Click(ui.RoleButton, "Remove all")
	if len(first.Settings.AI) != 0 || len(other.Settings.AI) != 0 {
		t.Fatal("Remove all left a grant on one account")
	}
}
