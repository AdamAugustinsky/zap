package shell

import (
	"sync/atomic"
	"time"

	"gonativeui/app"
	"gonativeui/platform"

	"zapfast/state"
)

// postCore wakes the app even when the main window cannot draw; postLate
// drains the cores for one that was asked for a frame and drew none.
const (
	postCore = 1
	postLate = 2
)

// lateAfter is how long the cores wait for the frame the main window was
// asked for before they are drained without one (App.late).
const lateAfter = time.Second

// startGrace is how long the cores wait for the main window's first frame
// (Shell.Build starts them after it). A window that opens hidden (the login
// item), covered or on a sleeping display never draws one.
const startGrace = 2 * time.Second

// App is the application (app.Handler for app.Main): it opens the main
// window at Start and again when the Dock icon or a menu asks with none
// open, and keeps the cores drained while no window is (resident mode).
type App struct {
	Shell *Shell
	S     *state.State
	// Terminate runs last as the app ends (app.EvWillTerminate), after the
	// screens' OnQuit hooks and the settings' last write: cmd/zapfast
	// closes the cores there. On macOS the process exits when that event
	// returns, so main's deferred calls never run.
	Terminate func()

	a           *app.App
	main        atomic.Pointer[app.Win]
	drainPosted atomic.Bool
	inactive    bool // the app lost focus, even if no window drew the change
	graceTimer  *time.Timer
	graceOver   atomic.Bool // startGrace passed: the next drain starts the cores
	// late posts postLate when no frame of the main window answered the one
	// drainCores asked it for (Shell.unanswered) in lateAfter: a window can
	// read as in sight and still draw nothing (the screen locked, the window
	// covered and not reported hidden).
	late *time.Timer
}

var _ app.Handler = (*App)(nil)

// NewApp is the application over the shell.
func NewApp(sh *Shell) *App {
	h := &App{Shell: sh, S: sh.S}
	sh.raise = h.raiseMain
	h.late = time.AfterFunc(time.Hour, h.lateFired)
	h.late.Stop()
	return h
}

// answerLate has the cores drained in lateAfter unless a frame of the main
// window does it first. Only the first wake since the last frame sets the
// timer: a steady run of wakes must not put it off.
func (h *App) answerLate() {
	if h.Shell.unanswered.CompareAndSwap(false, true) {
		h.late.Reset(lateAfter)
	}
}

func (h *App) lateFired() {
	if h.Shell.unanswered.Load() && !app.Post(app.Event{ID: postLate}, nil) {
		h.late.Reset(lateAfter) // the post queue is full: again
	}
}

// terminate ends the app's state: the screens' quit hooks (the open
// draft), the settings written at once, then Terminate (the cores).
func (h *App) terminate() {
	if h.graceTimer != nil {
		h.graceTimer.Stop()
	}
	h.late.Stop()
	if w := h.main.Load(); w != nil && w.Open() {
		h.Shell.noteFrame()
	}
	h.S.Quit()
	if h.Terminate != nil {
		h.Terminate()
	}
}

// raiseMain brings the main window forward, or opens it again when it
// closed (State.RaiseMain).
func (h *App) raiseMain() {
	if w := h.main.Load(); w != nil && w.Open() {
		w.Show()
		w.Focus()
		return
	}
	if h.a != nil {
		if err := h.openMain(h.a); err != nil {
			h.S.Toast([]byte(err.Error()), true)
		}
	}
}

// Wake is the cores' Config.Wake, from any goroutine. A covered window
// may get no Metal frames until it comes to the front. Use the app queue
// so messages can notify before the window is visible again.
func (h *App) Wake() {
	if h.drainPosted.Swap(true) {
		return
	}
	if !app.Post(app.Event{ID: postCore}, nil) {
		// A full queue already owes us another app event. Let it drain
		// the cores instead, since they signal only once until drained.
		h.Shell.drainOwed.Store(true)
		h.drainPosted.Store(false)
		platform.Wake()
	}
}

// drawing reports whether win is in use on a screen someone can see, so a
// frame it is asked for comes. The key window of the app in front may still
// be out of sight (a sleeping display, another Space): it draws nothing.
func drawing(win *platform.Window) bool {
	if !win.Visible() || win.Miniaturized() || !win.Focused() {
		return false
	}
	st := win.DebugState()
	return !st.Valid || st.Visible
}

// A focused window pumps with its usual frame budget and current input.
// Elsewhere, run the same services as when the window is closed. Read
// native window state only here on the main thread, never in Wake.
func (h *App) drainCores(a *app.App) {
	if w := h.main.Load(); w != nil && w.Open() && !h.inactive {
		if drawing(w.App().Win) {
			h.answerLate()
			w.Wake()
			return
		}
	}
	h.drain(a)
}

