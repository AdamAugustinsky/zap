package shell

import (
	"testing"

	"zapfast/state"
	"zapfast/ui/screen"
)

// stubOverlay records the viewer over the main window's openings and
// closings.
type stubOverlay struct{ inits, closed int }

func (o *stubOverlay) Init(*screen.Env) error { o.inits++; return nil }
func (o *stubOverlay) Build(*screen.Env)      {}
func (o *stubOverlay) Closed(*screen.Env)     { o.closed++ }

// The media viewer opens over the main window, with no window of its own,
// and only with the main window there; asked apart it moves into a window
// of its own; closed, it is retired and its asks cleared.
func TestTheViewerOpensOverTheMainWindow(t *testing.T) {
	s := state.New()
	over := &stubOverlay{}
	sh := &Shell{S: s, Set: &screen.Set{Viewer: &stubWindow{"Viewer"}, ViewerInline: over}}
	f := &fakeOpener{}
	s.OpenViewerFrom(1, []byte("m1"), -1, [4]float32{1, 2, 3, 4}, false)

	sh.manage(f, true)
	if over.inits != 0 || !s.Win.Want[state.WinViewer] {
		t.Fatal("it opened with no main window")
	}
	sh.manage(f, false)
	if len(f.titles) != 0 || over.inits != 1 || !sh.viewerIn || !s.Win.Open[state.WinViewer] || s.Win.Want[state.WinViewer] {
		t.Fatalf("over the window: windows %v, inits %d, open %v", f.titles, over.inits, s.Win.Open[state.WinViewer])
	}
	// asked again (another picture): it stays, and the screen moves to it
	s.OpenViewer(1, []byte("m2"), -1)
	sh.manage(f, false)
	if over.inits != 1 || !sh.viewerIn || s.Win.Want[state.WinViewer] {
		t.Error("asked again, it opened again")
	}

	s.DetachViewer()
	sh.manage(f, false)
	if sh.viewerIn || over.closed != 1 || len(f.titles) != 1 || f.titles[0] != "Viewer" || !s.Win.Open[state.WinViewer] {
		t.Fatalf("apart: over %v, closed %d, windows %v", sh.viewerIn, over.closed, f.titles)
	}
	sh.closed(state.WinViewer) // its window closes
	if s.Win.ViewerApart || s.Win.ViewerFrom != ([4]float32{}) {
		t.Error("closing kept the viewer apart")
	}

	// over the window again, then closed from the screen
	s.OpenViewer(1, []byte("m1"), -1)
	sh.manage(f, false)
	s.CloseWindow(state.WinViewer)
	sh.manage(f, false)
	if sh.viewerIn || over.closed != 2 || s.Win.Open[state.WinViewer] || s.Win.Shut[state.WinViewer] || len(f.titles) != 1 {
		t.Errorf("closed: over %v, closed %d, open %v", sh.viewerIn, over.closed, s.Win.Open[state.WinViewer])
	}
}
