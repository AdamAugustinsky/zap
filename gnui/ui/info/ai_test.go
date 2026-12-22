package info_test

import (
	"testing"

	"gonativeui/ui"
	"gonativeui/widget/widgettest"

	"zapfast/abi"
	"zapfast/agent"
	"zapfast/core/fake"
	"zapfast/model"
	"zapfast/state"
	"zapfast/ui/conversation"
	"zapfast/ui/info"
	"zapfast/ui/screen"
	"zapfast/ui/shell"
)

// Chat info links to the selected chat's AI editor. Opening it grants
// nothing, a new reply grant requires approval, and Off revokes it.
func TestAIAccessOfAChat(t *testing.T) {
	r := newRig(t,
		chatSpec{id: ada, name: "Ada Lovelace"},
		chatSpec{id: grace, name: "Grace", mut: func(c *abi.Chat) { c.Locked = true }},
		chatSpec{id: "120@newsletter", name: "News"})
	r.open(grace, grace)
	r.wantNot(ui.RoleLabel, "AI access")
	r.open("120@newsletter", "120@newsletter")
	r.wantNot(ui.RoleLabel, "AI access")
	r.open(ada, ada)
	r.wantNot(ui.RoleRadio, "Read and reply")
	r.click(ui.RoleButton, "AI access · Ada Lovelace")
	if r.s.Page != state.PageAI || r.s.AIChat != r.a.Model.Chats.Find(b(ada)) {
		t.Fatal("the shortcut did not open the correct AI editor")
	}
	if _, ok := r.a.AIGrant(b(ada)); ok || r.s.Settings.AIAccess {
		t.Fatal("a chat starts with AI access")
	}
	r.click(ui.RoleRadio, "Read and reply")
	g, ok := r.a.AIGrant(b(ada))
	if !ok || !g.Write || g.Auto || g.Wake || !r.s.Settings.AIAccess {
		t.Fatalf("Read and reply gave %+v (%v), AI access on: %v", g, ok, r.s.Settings.AIAccess)
	}
	r.click(ui.RoleSwitch, "Ask me before each reply")
	r.click(ui.RoleSwitch, "Start my agent when a message arrives")
	if g, _ := r.a.AIGrant(b(ada)); g != (agent.Grant{Write: true, Auto: true, Wake: true}) {
		t.Fatalf("the switches gave %+v", g)
	}
	r.click(ui.RoleRadio, "Read only")
	if g, _ := r.a.AIGrant(b(ada)); g.Write || g.Auto || !g.Wake {
		t.Fatalf("Read gave %+v", g)
	}
	r.wantNot(ui.RoleSwitch, "Ask me before each reply") // nothing to ask about: it cannot reply
	r.click(ui.RoleRadio, "Off")
	if g, ok := r.a.AIGrant(b(ada)); ok {
		t.Fatalf("Off left %+v", g)
	}
	r.wantNot(ui.RoleTextField, "Instructions for the agent")
}

func TestAIInstructionsFollowPermissionAndChat(t *testing.T) {
	r := newRig(t, direct()...)
	r.a.SetAIGrant(b(ada), agent.Grant{})
	r.a.SetAIGrant(b(grace), agent.Grant{Brief: "Other instructions"})
	r.s.OpenAI(r.a, r.a.Model.Chats.Find(b(ada)))
	r.Frames(4)
	const field = "Instructions for the agent"
	r.click(ui.RoleTextField, field)
	r.Type("Summarize only")
	r.s.OpenAI(r.a, r.a.Model.Chats.Find(b(grace)))
	r.Frames(4)
	if g, ok := r.a.AIGrant(b(ada)); !ok || g.Brief != "Summarize only" {
		t.Fatalf("leaving the chat lost its instructions: %+v", g)
	}
	n, ok := r.Find(ui.RoleTextField, field)
	if !ok || string(r.Tree().Text(n.Value)) != "Other instructions" {
		t.Fatal("the editor did not switch to the second chat's instructions")
	}
	r.click(ui.RoleTextField, field)
	r.Type("Pending edit")
	r.a.ClearAIGrant(b(grace))
	r.s.OpenAI(r.a, 0)
	r.Frames(4)
	if _, ok := r.a.AIGrant(b(grace)); ok {
		t.Fatal("a stale instruction edit restored a revoked permission")
	}

	// The offscreen text area is a single-line field. Viewing a brief
	// written in the native, multiline editor must not reformat it.
	const instructions = "Summarize.\nDo not reply."
	r.a.SetAIGrant(b(ada), agent.Grant{Brief: instructions})
	r.s.OpenAI(r.a, r.a.Model.Chats.Find(b(ada)))
	r.Frames(4)
	r.s.OpenAI(r.a, 0)
	r.Frames(4)
	if g, _ := r.a.AIGrant(b(ada)); g.Brief != instructions {
		t.Fatal("viewing a multiline brief changed it")
	}
}