// drain pumps the cores with no frame of the main window, as unread.
func (h *App) drain(a *app.App) {
	s := h.S
	s.Focused = false
	h.Shell.drainOwed.Store(false) // this pump is the one owed
	if h.graceOver.Swap(false) {
		s.StartCores()
	}
	if s.Pump(0) {
		h.Shell.WakeWindows() // a call window open alone shows the news
	}
	if sys := h.Shell.Set.System; sys != nil {
		sys.Frame(s)
	}
	if l := h.Shell.Set.Logic; l != nil {
		l.Frame(s)
	}
	s.Pumped()
	// The lock keeps counting with no window: hidden in the tray counts as
	// unused.
	if g := h.Shell.guard; g != nil {
		g.Tick(s, nil)
	}
	if u := h.Shell.Set.Updates; u != nil {
		u.CheckIfDue(&s.Settings)
	}
	if s.Req.RaiseMain {
		s.Req.RaiseMain = false
		h.raiseMain()
	} else if h.Shell.WindowsAlone(a) {
		// A window opened alone comes forward once it is open.
		h.Wake()
	}
}

// Start starts the services and opens the main window (hidden when the app
// starts hidden: a login item).
func (h *App) Start(a *app.App) error {
	h.a = a
	if sys := h.Shell.Set.System; sys != nil {
		if err := sys.Start(a, h.S); err != nil {
			return err
		}
	}
	h.graceTimer = time.AfterFunc(startGrace, func() {
		h.graceOver.Store(true)
		h.Wake()
	})
	return h.openMain(a)
}

func (h *App) openMain(a *app.App) error {
	// A main window asked for during a frame opens at the next safe point
	// (no id yet): asking again would open two.
	if w := h.main.Load(); w != nil && !w.Open() && w.ID() == 0 && w.Err() == nil {
		return nil
	}
	w, err := a.OpenWindow(Config(h.S), h.Shell)
	if err != nil {
		return err
	}
	h.main.Store(w)
	return nil
}

// Event handles the app events: the services see each first.
func (h *App) Event(a *app.App, e *app.Event) {
	s := h.S
	if e.Kind == app.EvWillTerminate {
		// After the services have seen it, whatever they answer.
		defer h.terminate()
	} else if h.Shell.drainOwed.Load() && (e.Kind != app.EvPost || e.ID != postCore) {
		h.drainCores(a)
	}
	if sys := h.Shell.Set.System; sys != nil && sys.AppEvent(a, s, e) {
		return
	}
	mainOpen := false
	if w := h.main.Load(); w != nil && w.Open() {
		mainOpen = true
	}
	// The screens' own (a permission's answer, a player's end); the
	// shell's below still see the app's.
	if e.Kind == app.EvService && s.AppEvent(e) {
		return
	}
	if g := h.Shell.guard; g != nil && g.Event(s, e) {
		return
	}
	switch e.Kind {
	case app.EvWindowClosed:
		if w := h.main.Load(); w != nil && w.ID() == e.Window {
			h.Shell.mainClosed()
			// A wake it took for the cores and never drew a frame for would
			// be lost (a core wakes once until it is drained): the resident
			// path drains what it left.
			h.Wake()
		} else {
			h.Shell.WindowClosed(e.Window)
		}
	case app.EvActivated:
		h.inactive = false
	case app.EvDeactivated:
		h.inactive = true
		s.Focused = false // the window's next frame says again
		s.Pip.Focused = false
		if mainOpen {
			h.Shell.noteFrame() // it may have moved while the app was in front
			h.Wake()            // finish any drain deferred to a frame that may never run
		}
	case app.EvPost:
		switch {
		case e.ID == postCore:
			h.drainPosted.Store(false)
			h.drainCores(a)
		case e.ID == postLate && h.Shell.unanswered.Swap(false):
			// No frame came: nobody sees the window, so nothing that arrives
			// is read. Its next frame says otherwise.
			if h.Shell.builds < 3 {
				s.StartCores() // Build does at its third
			}
			h.drain(a)
		}
		return
	case app.EvReopen:
		if !mainOpen {
			h.openMain(a)
			return
		}
	case app.EvCommand:
		// A menu item with no window open (the app's bar).
		switch e.ID {
		case uint64(CmdFind):
			s.Req.FocusSearch = true
			if !mainOpen {
				h.openMain(a)
			}
		case uint64(CmdShowWindow), uint64(CmdNewChat), uint64(CmdAbout), uint64(CmdShortcuts):
			if !mainOpen {
				h.openMain(a)
			}
		case uint64(CmdSettings):
			s.OpenWindow(state.WinSettings)
			if !mainOpen {
				h.openMain(a) // the shell opens windows from the main window's frame
			}
		case uint64(CmdQuit):
			a.RequestQuit()
		}
		return
	}
	a.DefaultEvent(e)
}
