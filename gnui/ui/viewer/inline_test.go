package viewer

import (
	"testing"

	"gonativeui/app"
	"gonativeui/ui"
	"gonativeui/widget/widgettest"

	"zapfast/core/fake"
	"zapfast/state"
	"zapfast/ui/screen"
)

// mainWindow stands for the main window with the viewer over it, as the
// shell builds it: something of its own, then the viewer's overlay.
type mainWindow struct{ v *Screen }

func (m *mainWindow) Init(e *screen.Env) error { return m.v.Init(e) }
func (m *mainWindow) Config(*state.State) app.WindowConfig {
	return app.WindowConfig{Title: "Zap", Width: winW, Height: winH}
}
func (m *mainWindow) Build(e *screen.Env) {
	c := e.C()
	w, h := c.Size()
	c.NextRole(ui.RoleButton)
	c.NextSemName("Under")
	c.NextSize(ui.Px(float32(w)), ui.Px(float32(h)))
	c.NextBG(0xFF0000FF) // red under it: none may show through
	c.Box(ui.Clickable|ui.DrawBackground, "under")
	m.v.Build(e)
}

// openInline is open with the viewer over the main window (NewInline),
// growing from rectangle from.
func openInline(t *testing.T, items album, id string, from [4]float32) (*rig, *mainWindow) {
	t.Helper()
	st, f, a, _, _, mr := setup(t, nil, func(*fake.Core) album { return items }, id)
	st.Win.ViewerFrom = from
	sc := NewInline()
	sc.Traffic = true
	m := &mainWindow{v: sc}
	b := pumped{screen.NewWindow(st, state.WinViewer, m, nil, nil), st, mr}
	r := &rig{Rig: widgettest.Open(t, m.Config(st), winW, winH, 1, b), t: t, st: st, f: f, a: a, sc: sc, mr: mr}
	r.Offscreen().UI.SetSystemAppearance(ui.Appearance{Known: true})
	r.Offscreen().UI.SetNativeMenus(true)
	r.Frames(4)
	return r, m
}

// Over the main window the viewer is a modal over all of it: the photo
// shows, the keys step through the album though it is a modal, and the
// toolbar moves it to a window of its own where a window would go full
// screen.
func TestTheViewerOverTheMainWindow(t *testing.T) {
	a, _ := threePhotos(t)
	r, _ := openInline(t, a, "m2", [4]float32{20, 400, 120, 480})
	// while it fades in, the window under it shows (the probe below sees red)
	if cr, _, cb, _ := r.Image().At(20, 300).RGBA(); cr>>8 <= cb>>8+40 {
		t.Errorf("no window under it while it fades in: %v", r.Image().At(20, 300))
	}
	r.photo()
	if !r.has(ui.RoleDialog, "Media viewer") {
		t.Fatal("no modal over the window")
	}
	if r.has(ui.RoleButton, "Enter Full Screen") || !r.has(ui.RoleButton, "Open in Separate Window") {
		t.Error("the toolbar's way out of the window")
	}
	r.Key(ui.KeyRight, 0)
	r.Frames(2)
	if r.shown() != "m3" {
		t.Errorf("→ under the modal: on %q", r.shown())
	}
	// faded in, nothing of the window under it shows through
	r.Frames(60)
	im := r.Image()
	for _, p := range [][2]int{{20, 300}, {winW / 2, 90}, {winW - 20, winH - 20}} {
		if cr, _, cb, _ := im.At(p[0], p[1]).RGBA(); cr>>8 > cb>>8+40 {
			t.Errorf("the window under shows through at %v: %v", p, im.At(p[0], p[1]))
		}
	}
	r.Click(ui.RoleButton, "Open in Separate Window")
	r.Frames(1)
	if !r.st.Win.ViewerApart {
		t.Error("Open in Separate Window did not ask for a window")
	}
}

// The first picture grows from where it was clicked; stepping does not fly.
func TestThePictureGrowsFromItsBubble(t *testing.T) {
	a, _ := threePhotos(t)
	from := [4]float32{20, 400, 120, 480}
	r, _ := openInline(t, a, "m2", from)
	first := r.photo()
	r.Frames(40)
	there := r.photo()
	if first.Bounds == there.Bounds || there.Bounds[0] == from[0] {
		t.Errorf("no flight: %v then %v", first.Bounds, there.Bounds)
	}
	if r.sc.from != ([4]float32{}) {
		t.Error("the flight did not end")
	}
	r.Key(ui.KeyRight, 0)
	r.Frames(2)
	if r.sc.from != ([4]float32{}) {
		t.Error("the next picture flies")
	}
}

// Escape fades the viewer out, then asks the shell to close it.
func TestEscapeFadesTheViewerOut(t *testing.T) {
	a, _ := threePhotos(t)
	r, _ := openInline(t, a, "m2", [4]float32{})
	r.photo()
	r.st.Win.Open[state.WinViewer] = true
	r.Key(ui.KeyEscape, 0)
	r.Frames(1)
	if r.sc.Closing() || !r.sc.out {
		t.Fatal("Escape closed at once, with no fade")
	}
	r.Frames(60)
	if !r.sc.Closing() || !r.st.Win.Shut[state.WinViewer] {
		t.Error("the faded viewer did not close")
	}
}
