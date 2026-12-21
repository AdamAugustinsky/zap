package main

import (
	"fmt"
	"testing"
	"time"

	"gonativeui/ui"
	"gonativeui/widget/widgettest"

	"zapfast/abi"
	"zapfast/core"
	"zapfast/core/fake"
	"zapfast/gocore/demo"
	"zapfast/state"
	"zapfast/ui/screen"
	"zapfast/ui/shell"
)

// rig is the main window offscreen at 1100×720 points, scale 1, with every
// screen wired, over conn.
type rig struct {
	*widgettest.Rig
	s  *state.State
	sh *shell.Shell
}

func newRig(t *testing.T, conn core.Conn, with ...func(*screen.Set)) *rig {
	t.Helper()
	return newRigSized(t, conn, 0, 0, with...)
}

// newRigSized is newRig with the window w×h points (0: the default size).
// with replaces screens before the shell reads their roles (shell.New).
func newRigSized(t *testing.T, conn core.Conn, w, h float32, with ...func(*screen.Set)) *rig {
	t.Helper()
	s := state.New()
	s.Settings.WindowW, s.Settings.WindowH = w, h
	set := testScreens(true)
	for _, f := range with {
		f(set)
	}
	sh, err := shell.New(s, set)
	if err != nil {
		t.Fatal(err)
	}
	sh.Traffic, sh.Slides = true, true
	s.AddAccount("1", nil, conn)
	cfg := shell.Config(s)
	r := &rig{Rig: widgettest.Open(t, cfg, int(cfg.Width), int(cfg.Height), 1, sh), s: s, sh: sh}
	r.Offscreen().UI.SetSystemAppearance(ui.Appearance{Known: true})
	r.Frames(4)
	return r
}

func ev(tag abi.EventTag, set func(e *abi.Event)) *abi.Event {
	e := new(abi.Event)
	e.Tag = tag
	set(e)
	return e
}

func linked(f *fake.Core) {
	f.Emit(ev(abi.EventTagLink, func(e *abi.Event) { e.Link.Status.Tag = abi.LinkStatusTagConnected }),
		ev(abi.EventTagChats, func(e *abi.Event) {
			e.Chats = abi.EventChats{Batch: 1, Last: true, Chats: []abi.Chat{
				{ID: []byte("1@s.whatsapp.net"), Name: []byte("Ada Lovelace"), LastActivity: 20},
				{ID: []byte("2@s.whatsapp.net"), Name: []byte("Grace Hopper"), LastActivity: 10},
				{ID: []byte("3@s.whatsapp.net"), Name: []byte("Old Friend"), LastActivity: 5, Archived: true},
			}}
		}))
}

// Unlinked, the window is the login screen; linked, the rail and the chats.
func TestRoutesFromLoginToTheChats(t *testing.T) {
	f := fake.New(nil)
	f.Emit(ev(abi.EventTagLink, func(e *abi.Event) {
		e.Link.Status.Tag = abi.LinkStatusTagUnlinked
		e.Link.Status.Unlinked.QR, e.Link.Status.Unlinked.HasQR = []byte("qr"), true
	}))
	r := newRig(t, f)
	if _, ok := r.Find(ui.RoleButton, "Chats"); ok {
		t.Error("the rail shows while unlinked")
	}
	linked(f)
	r.Frames(3)
	for _, name := range []string{"Chats", "AI settings", "Calls", "Starred messages", "Archived", "Settings", "Switch account"} {
		if _, ok := r.Find(ui.RoleButton, name); !ok {
			t.Errorf("the rail has no %q", name)
		}
	}
	if _, ok := r.Find(ui.RoleButton, "Locked"); ok {
		t.Error("the rail offers Locked with none locked")
	}
	for _, name := range []string{"Ada Lovelace", "Grace Hopper"} {
		if _, ok := r.Find(ui.RoleListItem, name); !ok {
			t.Errorf("no chat row %q", name)
		}
	}
	if !r.s.Accounts[0].Started {
		t.Error("the core was not given its startup permit after the first frame")
	}
}

