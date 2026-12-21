package viewer

import (
	"strconv"
	"testing"
	"time"

	"gonativeui/ui"
	"gonativeui/widget/widgettest"

	"zapfast/abi"
	"zapfast/core/fake"
	"zapfast/state"
)

// dated is an album of photos sent at times ago, oldest first, ids m1…
func dated(t *testing.T, ago ...time.Duration) album {
	t.Helper()
	dir := t.TempDir()
	now := time.Now()
	var a album
	for i, d := range ago {
		id := "m" + strconv.Itoa(i+1)
		it := mediaItem(id, writePNG(t, dir, id+".png", 300, 200), false)
		it.Timestamp = now.Add(-d).Unix()
		a = append(a, it)
	}
	return a
}

func withGallery(st *state.State) { st.Settings.ViewerGallery = true }

// The gallery shows beside the picture in place of the strip, in groups by
// month, day or year as its segments choose; a tile shows its item, and
// the toolbar hides it for good.
func TestTheGalleryGroupsTheAlbum(t *testing.T) {
	now := time.Now()
	year := 365 * 24 * time.Hour
	a := dated(t, year+48*time.Hour, 40*24*time.Hour, 26*time.Hour, time.Minute)
	r := openPre(t, nil, withGallery, func(*fake.Core) album { return a }, "m4")
	r.photo()
	if !r.has(ui.RoleGroup, "Gallery") {
		t.Fatal("no gallery")
	}
	month := func(d time.Duration) string {
		x := now.Add(-d)
		return monthName(x) + " " + strconv.Itoa(x.Year())
	}
	for _, d := range []time.Duration{time.Minute, 40 * 24 * time.Hour, year + 48*time.Hour} {
		if !r.has(ui.RoleLabel, month(d)) {
			t.Errorf("no heading %q", month(d))
		}
	}
	r.Click(ui.RoleRadio, "Day")
	r.Frames(2)
	if r.st.Settings.ViewerGroup != state.GroupDay || !r.has(ui.RoleLabel, "Today") || !r.has(ui.RoleLabel, "Yesterday") {
		t.Errorf("by day: group %v", r.st.Settings.ViewerGroup)
	}
	r.Click(ui.RoleRadio, "Year")
	r.Frames(2)
	if !r.has(ui.RoleLabel, strconv.Itoa(now.Year())) || !r.has(ui.RoleLabel, strconv.Itoa(now.Add(-year-48*time.Hour).Year())) {
		t.Error("by year: no year headings")
	}
	r.Click(ui.RoleButton, "Photo 2")
	r.Frames(2)
	if r.shown() != "m2" {
		t.Errorf("a tile shows its item: on %q", r.shown())
	}
	r.Click(ui.RoleButton, "Hide Gallery")
	r.Frames(2)
	if r.st.Settings.ViewerGallery || r.has(ui.RoleGroup, "Gallery") {
		t.Error("Hide Gallery kept it")
	}
}

// Under the width both need, the strip shows and the toolbar has no gallery.
func TestTheGalleryNeedsAWideWindow(t *testing.T) {
	a := dated(t, 2*time.Hour, time.Hour)
	st, f, ac, sc, b, mr := setup(t, nil, func(*fake.Core) album { return a }, "m1")
	withGallery(st)
	r := &rig{Rig: widgettest.Open(t, sc.Config(st), 700, 600, 1, b), t: t, st: st, f: f, a: ac, sc: sc, mr: mr}
	r.Frames(4)
	r.photo()
	if r.has(ui.RoleGroup, "Gallery") || r.has(ui.RoleButton, "Hide Gallery") || !r.has(ui.RoleList, "Photos and videos") {
		t.Error("a narrow window shows the gallery")
	}
}