// Opening the other pane's AI controls must target that chat alone and
// must never itself grant access or turn on the master switch.
func TestAIInspectorFromSplitHeader(t *testing.T) {
	const channel = "1@newsletter"
	f := fake.New(nil)
	f.Emit(ev(abi.EventTagLink, func(e *abi.Event) { e.Link.Status.Tag = abi.LinkStatusTagConnected }),
		chatsEvent(chatSpec{id: ada, name: "Ada"}, chatSpec{id: grace, name: "Grace"},
			chatSpec{id: channel, name: "News"}, chatSpec{id: team, name: "Private", mut: func(c *abi.Chat) { c.Locked = true }}))
	s := state.New()
	sh, err := shell.New(s, &screen.Set{
		Conversation: conversation.New(), Info: info.New(),
		MorePanes: []screen.PaneScreens{{Conversation: conversation.NewPane("2")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	a := s.AddAccount("1", nil, f)
	r := &rig{Rig: widgettest.Open(t, shell.Config(s), 1660, 800, 1, sh), t: t, s: s, a: a, f: f, sh: sh}
	r.Frames(4)
	ref := func(id string) model.ChatRef { return a.Model.Chats.Find(b(id)) }
	a.OpenChat(ref(ada))
	r.Frames(3)
	if !a.OpenSplit(ref(grace)) {
		t.Fatal("could not open the second chat")
	}
	r.Frames(4)
	r.click(ui.RoleButton, "AI access") // the first pane, currently inactive
	if a.Open != ref(ada) || s.Panes.InfoView != state.InfoAI || !a.SplitOn() || s.Settings.AIAccess || len(a.Settings.AI) != 0 {
		t.Fatal("opening AI controls failed to focus the right pane or granted access")
	}
	r.click(ui.RoleRadio, "Read and reply")
	if g, ok := a.AIGrant(b(ada)); !ok || !g.Write || g.Auto || len(a.Settings.AI) != 1 {
		t.Fatal("reply access did not apply to the selected chat alone with approval on")
	}
	// Keyboard activation in a pane that is not in use is deferred
	// until its state has traded back with the live pane.
	r.click(ui.RoleButton, "Close")
	a.UsePane(ref(grace))
	r.Frames(3)
	btn := r.Must(ui.RoleButton, "AI access")
	r.Context().SetFocus(btn.Key)
	r.Play(widgettest.Key(ui.KeySpace, 0), widgettest.Idle(3))
	if a.Open != ref(ada) || s.Panes.InfoView != state.InfoAI || s.Panes.Pane != state.PaneInfo {
		t.Fatal("keyboard activation did not open the requested pane's AI controls")
	}
	a.UsePane(ref(grace))
	r.Frames(3)
	if s.Panes.Pane == state.PaneInfo {
		t.Fatal("old AI inspector stayed open after switching panes")
	}
	a.CloseSplit()
	a.OpenChat(ref(channel))
	r.Frames(3)
	r.wantNot(ui.RoleButton, "AI access")
	a.Mode = state.ListLocked
	a.OpenChat(ref(team))
	r.Frames(3)
	r.want(ui.RoleButton, "Private")
	r.wantNot(ui.RoleButton, "AI access")
}