// A click on a row opens the chat (LoadChat); ⌥↓ steps to the next one;
// Escape takes the keyboard from its composer, a second closes it; the
// rail's Calls and ⌘B change the window.
func TestOpensChatsAndRunsTheShortcuts(t *testing.T) {
	f := fake.New(nil)
	linked(f)
	r := newRig(t, f)
	a := r.s.Accounts[0]
	r.Play(widgettest.Click(ui.RoleListItem, "Grace Hopper"), widgettest.Idle(2))
	if c, ok := a.OpenChatView(); !ok || string(c.Name()) != "Grace Hopper" {
		t.Fatalf("open chat %v", a.Open)
	}
	loaded := false
	for _, c := range f.Sent() {
		loaded = loaded || (c.Tag == abi.CommandTagLoadChat && string(c.LoadChat.Chat) == "2@s.whatsapp.net")
	}
	if !loaded {
		t.Errorf("sent %v", f.SentTags())
	}
	r.Play(widgettest.Key(ui.KeyUp, ui.ModAlt), widgettest.Idle(2))
	if c, _ := a.OpenChatView(); string(c.Name()) != "Ada Lovelace" {
		t.Errorf("⌥↑ opened %q", c.Name())
	}
	r.Play(widgettest.Key(ui.KeyEscape, 0), widgettest.Idle(2), widgettest.Key(ui.KeyEscape, 0), widgettest.Idle(2))
	if a.Open != 0 {
		t.Error("Escape left the chat open")
	}
	r.Play(widgettest.Click(ui.RoleButton, "Calls"), widgettest.Idle(2))
	if r.s.Page != state.PageCalls {
		t.Error("Calls is not on screen")
	}
	r.Play(widgettest.Key(ui.KeyEscape, 0), widgettest.Idle(2), widgettest.Key('B', ui.PrimaryMod()), widgettest.Idle(2))
	if r.s.Page != state.PageChats || !r.s.Panes.ListHidden {
		t.Errorf("page %v, list hidden %v", r.s.Page, r.s.Panes.ListHidden)
	}
	r.Play(widgettest.Key('/', ui.PrimaryMod()), widgettest.Idle(2))
	if r.s.Dialog.Kind != state.DialogShortcuts {
		t.Errorf("⌘/ opened dialog %v", r.s.Dialog.Kind)
	}
}

