package conversation

import (
	"strconv"
	"testing"

	"gonativeui/ui"
	"zapfast/abi"
	"zapfast/model"
)

func TestTranscriptContentAndOrderChanges(t *testing.T) {
	r := newRig(t)
	a := msg(ada, "a", base0, true, "first")
	b := msg(ada, "b", base0+120, false, "second")
	r.open(ada, a, b)
	tr := &r.scr.t
	v := r.a.Model.Conversation([]byte(ada))
	check := func(ids ...string) {
		t.Helper()
		if len(tr.ids) != len(ids) || tr.st.Len() != len(ids) {
			t.Fatalf("rows %d/%d, want %d", len(tr.ids), tr.st.Len(), len(ids))
		}
		var bottom float32
		for i, id := range ids {
			if tr.ids[i] != itemID([]byte(id)) || tr.index(tr.ids[i]) != i || string(v.At(i).ID()) != id {
				t.Fatalf("row %d: want %s", i, id)
			}
			bounds := r.node(ui.RoleLabel, string(v.At(i).Text())).Bounds
			if i > 0 && bounds[1] < bottom {
				t.Fatalf("rendered row %s is above its predecessor", id)
			}
			bottom = bounds[3]
		}
	}
	update := func(m abi.Message) {
		r.f.Emit(&abi.Event{Tag: abi.EventTagMessageUpdated, MessageUpdated: abi.EventMessageUpdated{Message: m}})
		r.Frames(3)
	}
	// The buffers swap only on an order rebuild, even if the diff is empty.
	for _, event := range []string{"reaction", "delivery", "edit", "identical-page", "loading"} {
		t.Run(event, func(t *testing.T) {
			order := &tr.ids[0]
			switch event {
			case "reaction":
				a.Reactions = []abi.Reaction{{Sender: []byte(ada), Emoji: []byte("👍")}}
				update(a)
				r.must(ui.RoleButton, "👍")
			case "delivery":
				a.Status = abi.DeliveryDelivered
				update(a)
				if v.At(0).Status() != a.Status {
					t.Fatal("stale delivery")
				}
			case "edit":
				a.Content.Text.Text = []byte("edited first")
				a.Edited = true
				update(a)
				r.mustNot(ui.RoleLabel, "first")
			case "identical-page":
				r.page(ada, false, true, a, b)
			case "loading":
				v.SetLoadingOlder(true)
				r.Frames(3)
			}
			check("a", "b")
			if order != &tr.ids[0] {
				t.Fatal("content-only event rebuilt order")
			}
		})
	}
	r.page(ada, true, true, msg(ada, "p", base0-60, false, "prepended"))
	check("p", "a", "b")
	r.page(ada, true, true, msg(ada, "f", base0+60, false, "backfill"))
	check("p", "a", "f", "b")
	a.Timestamp = base0 + 180
	update(a)
	check("p", "f", "b", "a")
	r.f.Emit(&abi.Event{Tag: abi.EventTagMessageDeleted, MessageDeleted: abi.EventMessageDeleted{Chat: []byte(ada), ID: []byte("f")}})
	r.Frames(3)
	check("p", "b", "a")
	r.mustNot(ui.RoleLabel, "backfill")

	// A deletion and two appends before the same frame grow the list,
	// but the old order is no longer a prefix.
	r.f.Emit(&abi.Event{Tag: abi.EventTagMessageDeleted, MessageDeleted: abi.EventMessageDeleted{Chat: []byte(ada), ID: []byte("b")}})
	r.page(ada, false, true, msg(ada, "c", base0+240, false, "third"), msg(ada, "d", base0+300, false, "fourth"))
	check("p", "a", "c", "d")
	if tr.index(itemID([]byte("b"))) != -1 {
		t.Fatal("deleted message still indexed")
	}
}

// loadHistory delivers n synthetic messages numbered from zero.
func loadHistory(s *model.Store, n int) {
	e := abi.Event{Tag: abi.EventTagMessages}
	e.Messages.Chat = []byte(ada)
	page := make([]abi.Message, 250)
	for start := 0; start < n; start += len(page) {
		e.Messages.Messages = page[:min(n-start, len(page))]
		for i := range e.Messages.Messages {
			page[i] = msg(ada, strconv.Itoa(start+i), base0+int64(start+i), false, "message")
		}
		e.Messages.Last = start+len(page) >= n
		s.Event(&e)
	}
}

func TestTranscriptAppendDuringBackfill(t *testing.T) {
	const n = 33_000 // enough to spread the list's rebuild over frames
	s := model.New()
	v := s.Open([]byte(ada))
	var tr transcript
	live := func(id string, ts int64) {
		s.Event(&abi.Event{Tag: abi.EventTagIncoming, Incoming: abi.EventIncoming{
			Chat: []byte(ada), Message: msg(ada, id, ts, false, "live"),
		}})
		tr.sync(v)
	}
	live("first", base0+n)
	loadHistory(s, n)
	tr.sync(v) // grows the index and prepends the older messages
	live("next", base0+n+1)
	live("last", base0+n+2)
	for frame := uint32(1); tr.st.Pending() && frame < 1000; frame++ {
		tr.st.Sync(frame)
	}
	if tr.st.Pending() || tr.st.Len() != n+3 || len(tr.ids) != n+3 {
		t.Fatalf("after backfill: %d published, %d indexed", tr.st.Len(), len(tr.ids))
	}
	for i := range tr.ids {
		id := itemID(v.At(i).ID())
		if tr.ids[i] != id || tr.st.ID(i) != id || tr.index(id) != i {
			t.Fatalf("wrong order or index at row %d", i)
		}
	}
}
