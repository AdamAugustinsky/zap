package shell

import (
	"testing"

	"gonativeui/ui"
	"gonativeui/widget/widgettest"

	"zapfast/state"
)

// A space with grain lays its tile across the window; one without lays
// none.
func TestASpacesGrain(t *testing.T) {
	p := newPaneRig(t, 1100)
	sp := state.Space{Acct: p.a.Index}
	tiles := func() bool {
		r := p.r.Context().RectOf(ui.KeyN(grainKey, 1))
		return r[2] > r[0]
	}
	p.frames()
	if tiles() {
		t.Fatal("grain without asking for it")
	}
	p.a.SetTheme(sp, state.SpaceTheme{Tint: "teal", Grain: 1})
	p.r.Play(widgettest.Settle())
	p.frames()
	if !tiles() {
		t.Fatal("a space with grain shows none")
	}
	p.a.SetTheme(sp, state.SpaceTheme{Tint: "teal"})
	p.r.Play(widgettest.Settle())
	p.frames()
	if tiles() {
		t.Error("the grain stayed once taken away")
	}
}

// Hiding the list (⌘B) with motion on, it glides away: a frame later it is
// still drawn where it was, its right edge part of the way toward the rail
// (never over it), and once it has gone the conversation has its room; it
// glides back the same way.
func TestTheListGlides(t *testing.T) {
	p := newPaneRig(t, 1100)
	p.sh.Slides = true
	p.open("1@s.whatsapp.net")
	p.r.Play(widgettest.Settle())
	listKey, chatKey := p.sh.panes.PaneKey(paneList), p.sh.panes.PaneKey(paneChat)
	rectOf := func(k ui.Key) [4]float32 { return p.r.Context().RectOf(k) }
	at := rectOf(listKey)
	chatAt := rectOf(chatKey)
	if at[2] <= at[0] {
		t.Fatal("no list to hide")
	}
	p.s.Panes.ListHidden = true
	p.s.Touch()
	p.r.Frames(2)
	mid := rectOf(listKey)
	if mid[2] <= mid[0] || mid[0] != at[0] || mid[2] >= at[2] {
		t.Fatalf("a frame after hiding, the list is at %v (it was at %v): no glide", mid, at)
	}
	p.r.Play(widgettest.Settle())
	if r := rectOf(listKey); r[2] > r[0] && r[2] > at[0] {
		t.Errorf("the list is still drawn at %v once it has gone", r)
	}
	if c := rectOf(chatKey); c[0] >= chatAt[0] {
		t.Errorf("the conversation did not take the list's room: %v, was %v", c, chatAt)
	}
	p.s.Panes.ListHidden = false
	p.s.Touch()
	p.r.Play(widgettest.Settle())
	if r := rectOf(listKey); r != at {
		t.Errorf("the list came back to %v, not %v", r, at)
	}
}

// The old independent list and chat animations left a strip of the
// desktop visible. Check every displayed edge, including a mid-flight
// reversal, with both a single transcript and a split.
func TestSidebarGlideKeepsPanesTogether(t *testing.T) {
	for _, split := range []bool{false, true} {
		p := newPaneRig(t, 1440)
		p.open("1@s.whatsapp.net")
		if split && !p.a.OpenSplit(p.a.Model.Chats.Find([]byte("2@s.whatsapp.net"))) {
			t.Fatal("could not open a split")
		}
		p.sh.Slides = true
		p.r.Play(widgettest.Settle())
		p.r.Frames(2)
		c, layout := p.r.Context(), &p.sh.panes
		list, chat := layout.PaneKey(paneList), layout.PaneKey(paneChat)
		at := c.RectOf(chat)
		gap := at[0] - c.RectOf(list)[2]
		last := at
		for i := range 55 {
			switch i {
			case 0, 8, 19, 37:
				p.r.Key('B', ui.PrimaryMod())
			default:
				p.r.Frame()
			}
			r, l := c.RectOf(chat), c.RectOf(list)
			if l[2] > l[0] && abs32(r[0]-l[2]-gap) > 1 {
				t.Fatalf("split %t frame %d: list %v, chat %v, want gap %.1f", split, i, l, r, gap)
			}
			if split {
				right := c.RectOf(layout.PaneKey(splitID(1)))
				if abs32(right[0]-r[2]-gap) > 1 {
					t.Fatalf("frame %d: split detached %v %v", i, r, right)
				}
			}
			if abs32(r[1]-last[1]) > p.sh.toolbarH()/2 || abs32(r[0]-last[0]) > at[0]/4 {
				t.Fatalf("split %t frame %d: jumped from %v to %v", split, i, last, r)
			}
			last = r
		}
		if last != at || p.s.Panes.ListHidden {
			t.Fatalf("split %t: did not settle at %v, got %v", split, at, last)
		}
	}
}

func TestReversingSidebarKeepsConstrainedWidth(t *testing.T) {
	p := newPaneRig(t, 800)
	p.s.Settings.SidebarWidth = maxListPt
	p.open("1@s.whatsapp.net")
	p.s.Panes.SetInfo([]byte("1@s.whatsapp.net"))
	p.frames()
	p.sh.Slides = true
	p.r.Play(widgettest.Settle())
	key := p.sh.panes.PaneKey(paneChat)
	at := p.r.Context().RectOf(key)
	p.r.Key('B', ui.PrimaryMod())
	p.r.Frames(7)
	before := p.r.Context().RectOf(key)
	p.r.Key('B', ui.PrimaryMod())
	if after := p.r.Context().RectOf(key); abs32(before[0]-after[0]) > 1 {
		t.Fatalf("reversing the slide jumped from %v to %v", before, after)
	}
	p.r.Play(widgettest.Settle())
	if end := p.r.Context().RectOf(key); end != at || p.s.Settings.SidebarWidth != maxListPt {
		t.Fatalf("after reversal: %v (was %v), saved width %.1f", end, at, p.s.Settings.SidebarWidth)
	}
}