// The demo core: the shell builds over it and its chat
// list shows the demo's chats by name.
func TestShellOnTheDemoCore(t *testing.T) {
	c, err := demo.Open(core.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(3 * time.Second)
	r := newRig(t, c)
	a := r.s.Accounts[0]
	for i := 0; i < 400 && !a.Model.Chats.Loaded(); i++ {
		time.Sleep(5 * time.Millisecond)
		r.Frames(1)
	}
	r.Frames(3)
	if !a.Model.Chats.Loaded() || !a.Model.Linked() {
		t.Fatalf("the demo's chats did not arrive (linked %v)", a.Model.Linked())
	}
	if _, ok := r.Find(ui.RoleButton, "Chats"); !ok {
		t.Error("no rail")
	}
	rows := 0
	for _, n := range r.Tree().Nodes {
		if n.Role == ui.RoleListItem {
			rows++
		}
	}
	if _, ok := r.Find(ui.RoleListItem, "Ada Lovelace"); !ok || rows < 3 {
		t.Errorf("%d chat rows, Ada Lovelace's missing", rows)
	}
	// Opening a chat loads its history from the demo.
	r.Play(widgettest.Click(ui.RoleListItem, "Ada Lovelace"))
	for i := 0; i < 400 && (a.Conversation() == nil || a.Conversation().Len() == 0); i++ {
		time.Sleep(5 * time.Millisecond)
		r.Frames(1)
	}
	if v := a.Conversation(); v == nil || v.Len() == 0 {
		t.Error("the demo sent no history for Ada")
	}
}

// With the list hidden, the rail shows the chats' pictures in the list's
// order (pinned first, then the latest), one cell each, under the
// destinations and their divider: the strip's size once went to its first
// cell, which then filled the rail with a pinned chat's picture in its
// middle. The account is at the rail's foot, not in the titlebar.
func TestTheHiddenListsStripKeepsTheListsOrder(t *testing.T) {
	f := fake.New(nil)
	var chats []abi.Chat
	for i := range 6 {
		chats = append(chats, abi.Chat{ID: fmt.Appendf(nil, "%d@s.whatsapp.net", i+1), Name: fmt.Appendf(nil, "Chat %c", 'A'+i), LastActivity: int64(10 + i), Pinned: i == 0})
	}
	f.Emit(ev(abi.EventTagLink, func(e *abi.Event) { e.Link.Status.Tag = abi.LinkStatusTagConnected }),
		ev(abi.EventTagChats, func(e *abi.Event) { e.Chats = abi.EventChats{Batch: 1, Last: true, Chats: chats} }))
	r := newRig(t, f)
	r.s.Panes.ListHidden = true
	r.s.Touch()
	// Measure the compact strip once the full-width rail has folded away.
	r.Play(widgettest.Settle())
	tr := r.Tree()
	var got []string
	var top float32
	for i := range tr.Nodes {
		n := &tr.Nodes[i]
		if n.Role != ui.RoleListItem || n.Bounds[0] != 0 || len(tr.Text(n.Name)) == 0 {
			continue
		}
		if h := n.Bounds[3] - n.Bounds[1]; h != 48 {
			t.Errorf("%s is %v points high, want one cell (48), as a destination's", tr.Text(n.Name), h)
		}
		if len(got) == 0 {
			top = n.Bounds[1]
		}
		got = append(got, string(tr.Text(n.Name)))
	}
	// pinned A, then the latest first
	if want := "[Chat A Chat F Chat E Chat D Chat C Chat B]"; fmt.Sprint(got) != want {
		t.Errorf("the strip shows %v, want %v", got, want)
	}
	// the usual icon padding after the last rail action, then the divider
	last := r.Must(ui.RoleButton, "Search everything").Bounds
	if dests := last[3] + 6 + 9; top != dests {
		t.Errorf("the strip starts at %v, want under the destinations and the divider (%v)", top, dests)
	}
	if me := r.Must(ui.RoleButton, "Switch account").Bounds; me[2] > 52 || me[1] <= top {
		t.Errorf("the account switcher is at %v, want in the rail under the chats", me)
	}
}

func TestAIPageSearchAndManageAnotherChat(t *testing.T) {
	r, f := keyRig(t)
	r.open(adaJID)
	a := r.s.Acct()
	before := sentTag(f, abi.CommandTagLoadChat)
	r.Play(widgettest.Click(ui.RoleButton, "AI settings"), widgettest.Idle(3))
	if r.s.Page != state.PageAI || r.s.AIChat != 0 || r.s.Settings.AIAccess {
		t.Fatal("opening the overview changed permissions or chose a chat")
	}
	if _, ok := r.Find(ui.RoleListItem, "Old Friend"); !ok {
		t.Fatal("archived chats must be manageable too")
	}
	r.Play(widgettest.Key('F', prim), widgettest.Idle(2), widgettest.Type("hopp"), widgettest.Idle(2))
	if _, ok := r.Find(ui.RoleListItem, "Ada Lovelace"); ok {
		t.Fatal("the AI search did not filter the list")
	}
	r.Play(widgettest.Key(ui.KeyEnter, 0), widgettest.Idle(3))
	if r.s.AIChat != a.Model.Chats.Find([]byte(graceJID)) || r.openName() != "Ada Lovelace" || sentTag(f, abi.CommandTagLoadChat) != before {
		t.Fatal("selecting permissions must not load or change the open conversation")
	}
	r.Play(widgettest.Click(ui.RoleRadio, "Read and reply"), widgettest.Idle(2),
		widgettest.Click(ui.RoleListItem, "AI settings"), widgettest.Idle(3),
		widgettest.Click(ui.RoleSwitch, "Let AI agents use chosen chats"), widgettest.Idle(3))
	if g, ok := a.AIGrant([]byte(graceJID)); !ok || !g.Write || g.Auto || r.s.Settings.AIAccess {
		t.Fatal("pausing access should keep the chosen permission with approval")
	}
	r.Play(widgettest.Click(ui.RoleButton, "Chats"), widgettest.Idle(3))
	if r.s.Page != state.PageChats || r.openName() != "Ada Lovelace" {
		t.Fatal("did not resume the conversation")
	}
}

func TestAINarrowListAndPausedGrant(t *testing.T) {
	f := fake.New(nil)
	linked(f)
	r := newRigSized(t, f, 620, 640)
	r.Play(widgettest.Click(ui.RoleButton, "AI settings"), widgettest.Idle(3),
		widgettest.Click(ui.RoleListItem, "Grace Hopper"), widgettest.Idle(3),
		widgettest.Click(ui.RoleRadio, "Read and reply"), widgettest.Idle(2),
		widgettest.Click(ui.RoleButton, "Back to chats"), widgettest.Idle(3),
		widgettest.Click(ui.RoleRadio, "With access"), widgettest.Idle(3))
	if _, ok := r.Find(ui.RoleListItem, "Ada Lovelace"); ok {
		t.Fatal("ungranted chat in the list")
	}
	r.s.Settings.AIAccess = false
	r.s.SettingsChanged()
	r.Frames(3)
	n, ok := r.Find(ui.RoleListItem, "Grace Hopper")
	if !ok || string(r.Tree().Text(n.Value)) != "Paused" {
		t.Fatal("the paused grant must stay available for removal")
	}
	r.Play(widgettest.Click(ui.RoleListItem, "Grace Hopper"), widgettest.Idle(3),
		widgettest.Click(ui.RoleRadio, "Off"), widgettest.Idle(2),
		widgettest.Click(ui.RoleButton, "Back to chats"), widgettest.Idle(3))
	if _, ok := r.Find(ui.RoleListItem, "Grace Hopper"); ok {
		t.Fatal("revoked chat still shown under With access")
	}
}

// With the list hidden and no tabs, the chat's title row shares the
// titlebar band after the list's toggle; a second open chat brings the
// tabs up, and the row goes back under the band.
func TestTheHiddenListsChatRowSharesTheBand(t *testing.T) {
	r, _ := keyRig(t)
	r.s.Panes.ListHidden = true
	r.open(adaJID)
	r.Play(widgettest.Settle())
	toggle := r.Must(ui.RoleButton, "Show the chat list (⌘B)").Bounds
	call := r.Must(ui.RoleButton, "Voice call").Bounds
	if call[1] >= toggle[3] || call[3] <= toggle[1] {
		t.Errorf("the chat's row is at %v, want in the band beside the toggle %v", call, toggle)
	}
	r.open(graceJID)
	r.Play(widgettest.Settle())
	if len(r.s.Accounts[0].ChatTabs()) < 2 {
		t.Fatal("two open chats brought no tabs up")
	}
	if call := r.Must(ui.RoleButton, "Voice call").Bounds; call[1] < toggle[3] {
		t.Errorf("with tabs the chat's row is at %v, want under the band (%v)", call, toggle[3])
	}
}
