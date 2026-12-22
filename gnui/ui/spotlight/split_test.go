package spotlight

import (
	"slices"
	"strconv"
	"testing"

	"gonativeui/ui"
	"gonativeui/widget/widgettest"

	"zapfast/abi"
	"zapfast/core/fake"
	"zapfast/model"
	"zapfast/state"
	"zapfast/ui/screen"
	"zapfast/ui/shell"
)

func splitRig(t *testing.T) (*widgettest.Rig, *state.State, *fake.Core) {
	t.Helper()
	st := state.New()
	sh, err := shell.New(st, &screen.Set{Spotlight: New(), MorePanes: []screen.PaneScreens{{}}})
	if err != nil {
		t.Fatal(err)
	}
	f := fake.New(nil)
	st.AddAccount("first", nil, f)
	link := &abi.Event{Tag: abi.EventTagLink}
	link.Link.Status.Tag = abi.LinkStatusTagConnected
	f.Emit(link, &abi.Event{Tag: abi.EventTagChats, Chats: abi.EventChats{Batch: 1, Last: true, Chats: []abi.Chat{
		{ID: []byte("1@s.whatsapp.net"), Name: []byte("Ada"), LastActivity: 3, Unread: 1},
		{ID: []byte("2@s.whatsapp.net"), Name: []byte("Grace"), LastActivity: 2},
		{ID: []byte("3@s.whatsapp.net"), Name: []byte("Locked chat"), LastActivity: 4, Locked: true},
	}}})
	r := widgettest.Open(t, shell.Config(st), 1200, 720, 1, sh)
	r.Frames(3)
	st.Spotlight, st.SplitPicker = true, true
	r.Frames(3)
	return r, st, f
}

func TestSplitPickerStagesBothChats(t *testing.T) {
	r, st, f := splitRig(t)
	a := st.Acct()
	ada, grace := a.Model.Chats.Find([]byte("1@s.whatsapp.net")), a.Model.Chats.Find([]byte("2@s.whatsapp.net"))
	if _, ok := r.Find(ui.RoleListItem, "Locked chat"); ok {
		t.Fatal("picker included a locked chat")
	}
	r.Play(widgettest.Type("ada"), widgettest.Idle(2), widgettest.Key(ui.KeyEnter, 0), widgettest.Idle(3))
	if a.Open != 0 || a.Model.Chats.At(ada).Unread() != 1 || !st.Spotlight {
		t.Fatal("first choice opened or read the chat before the second choice")
	}
	if _, ok := r.Find(ui.RoleListItem, "Ada"); ok {
		t.Fatal("the same chat can be chosen twice")
	}
	r.Play(widgettest.Click(ui.RoleListItem, "Grace"), widgettest.Idle(3))
	if !slices.Equal(a.Panes(), []model.ChatRef{ada, grace}) || a.Open != grace || st.Spotlight || st.SplitPicker {
		t.Fatalf("split panes %v, active %v, palette %v", a.Panes(), a.Open, st.Spotlight)
	}
	if slices.Contains(f.SentTags(), abi.CommandTagSearchMessages) {
		t.Fatal("split picker queried the message archive")
	}
}

func TestSplitPickerDismissesWhenFirstChatLocks(t *testing.T) {
	r, st, f := splitRig(t)
	r.Play(widgettest.Click(ui.RoleListItem, "Ada"), widgettest.Idle(2))
	f.Emit(&abi.Event{Tag: abi.EventTagChatUpdated, ChatUpdated: abi.EventChatUpdated{Chat: abi.Chat{ID: []byte("1@s.whatsapp.net"), Name: []byte("Ada"), Locked: true}}})
	r.Frames(3)
	if st.Spotlight || st.SplitPicker || st.Acct().Open != 0 {
		t.Fatal("the picker kept a newly locked first choice")
	}
}

func TestSplitPickerKeepsSelectionAcrossIncomingMessages(t *testing.T) {
	r, st, f := splitRig(t)
	// Grace moves to the top while the user is about to accept Ada.
	f.Emit(&abi.Event{Tag: abi.EventTagChatUpdated, ChatUpdated: abi.EventChatUpdated{Chat: abi.Chat{ID: []byte("2@s.whatsapp.net"), Name: []byte("Grace"), LastActivity: 10}}})
	r.Frames(2)
	r.Play(widgettest.Key(ui.KeyEnter, 0), widgettest.Idle(3))
	if _, ok := r.Find(ui.RoleListItem, "Ada"); ok {
		t.Fatal("Enter chose a different first chat after the list reordered")
	}
	r.Play(widgettest.Key(ui.KeyEscape, 0), widgettest.Idle(2))
	if st.Spotlight || st.SplitPicker || st.Acct().Open != 0 {
		t.Fatal("Escape did not cancel the split")
	}
}

func TestSplitPickerCanReachLaterChats(t *testing.T) {
	r, st, f := splitRig(t)
	for i := range splitPage {
		n := strconv.Itoa(100 + i)
		f.Emit(&abi.Event{Tag: abi.EventTagChatUpdated, ChatUpdated: abi.EventChatUpdated{Chat: abi.Chat{
			ID: []byte(n + "@s.whatsapp.net"), Name: []byte("Sample " + n), LastActivity: int64(100 + i),
		}}})
	}
	r.Frames(3)
	// Filter enough rows to span two pages, then narrow the search.
	r.Play(widgettest.Type("a"), widgettest.Idle(3))
	if _, ok := r.Find(ui.RoleListItem, "Next"); !ok {
		t.Fatal("no next page")
	}
	r.Play(widgettest.Type("da"), widgettest.Idle(3), widgettest.Key(ui.KeyEnter, 0), widgettest.Idle(3))
	r.Play(widgettest.Type("grace"), widgettest.Idle(3), widgettest.Key(ui.KeyEnter, 0), widgettest.Idle(3))
	a := st.Acct()
	if !a.SplitOn() || a.Open != a.Model.Chats.Find([]byte("2@s.whatsapp.net")) {
		t.Fatal("chat outside first page did not open")
	}
}