// Near an end the gallery asks for the page past it, once, and stops
// asking at an end that brings nothing more.
func TestTheGalleryPagesItsEnds(t *testing.T) {
	a := dated(t, 3*time.Hour, 2*time.Hour, time.Hour)
	r := openPre(t, nil, withGallery, func(*fake.Core) album { return a }, "m2")
	r.photo()
	r.Frames(6)
	var older bool
	for _, c := range r.sent(abi.CommandTagLoadChatMedia) {
		if string(c.LoadChatMedia.Around) == "m1" {
			older = true
		}
	}
	if !older {
		t.Fatal("no page asked before the first item")
	}
	if !r.sc.more.oldest || !r.sc.more.newest {
		t.Errorf("the ends with no more: %+v", r.sc.more)
	}
	n := len(r.sent(abi.CommandTagLoadChatMedia))
	r.Frames(10)
	if m := len(r.sent(abi.CommandTagLoadChatMedia)); m != n {
		t.Errorf("asked %d more pages at ends with no more", m-n)
	}
}

// A page merges into the album in the order the messages were sent, and the
// item on screen stays.
func TestAPageMergesInTheOrderSent(t *testing.T) {
	a := dated(t, 3*time.Hour, 2*time.Hour)
	r := openPre(t, nil, withGallery, func(*fake.Core) album { return a }, "m2")
	r.photo()
	older := dated(t, 9*time.Hour, 8*time.Hour, 3*time.Hour)
	older[0].ID, older[1].ID = []byte("o1"), []byte("o2")
	older[2] = a[0] // held already
	r.sc.more = paging{asked: -1}
	r.sc.onAlbum(r.a, &abi.EventChatMedia{Chat: []byte(chatJID), Batch: 99, Last: true, Items: older})
	var ids []string
	for _, it := range r.sc.album {
		ids = append(ids, string(it.id))
	}
	if want := "o1 o2 m1 m2"; joinIDs(ids) != want {
		t.Errorf("album %v, want %s", ids, want)
	}
	if r.sc.more.oldest || r.sc.more.asked != 0 {
		t.Errorf("paging after a page with older items: %+v", r.sc.more)
	}
	r.Frames(2)
	if r.shown() != "m2" {
		t.Errorf("the item on screen moved: %q", r.shown())
	}
}

func joinIDs(ids []string) string {
	s := ""
	for i, id := range ids {
		if i > 0 {
			s += " "
		}
		s += id
	}
	return s
}

func monthName(t time.Time) string { return t.Month().String() }

// A long album scrolls the gallery to the item on screen: the grid stays
// under the segments, which still take a click, and the wheel scrolls it.
func TestAScrolledGalleryKeepsItsSegments(t *testing.T) {
	var ago []time.Duration
	for i := 60; i > 0; i-- {
		ago = append(ago, time.Duration(i)*24*time.Hour)
	}
	a := dated(t, ago...)
	r := openPre(t, nil, withGallery, func(*fake.Core) album { return a }, "m58")
	r.photo()
	r.Frames(4)
	seg := r.Must(ui.RoleRadio, "Day")
	grid := r.Must(ui.RoleList, "Photos and videos")
	if seg.Bounds[3] > grid.Bounds[1]+0.5 {
		t.Fatalf("the segments %v and the grid %v overlap", seg.Bounds, grid.Bounds)
	}
	// beside the segments, the gallery's own ground (its right margin's
	// colour), not a tile scrolled up from the grid
	im := r.Image()
	y := int((seg.Bounds[1] + seg.Bounds[3]) / 2)
	ground := im.At(winW-3, y)
	if got := im.At(int(grid.Bounds[0])+galleryPadPt+8, y); got != ground {
		t.Errorf("beside the segments %v, not the ground %v: the grid shows over them", got, ground)
	}
	r.Click(ui.RoleRadio, "Day")
	r.Frames(2)
	if r.st.Settings.ViewerGroup != state.GroupDay {
		t.Errorf("Day did not take the click: group %v", r.st.Settings.ViewerGroup)
	}
}
