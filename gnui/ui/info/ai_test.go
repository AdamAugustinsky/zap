package info_test

import (
	"testing"

	"gonativeui/ui"

	"zapfast/abi"
	"zapfast/agent"
	"zapfast/state"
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
