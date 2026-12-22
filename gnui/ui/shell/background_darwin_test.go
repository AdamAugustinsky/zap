//go:build darwin

package shell

import (
	"os"
	"sync/atomic"
	"testing"
	"time"

	"gonativeui/app"
	"gonativeui/platform"
	"gonativeui/widget/widgettest"

	"zapfast/core/fake"
	"zapfast/state"
	"zapfast/ui/screen"
)

// The login item starts Zap with its window hidden, which never draws the
// frame the cores wait for: they start all the same, and the hooks for work
// that needs no frame run. It opens a window (hidden), so it runs only with
// ZAPFAST_LIVE=1.
func TestLiveAHiddenStartConnects(t *testing.T) {
	if os.Getenv("ZAPFAST_LIVE") == "" {
		t.Skip("opens a window: set ZAPFAST_LIVE=1")
	}
	var h atomic.Pointer[App]
	f := fake.New(func() {
		if h := h.Load(); h != nil {
			h.Wake()
		}
	})
	s := state.New()
	sh, err := New(s, &screen.Set{})
	if err != nil {
		t.Fatal(err)
	}
	a := s.AddAccount("1", nil, f)
	ap := NewApp(sh)
	s.Wake = ap.Wake
	h.Store(ap)
	var started, pumped atomic.Bool
	s.OnPumped(t, func(*state.State) {
		pumped.Store(true)
		started.Store(a.Started)
	})
	end := make(chan struct{})
	go func() {
		defer close(end)
		for deadline := time.Now().Add(startGrace + 3*time.Second); time.Now().Before(deadline) && !started.Load(); {
			time.Sleep(20 * time.Millisecond)
		}
		for !app.Post(app.Event{ID: postEndTest}, nil) {
			time.Sleep(20 * time.Millisecond)
		}
	}()
	var runErr error
	widgettest.OnMain(func() {
		runErr = app.Main(app.AppConfig{ID: "ai.a3lab.zap.shell-live", KeepRunning: true, StartHidden: true}, quitter{ap})
	})
	<-end
	if runErr != nil {
		t.Skip("no window to open:", runErr)
	}
	if !started.Load() {
		t.Fatalf("the core never started (%d frames, drained: %v)", sh.builds, pumped.Load())
	}
}

// The window in use may be out of sight: the display sleeps, or shows another
// Space. It keeps the keyboard focus and draws nothing, so a message is
// handled without it, and as unread by anyone. It opens two windows, so it
// runs only with ZAPFAST_LIVE=1.
func TestLiveAMessageWhileTheFocusedWindowIsOutOfSight(t *testing.T) {
	if os.Getenv("ZAPFAST_LIVE") == "" {
		t.Skip("opens two windows: set ZAPFAST_LIVE=1")
	}
	core := emitLater(message("out of sight"))
	var restore func()
	defer func() {
		if restore != nil {
			widgettest.OnMain(restore)
		}
	}()
	l, f, ok := residentRun(t, (*App).Wake, func(e *screen.Env, f *fake.Core) {
		restore = platform.DebugAssumeKey(e.A.Win)
		if !e.A.Win.DebugState().Visible { // a locked screen, or one that sleeps
			core.Store(f)
			return
		}
		x, y, _, _ := e.A.Window().Frame()
		e.A.Window().SetFrame(x+32, y+32, 620, 420)
		_, err := e.A.OpenWindow(app.WindowConfig{
			Title: "Out of sight test", Width: 684, Height: 484,
			Clear: [4]float32{0.12, 0.15, 0.16, 1},
			Place: func(w *platform.Window) { w.SetFrameRect(x, y, 684, 484) },
		}, coverWindow{e.A.Win, core, f})
		if err != nil {
			t.Error(err)
		}
	})
	if core.Load() == nil {
		t.Fatal("the test never stopped the main window's display link")
	}
	if !ok || l.n.Load() == 0 {
		t.Fatalf("message stalled behind the focused window (%d events waiting)", f.Pending())
	}
	if !l.covered.Load() {
		t.Fatal("the message was handled as if someone looked at the window")
	}
}
