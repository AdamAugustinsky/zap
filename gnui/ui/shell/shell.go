// Package shell is ZapFast's main window and the app around it: the Rex
// chrome (the rail with the traffic lights overhanging it, the chat list
// pane, the conversation pane, the toolbar over them), routing between
// login, lock and the chats (zf:src/ui/mod.rs:35), the native menu bar
// (zf:src/macos.rs:47-110) and the shortcuts (zf:src/ui/keys.rs), and the
// Settings, media viewer and call windows. It calls every screen through a
// slot of screen.Set and imports none of them.
package shell

import (
	"bytes"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"gonativeui/app"
	"gonativeui/app/winstate"
	"gonativeui/icon"
	"gonativeui/img"
	"gonativeui/menu"
	"gonativeui/platform"
	"gonativeui/rexui"
	"gonativeui/text"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"
	"gonativeui/widget/workspace"

	"zapfast/abi"
	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	ztheme "zapfast/theme"
	"zapfast/ui/accounts/acct"
	"zapfast/ui/screen"
)

// Layout, in points (zf:src/ui/rail.rs, zf:src/settings.rs defaults).
const (
	railPt      = 52 // the rail's width
	cellPt      = 48 // a destination's cell
	platePt     = 36 // the lit plate behind a destination's icon
	compactMePt = 28 // our picture on the compact rail's account plate
	dividerPt   = 24 // the compact rail's hairline over the chats' pictures
	// cornerAvatarPt is the switcher's button on the linking screen.
	cornerAvatarPt = 30
	minListPt      = 260 // the narrowest list, and the widest (zf:src/ui/chats.rs:21)
	maxListPt      = 520
	narrowPt       = 720 // a window narrower than this hides the rail and the list beside an open chat
	sideMinPt      = 240 // the narrowest side pane: without room for it beside the chat it does not show
	sideMaxPt      = 640 // the widest (ui/info's drag)
	searchMinPt    = 300 // the in-chat search's narrowest and widest (zf:src/ui/pane.rs:22-23)
	searchMaxPt    = 520
)

// ToolbarStyle is the unified macOS window toolbar, including its traffic lights.
const ToolbarStyle = theme.ToolbarUnified

// Shell is the main window's builder (app.Builder, app.Initer) and the
// windows' shared chrome (screen.Chrome).
type Shell struct {
	S   *state.State
	Set *screen.Set

	// Traffic draws the traffic lights (offscreen renders; in a window the
	// system draws them).
	Traffic bool
	// Slides: the shell's panes move rather than jump: a narrow window
	// slides between the list and what it opens (SH-007), the list slides
	// away and back (⌘B), the side pane slides in and folds away. The app
	// sets it; a screen's test rig leaves it off, so that its steps meet
	// each view in its place at once.
	Slides bool

	a     *app.App
	env   screen.Env
	model *menu.Model
	ic    struct {
		chats, calls, starred, archived, locked, settings, logo, copy, sidebar icon.ID
		split, unsplit, addPane, ai, search, float, shortcuts                  icon.ID
	}
	hint struct { // the empty pane's shortcut hint
		text string
		loc  i18n.Locale
	}
	wins [state.NumWindows]*app.Win
	wbs  [state.NumWindows]*screen.Window
	// viewerIn: the media viewer shows over the main window (Set.ViewerInline)
	// and holds Win.Open[WinViewer] with no window of its own.
	viewerIn bool
	imgs     *img.Cache // the main window's (screen.NewImages)
	me       myAvatar   // our picture on the account button

	builds    int
	composerH float32
	archived  int
	locked    int
	// archivedUnread is how many archived chats are unread (the badge).
	archivedUnread int
	inits          bool
	// toastBuf is this frame's copy of the toasts.
	toastBuf       []state.Toast
	tb             rexui.Toolbar   // the titlebar band
	listTB         rexui.Toolbar   // the panes' title rows
	chatTB         []rexui.Toolbar // each chat pane slot's title row (the split view's others)
	chatLabel      []string        // and its name
	lifted         bool            // the chat's title row shares the titlebar band, after the list's toggle
	chatCorner     float32         // the conversation's top-left radius this frame, pixels
	chatTop        float32         // the top of the conversation's surface this frame, pixels
	sideTB         rexui.Toolbar
	panes          workspace.Layout // where the panes lie and the one in use (panes.go)
	listDiv        uint32           // the list's divider in panes
	focusChat      model.ChatRef    // the open chat syncPanes last saw
	phone          []byte           // our number, formatted for the account block
	tabs           chatTabs         // the titlebar's tabs of open chats
	railScroll     base.ScrollState
	railAccountKey ui.Key
	railMore       icon.ID
	railUnread     int
	slide          narrowSlide
	split          splitUI       // the split view's (split.go)
	chatPane       [4]float32    // the conversation's pane this frame, for a tab dropped on it
	kb             keyboard      // the single keys' layer (keyboard.go)
	spaces         []state.Space // the spaces, as last listed (spaces.go)
	sp             spaceUI
	tint           tintUI                 // the space colour on screen (spaceTint)
	glide          paneGlide              // where the panes are drawn (glide.go)
	bannerH        float32                // the open chat's banner, last frame, which the transcript runs under
	front          [state.NumWindows]bool // opened alone: to bring forward once open
	placed         bool                   // the main window was put back where it was
	seenW          float32                // the window's size last frame (points)
	seenH          float32
	sizedAt        int64  // when the size last changed (Input.Time), 0 once noted
	said           []byte // the frame's announcement (reused)
	bannerKey      ui.Key // the banner's box, to read its height
	// When the banner's passing states (connecting, loading the history)
	// began, for which account: they show only once they last (bannerGrace).
	bannerFrom int64
	bannerAcct uint64
	bannerOn   bool // the banner showed last frame

	guard   screen.Guard          // the Lock slot's timer, when it has one
	selBar  screen.SelectionBar   // the Conversation slot's selection bar
	selBars []screen.SelectionBar // and the split view's other panes' (MorePanes)
	callsTB screen.ToolbarPart    // the CallsPage slot's toolbar items
	compact compactList           // the ChatList slot's avatars in the rail
	pill    screen.UpdatePill     // the titlebar's update control this frame
	viewerM *menu.Model           // the viewer window's menu model
	menuLoc i18n.Locale           // the language the models are in
	menuRev int                   // moves with every rebuild (RefreshMenus)
	menus   int                   // the revision the main window has
	// The side pane last built, and the chat and account it was for: when
	// they change, the pane's PaneCloser runs.
	lastPane state.Pane
	lastChat model.ChatRef
	lastAcct int
	aiAcct   uint64 // account serial of the AI page on screen, 0 while hidden
	// raise brings the main window forward, opening it again if it closed
	// (App sets it; else the main window's own handle).
	raise func()
	// mainHandle is the main window's handle while it is open, for App.Wake
	// on the cores' goroutines (app.Win.Open is the main thread's): its
	// frames set it, mainClosed clears it.
	mainHandle atomic.Pointer[app.Win]
	// drainOwed is a drain of the cores whose post the app's full queue
	// refused (App.postDrain): the main window's next frame, or else the
	// next app event, pumps.
	drainOwed atomic.Bool
}

type compactList interface {
	Compact(e *screen.Env, r screen.Rect)
}

var (
	_ app.Builder        = (*Shell)(nil)
	_ app.Initer         = (*Shell)(nil)
	_ app.CloseRequester = (*Shell)(nil)
	_ screen.Chrome      = (*Shell)(nil)
)

// New returns the shell over s with the screens of set.
func New(s *state.State, set *screen.Set) (*Shell, error) {
	m, err := newModel()
	if err != nil {
		return nil, err
	}
	if set == nil {
		set = &screen.Set{}
	}
	vm, err := newViewerModel()
	if err != nil {
		return nil, err
	}
	sh := &Shell{S: s, Set: set, model: m, viewerM: vm, menuLoc: i18n.Current()}
	sh.guard, _ = set.Lock.(screen.Guard)
	sh.selBar, _ = set.Conversation.(screen.SelectionBar)
	sh.chatTB = make([]rexui.Toolbar, 1+len(set.MorePanes))
	sh.chatLabel = make([]string, 1+len(set.MorePanes))
	sh.chatLabel[0] = "Chat header"
	for i, p := range set.MorePanes {
		bar, _ := p.Conversation.(screen.SelectionBar)
		sh.selBars = append(sh.selBars, bar)
		sh.chatLabel[i+1] = "Chat header " + strconv.Itoa(i+2)
	}
	sh.callsTB, _ = set.CallsPage.(screen.ToolbarPart)
	sh.compact, _ = set.ChatList.(compactList)
	if set.Updates != nil {
		set.Updates.Attach(s)
	}
	return sh, nil
}

// Config is the main window: Rex's chrome over the system's materials.
func Config(s *state.State) app.Config {
	cfg := app.Config{Title: "Zap", Width: 1240, Height: 780, MinWidth: 600, MinHeight: 400, Clear: [4]float32{1, 1, 1, 1}}
	if s != nil && s.Settings.WindowW > 0 && s.Settings.WindowH > 0 {
		cfg.Width, cfg.Height = s.Settings.WindowW, s.Settings.WindowH
	}
	cfg.Titlebar, cfg.TrafficLights = rexui.TitlebarFor(ToolbarStyle)
	// Rex's glass behind the window, when Settings.Transparency is on as the
	// window opens. The system blurs it again whenever anything behind the
	// window moves, about a sixth of the GPU on an M1 (zap-notes speed
	// audit), so with it off the window has none. Turned off while open, the
	// field covers it at once (Build) and it goes with the next launch;
	// turned on, it comes with the next launch.
	cfg.Backdrop = platform.BackdropGlass
	if s != nil && !s.Settings.Transparency {
		cfg.Backdrop = platform.BackdropNone
	}
	if s != nil {
		cfg.Place = func(w *platform.Window) { restoreFrame(&s.Settings, w) }
	}
	return cfg
}

// restoreFrame puts the main window back where it was, kept on a screen, and
// zooms it if it was zoomed, while it is still hidden (app.Config.Place): it
// shows with its first frame in its place and at its size, rather than
// centred and then moving and growing. Settings.WindowX and WindowY are the
// frame's top left in points from the primary display's, y down (upstream's
// window_x and window_y). A window that was zoomed when it closed zooms
// from its user frame, which unzooming returns it to (SH-014).
func restoreFrame(st *state.Settings, w *platform.Window) {
	x, y, fw, fh := w.FrameRect()
	if fw <= 0 || fh <= 0 {
		return
	}
	if st.HasWindowPos {
		saved := winstate.State{Frame: winstate.Rect{X: float64(st.WindowX), Y: float64(st.WindowY), W: fw, H: fh}}
		pl := winstate.Apply(winstate.Config{Width: fw, Height: fh}, saved, winstate.ScreensFromPlatform(platform.Screens()))
		if pl.Restored && pl.HasPosition && (pl.Frame.X != x || pl.Frame.Y != y) {
			w.SetFrameRect(pl.Frame.X, pl.Frame.Y, pl.Frame.W, pl.Frame.H)
		}
	}
	if st.WindowMaximized && !w.Zoomed() {
		w.Zoom()
	}
}

// Context is the main window's ui context (nil before Init): the tests read
// its semantic tree.
func (sh *Shell) Context() *ui.Context {
	if sh.env.K == nil {
		return nil
	}
	return sh.env.K.Context()
}

// Accent is the main window's accent as it shows (0 before Init): a space's
// colour changes it (spaceTint); the tests read it.
func (sh *Shell) Accent() uint32 {
	if sh.env.K == nil {
		return 0
	}
	return sh.env.K.Theme().Colors[theme.Accent]
}

// Init makes the main window's kit and initialises every slot.
func (sh *Shell) Init(a *app.App) error {
	sh.a = a
	sh.env = screen.Env{K: screen.NewKit(a, sh), A: a, S: sh.S}
	if sh.imgs != nil { // the main window opened again: the last one's is done
		sh.imgs.Close(0)
	}
	sh.imgs = screen.NewImages(a, sh.env.K, nil)
	a.UI.Reserve(4096)
	a.Text.ReserveRuns(text.WorkingSetRuns, text.WorkingSetGlyphs, text.WorkingSetTextBytes)
	k := sh.env.K
	add := func(name string) icon.ID { return k.AddIcon(ztheme.SidebarIcon(name)) }
	sh.ic.chats = add("message-circle")
	sh.railMore = add("ellipsis")
	sh.ic.calls = add("phone")
	sh.ic.starred = add("star")
	sh.ic.archived = add("archive")
	sh.ic.locked = add("lock")
	sh.ic.settings = add("settings")
	sh.ic.sidebar = k.AddIcon(ztheme.ToolIcon("panel-left"))
	sh.ic.split = add("columns-2")
	sh.ic.unsplit = add("minimize-2")
	sh.ic.addPane = k.AddIcon(ztheme.ToolIcon("plus"))
	sh.ic.ai = add("sparkles")
	sh.ic.search = add("search")
	sh.ic.float = add("picture-in-picture-2")
	sh.ic.shortcuts = add("keyboard")
	sh.ic.copy = k.AddIcon(ztheme.ToolIcon("copy"))
	sh.ic.logo = k.AddIcon(ztheme.ToolIcon("message-circle").In(icon.StyleLargeTitle, icon.ScaleLarge))
	if !sh.inits {
		sh.inits = true
		if sh.Set.Logic != nil {
			sh.Set.Logic.Init(sh.S)
		}
	}
	e := &sh.env
	sh.split.init(e)
	for _, p := range [...]screen.Initer{sh.Set.Login, sh.Set.Lock, sh.Set.Accounts, sh.Set.ChatList, sh.Set.Conversation,
		sh.Set.Search, sh.Set.Composer, sh.Set.Info, sh.Set.MessageInfo, sh.Set.AIPage, sh.Set.CallsPage,
		sh.Set.Picker, sh.Set.Dialogs, sh.Set.Cropper, sh.Set.StickerMaker, sh.Set.CallsContent, sh.Set.CallBar, sh.Set.Spotlight, sh.Set.Peek, sh.Set.MapView} {
		if !nilSlot(p) {
			if err := p.Init(e); err != nil {
				return err
			}
		}
	}
	for _, p := range sh.Set.MorePanes {
		for _, x := range [...]screen.Initer{p.Conversation, p.Composer} {
			if !nilSlot(x) {
				if err := x.Init(e); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// nilSlot reports whether a slot is empty (a nil interface or a typed nil).
func nilSlot(p screen.Initer) bool { return p == nil }

// CloseRequested lets the main window close: the app keeps running (the
// status item), as upstream's Close Window does.
func (sh *Shell) CloseRequested(*app.App) bool {
	sh.noteFrame()
	return true
}

// Build builds the main window's frame.
func (sh *Shell) Build(c *ui.Context) {
	if sh.mainHandle.Load() == nil {
		sh.mainHandle.Store(sh.a.Window())
	}
	w, h := c.Size()
	if w <= 0 || h <= 0 || c.Scale() <= 0 {
		return
	}
	s, e, k := sh.S, &sh.env, sh.env.K
	screen.ApplyZoom(sh.a, s)
	screen.SyncMenu(k, sh.a, sh, state.NumWindows, &sh.menus)
	if sh.Set.Theme != nil {
		sh.Set.Theme.Apply(k, s)
	}
	k.Begin(c)
	// The system hosts the stock sidebar and inspector. A custom palette
	// supplies its own window and pane colours.
	th := k.Theme()
	th.SetBackdrop(s.Settings.Transparency && len(s.Settings.CustomTheme) == 0 && sh.a.Win != nil && sh.a.Win.Backdrop() != platform.BackdropNone)
	screen.PollImages(k, c)
	// Nothing is read while the lock hides the chats, nor while the
	// window is hidden or in the Dock.
	s.Focused = !k.Inactive() && !s.Lock.Locked && !c.Input().Hidden
	sh.drainOwed.Store(false) // this pump is the drain a full queue refused
	if s.Pump(2 * time.Millisecond) {
		sh.WakeWindows()
	}
	sh.builds++
	if sh.builds == 3 { // after the first frame (two builds) is on glass
		s.StartCores()
	}
	sh.Commands(e)
	if sh.Set.System != nil {
		sh.Set.System.Frame(s)
	}
	if sh.Set.Logic != nil {
		sh.Set.Logic.Frame(s)
	}
	// The app lock: a finished password check, the idle time, a lock asked
	// for (⌘⇧L) or at launch; before routing, so a lock shows at once.
	if sh.guard != nil {
		sh.guard.Tick(s, c)
		if s.Lock.Locked {
			s.Focused = false
		}
	}
	if sh.Set.Updates != nil {
		sh.Set.Updates.CheckIfDue(&s.Settings)
	}
	for _, t := range sh.Set.Tickers {
		t.Frame(e)
	}
	W, H := float32(w), float32(h)
	// The window's size is remembered for the next start (points).
	// The window's size is in screen points: the zoom scales the content,
	// not the window.
	// It is noted once it has held for a moment: a zoom animates through
	// sizes that are neither the user's nor the zoomed one.
	now := c.Input().Time
	if pw, ph := sh.a.Unzoomed(W/c.Scale()), sh.a.Unzoomed(H/c.Scale()); pw != sh.seenW || ph != sh.seenH {
		sh.seenW, sh.seenH, sh.sizedAt = pw, ph, max(now, 1)
	}
	if sh.sizedAt != 0 {
		if now-sh.sizedAt >= sizeSettleNs || !sh.placed {
			sh.sizedAt = 0
			sh.noteSize(sh.seenW, sh.seenH)
		} else {
			c.WakeIn(sizeSettleNs - (now - sh.sizedAt))
		}
	}
	sh.place()
	r := k.Theme()
	a := s.Acct()
	// Native materials sit beneath the content layer. Keep the field clear
	// behind them, with space colours and grain still composited on top.
	theme.At(c, 0, 0, W, H)
	flags := base.Floating
	full := s.Lock.Locked || a == nil || !a.Model.Linked() || s.AddingAccount
	custom := len(s.Settings.CustomTheme) != 0
	if custom {
		c.NextBG(r.Colors[theme.Field])
		flags |= ui.DrawBackground
	} else if !full && (!r.Backdrop || !rexui.GlassNative(k.Kit, rexui.GlassSidebar)) {
		c.NextBG(r.Surface(theme.SurfaceSidebar, k.Inactive()).Color)
		flags |= ui.DrawBackground
	}
	c.Push(c.Box(flags, "window"))
	if full && !custom {
		r.Chrome.Background(c, r)
	}
	sh.spaceTint(W, H)
	sh.spaceGrain(W, H)
	sh.composerH = 0
	switch {
	case s.Lock.Locked:
		if s.SplitPicker {
			s.SplitPicker, s.Spotlight = false, false
		}
		sh.full(sh.Set.Lock, "Lock", W, H)
	case a == nil || !a.Model.Linked() || s.AddingAccount:
		sh.full(sh.Set.Login, "Login", W, H)
	default:
		sh.sideButtons(c)
		sh.main(a, W, H)
		s.RecordPlace()
	}
	if s.Lock.Locked {
		// The lock screen shows no toasts: one can name a contact or a file
		// (zf:src/ui/mod.rs:40-48).
		sh.ageToasts()
	} else {
		sh.toasts(W, H)
	}
	sh.announce(c)
	c.Pop()
	sh.windows()
	sh.escape(a)
	if a := s.Acct(); s.Page != state.PageAI || s.Lock.Locked || s.AddingAccount || a == nil || !a.Model.Linked() || sh.aiAcct != a.Serial {
		sh.closeAI()
	}
	// Tab follows the deliberate order once the screens give their stops
	// (screen.TabStop, SH-016).
	e.TabOrder()
	k.End()
}

// full builds a full-window screen under the toolbar band (the traffic
// lights and the window's drag area).
func (sh *Shell) full(p screen.Pane, name string, W, H float32) {
	e := &sh.env
	tbH := sh.toolbarH()
	r := screen.Rect{X: 0, Y: tbH, W: W, H: H - tbH}
	if p == nil {
		e.Placeholder(r, name)
	} else {
		p.Build(e, r)
	}
	tb := rexui.BeginToolbar(e.K.Kit, "Toolbar", rexui.ToolbarOpts{Style: ToolbarStyle, Title: "Zap", ContentEdge: true, Traffic: sh.Traffic})
	// With several accounts the linking screen has the switcher in its
	// top-left corner, after the window's buttons (zf:src/ui/accounts.rs:
	// 303-316, AC-006).
	var key ui.Key
	a := sh.S.Acct()
	corner := p == sh.Set.Login && a != nil && len(sh.S.Accounts) > 1
	if corner {
		c := e.C()
		tb.BeginCustom(i18n.T("Accounts")+"###corner", ui.Px(e.Pt(cornerAvatarPt)))
		c.NextSize(ui.Pct(1), ui.Pct(1))
		c.NextAxis(ui.AxisY)
		c.NextJustify(ui.JustifyCenter)
		c.Push(c.Box(0, "center"))
		key = sh.accountButton(a, cornerAvatarPt, theme.Window)
		c.Pop()
		tb.EndCustom()
	}
	tb.Title()
	tb.End()
	if corner && sh.S.AccountMenu {
		sh.accounts(sh.anchorOf(key, screen.Rect{X: e.Pt(80), Y: e.Pt(10), W: e.Pt(cornerAvatarPt), H: e.Pt(cornerAvatarPt)}))
	}
}

func (sh *Shell) toolbarH() float32 {
	return theme.Snap(sh.env.K.Theme().Window.Toolbars[ToolbarStyle].Height)
}

// main is the linked window: the rail, the list, the conversation and the
// pane beside it, the toolbar over them, then the overlays.
func (sh *Shell) main(a *state.Account, W, H float32) {
	s, e, k := sh.S, &sh.env, sh.env.K
	if u := sh.Set.Updates; u != nil {
		sh.pill = u.Pill()
	}
	c, r := k.Context(), k.Theme()
	tbH := sh.toolbarH()
	narrow := W < e.Pt(narrowPt)
	e.SetNarrow(narrow)
	sh.paneChanged(a)
	// The call put aside runs along the foot of every page.
	if b := sh.Set.CallBar; b != nil {
		if bh := b.BandHeight(e, W); bh > 0 {
			H -= bh
			b.BuildBand(e, screen.Rect{X: 0, Y: H, W: W, H: bh})
		}
	}
	if s.Page == state.PageAI {
		sh.aiPage(a, W, H, tbH)
		sh.overlays()
		return
	}
	// A locked chat outside the open locked folder is not shown, whatever
	// left it open: no header, transcript, composer or side pane.
	ch, open := a.OpenChatView()
	if !open {
		sh.noChatDrop(W, H)
	}
	if !sh.panes.Has(paneList) {
		sh.panes, sh.listDiv = newPanes()
	}
	l := &sh.panes
	// A drag of the list's divider moves the list's width, and a drag of the
	// split's its panes' shares, which the settings and the state keep.
	// A press anywhere in a pane makes it the one in use (Rex focuses a pane
	// on a click), its content's boxes included; in the split, its chat.
	beforeWidth := l.Fixed(paneList)
	ev := l.Update(c, workspace.Keys{PressAnywhere: true})
	if ev.Moved {
		if w := l.Fixed(paneList); w > 0 && w != beforeWidth {
			s.Settings.SidebarWidth = w
			s.Touch()
		}
		sh.splitMoved(a)
	}
	if ev.Focus {
		sh.splitPressed(a)
	}
	was := l.Focus()
	ref := model.ChatRef(0)
	if open {
		ref = ch.Ref()
	}
	sh.syncPanes(ref, open, narrow)
	side := sh.sideSlot(s.Panes.Pane)
	// A narrow window gives an open side pane the whole window: it shows
	// Back (Panes.Covering), and closing it shows the chat again.
	covering := l.Solo() == paneSide
	if covering != s.Panes.Covering {
		s.Panes.Covering = covering
		s.Touch()
	}
	// The rail goes with the list beside what a narrow window shows alone.
	railW := e.RailWidth(W)
	// Keep the inspector at its requested width before spending space on labels.
	if open && !l.Hidden(paneList) && s.Panes.Pane != state.PaneNone && railW+e.Pt(l.Fixed(paneList)+l.Fixed(paneSide)+320)+2*r.Px.Gutter > W {
		railW = e.Pt(railPt)
	}
	if solo := l.Solo(); solo == paneChat || solo == paneSide {
		railW = 0
	}
	// The panes float on the field (panes.go): Inset from the window's
	// edges, Gutter between them, under the titlebar band.
	prof := r.Surface(theme.SurfacePane, k.Inactive())
	in, gut := prof.Inset, prof.Gutter
	railW = sh.fitSplit(a, W, railW, in, gut)
	wideRail := railW > e.Pt(railPt)
	untabbed := len(a.ChatTabs()) < int(ztheme.T.MinTabs) && sh.pill.Label == ""
	paneTop := tbH
	if wideRail && untabbed {
		paneTop = 0
	}
	// Without tabs, the hidden list's chat rises into the band: its title
	// row starts after the list's toggle (header) instead of under an
	// empty band.
	low := tbH
	if sh.liftChat(a, railW, narrow, untabbed) {
		low = 0
		if !wideRail && sh.listHidden() {
			paneTop = 0
		}
	}
	sh.glideFrame(W, H, narrow, ev.Moved)
	railW, origin, paneTop, listTop := sh.sidebar(railW, paneTop, tbH, low, gut)
	sh.lifted = paneTop < tbH && !(railW > e.Pt(railPt) && !sh.glide.list.moving)
	arrange := func() {
		l.Arrange([4]float32{theme.Snap(origin + max(in-railW, 0)), paneTop, theme.Snap(W - in), H - in},
			workspace.Metrics{Scale: k.Scale(), Gutter: [2]float32{gut, gut}, Min: [2]float32{e.Pt(120), e.Pt(120)}})
	}
	// The split view's chats are panes of the layout from the chat pane on,
	// in the conversation's room (split.go), and a tab dropped on it joins
	// them.
	if ref := s.Req.UsePane; ref != 0 {
		s.Req.UsePane = 0
		a.UsePane(ref)
	}
	sh.followGrip(a)
	split := sh.splitArrange(a, open && !narrow && !covering, gut, arrange)
	sh.keepFocus(was)
	sh.splitFocus(a)
	sh.chatPane = [4]float32{}
	if l.Shown(paneChat) {
		sh.chatPane = sh.splitRegion()
		if open && !narrow && !covering {
			sh.splitPlace()
		}
	}
	// whether the tabs are up, for the chat's header, which builds before
	// them (it leaves the name to the tab)
	// the tabs start after the list's toggle (the account is in the rail)
	tabX0 := e.Pt(trafficPt+8) + sh.sidebarW()
	if l.Shown(paneChat) {
		tabX0 = max(tabX0, sh.chatPane[0])
	}
	tabX1 := W - in - sh.pillRoom() // the tabs end before the update button
	// The tabs expose a one-click split even when the rail has no labels.
	tabSplit := open && !ch.Locked() && !narrow && len(sh.Set.MorePanes) > 0 && sh.Set.Spotlight != nil &&
		(!a.SplitOn() || len(a.Panes()) < a.MaxPanes()) && sh.tabsUp(a, tabX0, tabX1-e.Pt(sidebarItemPt))
	if tabSplit {
		tabX1 -= e.Pt(sidebarItemPt)
	}
	e.SetTabbed(sh.tabsUp(a, tabX0, tabX1))

	// A narrow window slides between the list and what it opens (SH-007):
	// an opened chat comes in from the right over the list, dimmed beneath
	// it; going back brings the list in from the left. The titlebar is the
	// new view's from the start.
	view := narrowNone
	if narrow && sh.Slides {
		view = narrowList
		if open {
			view = narrowDetail
		}
	}
	dx := float32(0) // the sliding view's distance from its place
	p, sliding := sh.slide.step(view, c.Input().Time, r.Dur(ztheme.T.DurStandard))
	if sliding {
		c.RequestFrame()
		if view == narrowDetail {
			sh.beneath(a, W, H, tbH, p)
			dx = (1 - p) * W
		} else {
			// What it covers is gone (the chat closed): the field.
			theme.At(c, 0, tbH, W, H-tbH)
			c.NextBG(r.Colors[theme.Field])
			c.Box(base.Floating|ui.DrawBackground, "slide backdrop")
			dx = -(1 - p) * W
		}
	}
	// where pane id is drawn this frame (glide.go), the slide's distance on,
	// and how far it is shown
	panes := [...]workspace.PaneID{paneList, paneChat, paneSide}
	var drawn [4][4]float32
	var showing [4]float32
	for _, id := range panes {
		drawn[id], showing[id] = sh.glided(id, gut)
	}
	listW := drawn[paneList][2] - drawn[paneList][0]
	if slide := &sh.glide.list; slide.moving {
		listW = slide.width
		edge := max(railW, l.Rect(paneChat)[0]-gut)
		drawn[paneList] = [4]float32{railW, listTop, edge, H - in}
		showing[paneList] = ease((slide.phase - 0.2) / 0.7)
	}
	rect := func(id workspace.PaneID) [4]float32 {
		pr := drawn[id]
		// Tabs belong to conversations. Keep the list header and search field
		// fixed when the second chat opens or the last other tab closes.
		if id == paneList {
			pr[1] = listTop
		}
		pr[0], pr[2] = pr[0]+dx, pr[2]+dx
		return pr
	}
	// a pane shows while the layout has it or it glides away
	up := func(id workspace.PaneID) bool {
		if id == paneList && sh.glide.list.moving {
			return drawn[id][2] > drawn[id][0]
		}
		return l.Shown(id) || showing[id] > 0.001
	}
	if railW > 0 {
		sh.rail(a, dx, railW, H, tbH)
	}
	// With the list away, the conversation's top-left corner sits in the
	// bend of the rail and the titlebar band: round it, and square it again
	// as the list slides in beside it.
	sh.chatCorner = 0
	if railW > 0 && !split {
		if g := &sh.glide.list; g.moving {
			sh.chatCorner = r.Px.RadiusMedium * (1 - ease(g.phase/0.65))
		} else if !up(paneList) {
			sh.chatCorner = r.Px.RadiusMedium
		}
	}
	for _, id := range panes {
		if up(id) && !(split && id == paneChat) {
			op := showing[id]
			if id == paneChat || id == paneList {
				op = 1
			}
			sh.surfaceAt(id, rect(id), op)
		}
	}
	// A pane that puts none of its controls in the Tab order (a screen not
	// on it yet: the Calls page) leaves the frame's Tab to build order, so
	// that Tab still reaches them; so do selection mode (its checkboxes)
	// and the picker, as upstream's (zf:src/ui/mod.rs main_navigation).
	if s.Panes.Selecting || s.Panes.Picker != state.PickerNone {
		e.TabInBuildOrder()
	}
	// The slots build in the window's root, over their panes, so that their
	// Rects are window coordinates; each pane's title row after its content.
	if up(paneList) && showing[paneList] > 0 {
		n := e.TabStops()
		c.PushOpacity(showing[paneList])
		sh.listIn(rect(paneList), listW, W, H)
		c.PopOpacity()
		if e.TabStops() == n {
			e.TabInBuildOrder()
		}
	}
	switch {
	case split:
		sh.splitPanes(a)
	case l.Shown(paneChat):
		sh.chat(a, rect(paneChat), open)
	}
	// Keyboard activation in a secondary pane can request a switch while
	// building that pane. Finish its state trade before building its inspector.
	if ref := s.Req.UsePane; ref != 0 && s.Panes.Pane == state.PaneInfo && s.Panes.InfoView == state.InfoAI {
		s.Req.UsePane = 0
		a.UsePane(ref)
	}
	if l.Shown(paneSide) {
		c.PushOpacity(showing[paneSide])
		defer c.PopOpacity()
		sp := rect(paneSide)
		sr := sh.body(sp)
		if side != nil {
			n := e.TabStops()
			side.Build(e, sr)
			if e.TabStops() == n {
				e.TabInBuildOrder()
			}
		} else {
			e.Placeholder(sr, paneName(s.Panes.Pane))
		}
		// A side pane with items for its title row (an inspector's title)
		// builds them there.
		sh.header(&sh.sideTB, "Side header", paneName(s.Panes.Pane), sp)
		if band, ok := side.(screen.ToolbarPart); ok && side != nil {
			band.Toolbar(e, &sh.sideTB)
		} else {
			sh.sideTB.Title()
		}
		sh.sideTB.End()
	}
	sh.tintPopover() // a space's colours: from its strip cell or the View menu
	sh.titlebar(a, railW, tabSplit)
	// the tabs start over the conversation, after the account block
	sh.chatTabs(a, tabX0, tabX1, tbH)
	if !sh.glide.list.moving {
		sh.divider()
	}
	if sliding {
		// A slide moves what is drawn, so the window takes no press, hover
		// or scroll until it ends (zf:src/ui/mod.rs slide_shield).
		theme.At(c, 0, 0, W, H)
		c.Box(base.Floating|ui.Clickable, "slide shield")
	}

	sh.overlays()
}

// aiPage owns all the room beside the rail. The conversation, its tabs
// and any split remain in place for the return to Chats.
func (sh *Shell) aiPage(a *state.Account, W, H, tbH float32) {
	e := &sh.env
	if sh.aiAcct != a.Serial {
		sh.closeAI()
		sh.aiAcct = a.Serial
	}
	sh.slide, sh.glide = narrowSlide{}, paneGlide{}
	sh.chatPane = [4]float32{}
	e.SetTabbed(false)
	e.SetContentInset(0)
	e.TabInBuildOrder()
	in := e.K.Theme().Surface(theme.SurfacePane, e.K.Inactive()).Inset
	railW := e.RailWidth(W)
	sh.rail(a, 0, railW, H, tbH)
	top := tbH
	if railW > e.Pt(railPt) && sh.pill.Label == "" {
		top = 0
	}
	r := screen.Rect{X: railW, Y: top, W: max(0, W-railW-in), H: max(0, H-top-in)}
	if p := sh.Set.AIPage; p != nil {
		p.Build(e, r)
	} else {
		e.Placeholder(r, i18n.T("AI access"))
	}
	sh.titlebar(a, railW, false)
}

func (sh *Shell) closeAI() {
	if sh.aiAcct != 0 {
		if p, ok := sh.Set.AIPage.(screen.PaneCloser); ok {
			p.Closed(&sh.env)
		}
		sh.aiAcct = 0
	}
}

func (sh *Shell) overlays() {
	for _, o := range [...]screen.Overlay{sh.Set.Picker, sh.Set.Cropper, sh.Set.StickerMaker, sh.Set.Dialogs, sh.Set.Peek, sh.Set.Spotlight, sh.Set.MapView} {
		if o != nil {
			o.Build(&sh.env)
		}
	}
	if sh.viewerIn {
		// the media viewer over everything, a modal (ui/viewer.NewInline)
		sh.Set.ViewerInline.Build(&sh.env)
	}
}

// listIn builds the list in its pane r inside the one box it always has,
// at the window's corner so that its Rects stay window coordinates and its
// boxes keep their identities from frame to frame. While its edge sweeps
// (glide.go) the list keeps its full width fullW and the box clips it at
// the edge; a space's list comes in from the side of the one it left
// (spaces.go), clipped the same way. At rest it clips nothing, so what the
// list opens past its edge (a menu, a popover) is whole.
func (sh *Shell) listIn(r [4]float32, fullW, W, H float32) {
	c := sh.env.C()
	x, w, fl := float32(0), W, ui.Flags(0)
	sh.swipeSpaces(r)
	if r[2]-r[0] < fullW-0.5 {
		// The list slides behind the rail. Keep its trailing edge with
		// the chat, so text and controls never get squeezed or rewrapped.
		x, w, fl = r[0], r[2]-r[0], ui.Clip
		r[0], r[2] = w-fullW, w
	}
	dx, fade := sh.spaceShift()
	if dx != 0 {
		w, fl = min(w, r[2]), ui.Clip
		r[0], r[2] = r[0]+dx, r[2]+dx
	}
	theme.At(c, x, 0, w, H)
	c.NextOpacity(fade)
	c.Push(c.Box(base.Floating|fl, "list pane"))
	sh.list(r)
	c.Pop()
}

// list builds the chat list (or the Calls page's) in its pane r, and the
// pane's title row: the list's items, or the Calls tab's when its slot gives
// them (New call for New chat, CL-001).
func (sh *Shell) list(r [4]float32) {
	s, e := sh.S, &sh.env
	lr := sh.body(r)
	// The list's foot keeps clear of the pane's rounded corners, and the
	// spaces' strip sits there when there are several (spaces.go).
	lr.H = max(lr.H-e.K.Theme().Px.RadiusLarge/2, 0)
	if sh.spaces = s.Spaces(sh.spaces[:0]); s.Page == state.PageChats && len(sh.spaces) > 1 {
		strip := e.Pt(spaceStripPt)
		lr.H = max(lr.H-strip, 0)
		defer sh.spaceStrip(screen.Rect{X: lr.X, Y: lr.Y + lr.H, W: lr.W, H: strip})
	}
	switch {
	case s.Page == state.PageCalls && sh.Set.CallsPage != nil:
		sh.Set.CallsPage.Build(e, lr)
	case s.Page == state.PageCalls:
		e.Placeholder(lr, "Calls")
	case sh.Set.ChatList != nil:
		sh.Set.ChatList.Build(e, lr)
	default:
		e.Placeholder(lr, "Chat list")
	}
	sh.header(&sh.listTB, "List header", "Zap", r)
	var part screen.ToolbarPart = sh.Set.ChatList
	if tp := sh.callsTB; tp != nil && s.Page == state.PageCalls {
		part = tp
	}
	if part != nil {
		part.Toolbar(e, &sh.listTB)
	} else {
		sh.listTB.Title()
	}
	sh.listTB.End()
}

// chat builds what the pane beside the list shows in r: the open chat (the
// banner, the transcript, the composer or the selection bar), the Calls page,
// or the empty pane; and the pane's title row.
func (sh *Shell) chat(a *state.Account, r [4]float32, open bool) {
	sh.chatIn(a, r, open, 0)
}

// chatIn is chat in slot i: 0 the first screens (and the one pane with no
// split), others the split view's other panes' (MorePanes). The account's
// banners show in the first.
func (sh *Shell) chatIn(a *state.Account, r [4]float32, open bool, i int) {
	s, e := sh.S, &sh.env
	conv, comp, bar := sh.Set.Conversation, sh.Set.Composer, sh.selBar
	if i > 0 && i <= len(sh.Set.MorePanes) {
		p := sh.Set.MorePanes[i-1]
		conv, comp, bar = p.Conversation, p.Composer, sh.selBars[i-1]
	}
	b := sh.body(r)
	top := b.Y
	switch {
	case open && i == 0:
		// the transcript runs under the title row and the banner, which
		// build after it, over it: the banner's height is the last frame's
		top += sh.bannerH
	case open:
	case s.Page != state.PageCalls || sh.Set.CallsContent == nil:
		top += sh.banner(a, screen.Rect{X: b.X, Y: b.Y, W: b.W})
	}
	switch {
	case open:
		// In selection mode the conversation's selection bar takes the
		// composer's place.
		selecting := s.Panes.Selecting && bar != nil
		ch := e.Pt(52)
		switch {
		case selecting:
			ch = bar.SelectionBarHeight(e, b.W)
		case comp != nil:
			ch = comp.Height(e, b.W)
		}
		if !s.Side {
			sh.composerH = ch
		}
		foot := r[3] - ch
		// from the pane's top: its content starts below the title row and
		// the banner at rest and scrolls up under them (ContentInset)
		y0 := r[1]
		if i == 0 && sh.lifted {
			// A title row raised into the band leaves it the window's
			// chrome: the messages stay on the surface, below it.
			y0 = sh.chatTop
		}
		tr := screen.Rect{X: b.X, Y: y0, W: b.W, H: max(foot-y0, 0)}
		if conv != nil {
			e.SetContentInset(top - y0)
			if i == 0 {
				e.SetPaneCorner(sh.chatCorner)
			}
			conv.Build(e, tr)
			e.SetContentInset(0)
			e.SetPaneCorner(0)
		} else {
			e.Placeholder(screen.Rect{X: b.X, Y: top, W: b.W, H: max(foot-top, 0)}, "Conversation")
		}
		if i == 0 {
			sh.bannerH = sh.banner(a, screen.Rect{X: b.X, Y: b.Y, W: b.W})
		}
		cr := screen.Rect{X: b.X, Y: foot, W: b.W, H: ch}
		switch {
		case selecting:
			bar.BuildSelectionBar(e, cr)
		case comp != nil:
			comp.Build(e, cr)
		default:
			e.Placeholder(cr, "Composer")
		}
	case s.Page == state.PageCalls && sh.Set.CallsContent != nil:
		n := e.TabStops()
		sh.Set.CallsContent.Build(e, b)
		if e.TabStops() == n {
			e.TabInBuildOrder()
		}
	default:
		if top == b.Y {
			top = r[1]
		}
		sh.empty(screen.Rect{X: b.X, Y: top, W: b.W, H: r[3] - top})
	}
	tb := &sh.chatTB[min(i, len(sh.chatTB)-1)]
	sh.header(tb, sh.chatLabel[min(i, len(sh.chatLabel)-1)], "Zap", r)
	if open && conv != nil {
		conv.Toolbar(e, tb)
	} else if open {
		tb.Title()
	}
	tb.End()
}

// beneath builds a narrow window's list view under the chat sliding in
// over it, dimming as the chat comes (zf:src/ui/mod.rs slide_in).
func (sh *Shell) beneath(a *state.Account, W, H, tbH, p float32) {
	e, c := &sh.env, sh.env.K.Context()
	// The list beneath takes no key: the frame's keys are no one's
	// mid-slide, but for those a focused field took at Begin.
	for i := range c.KeyCount() {
		c.ClaimKey(i)
	}
	railW, in := e.Pt(railPt), e.K.Theme().Px.Inset
	sh.rail(a, 0, railW, H, tbH)
	lp := [4]float32{railW, tbH, W - in, H - in}
	sh.surface(paneList, lp)
	sh.list(lp)
	theme.At(c, 0, 0, W, H)
	c.NextBG(uint32(p * 0x50))
	c.Box(base.Floating|ui.DrawBackground, "slide dim")
}

// What a narrow window shows: the chat list, or what was opened from it
// (zf:src/ui/mod.rs NarrowView).
const (
	narrowNone = iota // the window is not narrow
	narrowList
	narrowDetail
)

// narrowSlide follows a narrow window's view from frame to frame
// (zf:src/ui/mod.rs narrow_slide).
type narrowSlide struct {
	view  int
	on    bool
	start int64
}

// step takes the frame's view at time now (ns) and reports how far the
// slide to it, dur seconds long (ztheme.T.DurStandard; 0 under Reduce
// Motion: none), has come (0 to 1, eased out) while one is under way. A view
// shown on widening or narrowing the window appears without one.
func (sl *narrowSlide) step(view int, now int64, dur float32) (float32, bool) {
	before := sl.view
	sl.view = view
	if view == narrowNone {
		sl.on = false
		return 1, false
	}
	if before != narrowNone && before != view {
		sl.on, sl.start = true, now
	}
	if !sl.on || dur <= 0 {
		sl.on = false
		return 1, false
	}
	t := float32(now-sl.start) / (dur * 1e9)
	if t >= 1 {
		sl.on = false
		return 1, false
	}
	return theme.EaseOut(t), true
}

// announce has the screen reader say what waits (State.Announce, AX-001):
// an error interrupts it, the rest waits its turn; while the app is locked
// only the connection and the history are said (zf:src/ui/mod.rs announce).
func (sh *Shell) announce(c *ui.Context) {
	said, assertive := sh.S.TakeAnnouncement(sh.said[:0], !sh.S.Lock.Locked)
	sh.said = said
	switch {
	case len(said) == 0:
	case assertive:
		c.Announce(string(said))
	default:
		c.AnnouncePolite(string(said))
	}
}

// sideButtons steps through the window's history with the mouse's side
// buttons, as a browser does: Back goes back (in a narrow window, from a
// chat opened from the list to the list), Forward forward
// (zf:src/ui/mod.rs history_buttons). Overlays are not places, and the
// buttons stay out of them while one is open, as the keyboard's shortcuts
// do: a dialog, a picker, a reaction, a selection, a menu or another modal.
func (sh *Shell) sideButtons(c *ui.Context) {
	in, s := c.Input(), sh.S
	back, fwd := in.Pressed[ui.ButtonBack], in.Pressed[ui.ButtonForward]
	if !back && !fwd {
		return
	}
	if s.Dialog.Open() || s.Panes.Picker != state.PickerNone || s.Panes.ReactTarget.Open() || s.Panes.Selecting || c.ModalOpen() {
		return
	}
	if back {
		s.Back()
	} else {
		s.Forward()
	}
}

// paneChanged runs the PaneCloser of the side pane that stopped showing: it
// closed, or its chat or account changed.
func (sh *Shell) paneChanged(a *state.Account) {
	p := sh.S.Panes.Pane
	if sh.S.Page == state.PageAI {
		p = state.PaneNone
	}
	if p == sh.lastPane && a.Open == sh.lastChat && a.Index == sh.lastAcct {
		return
	}
	if prev := sh.sideSlot(sh.lastPane); prev != nil {
		if pc, ok := prev.(screen.PaneCloser); ok {
			pc.Closed(&sh.env)
		}
	}
	sh.lastPane, sh.lastChat, sh.lastAcct = p, a.Open, a.Index
}

// sideSlot is the slot of side pane p, nil for none.
func (sh *Shell) sideSlot(p state.Pane) screen.SidePane {
	switch p {
	case state.PaneInfo:
		return sh.Set.Info
	case state.PaneSearch:
		return sh.Set.Search
	case state.PaneMessageInfo:
		return sh.Set.MessageInfo
	}
	return nil
}

func paneName(p state.Pane) string {
	switch p {
	case state.PaneInfo:
		return "Info"
	case state.PaneSearch:
		return "Search"
	}
	return "Message info"
}

// empty gives the unselected conversation a route into an existing or new chat.
func (sh *Shell) empty(r screen.Rect) {
	s, e, k := sh.S, &sh.env, sh.env.K
	c, rr := k.Context(), k.Theme()
	e.Begin(r, "empty")
	msg := i18n.T("Select a chat on the left.")
	if a := s.Acct(); a == nil || a.Model.Chats.Len() == 0 {
		msg = i18n.T("Your chats appear on the left as they load.")
	}
	if s.Panes.ListHidden {
		msg = ""
	}
	c.NextSize(ui.Px(r.W), ui.Px(r.H))
	c.NextAxis(ui.AxisY)
	c.NextCross(ui.CrossCenter)
	c.NextJustify(ui.JustifyCenter)
	c.NextRole(ui.RoleGroup)
	c.NextSemName("Zap")
	c.NextSemValueBytes(base.StrBytes(msg))
	c.Push(c.Box(0, "empty column"))
	if r.H >= e.Pt(220) {
		d := e.Pt(52)
		iw, ih := k.IconSize(sh.ic.logo)
		c.NextSize(ui.Px(max(d, iw)), ui.Px(max(d, ih)))
		c.NextAxis(ui.AxisY)
		c.NextCross(ui.CrossCenter)
		c.NextJustify(ui.JustifyCenter)
		c.Push(c.Box(0, "logo"))
		k.Icon(sh.ic.logo, rr.Colors[theme.Label2])
		c.Pop()
		c.NextSize(ui.Px(1), ui.Px(e.Pt(6)))
		c.Box(0, "logo gap")
	}
	rexui.Label(k.Kit, "Zap", rexui.LabelOpts{Style: rexui.TextLargeTitle, Color: rexui.Of(theme.Label2)})
	if msg != "" {
		k.NextWidth(ui.Pct(1))
		k.NextAlign(ui.AlignCenter)
		rexui.Label(k.Kit, msg, rexui.LabelOpts{Color: rexui.Of(theme.Label2), Wrap: true})
	}
	if r.H >= e.Pt(300) {
		c.NextAnchor(ui.AnchorBottom, 0, e.Pt(22))
	} else {
		c.NextSize(ui.Px(1), ui.Px(e.Pt(12)))
		c.Box(0, "action gap")
	}
	c.NextAxis(ui.AxisY)
	c.NextCross(ui.CrossCenter)
	c.NextSize(ui.Pct(1), ui.Children(1))
	c.Push(c.Box(0, "empty shortcuts"))
	create, search := i18n.T("New chat"), i18n.T("Search everything")
	font := rr.Sizes[theme.SizeLarge].Font.Font
	axis := ui.AxisX
	if k.TextWidth(font, create)+k.TextWidth(font, search)+e.Pt(80) > r.W {
		axis = ui.AxisY
	}
	k.NextGap(theme.Space2)
	k.BeginContainer(axis, ui.CrossCenter, "chat actions", ui.Children(1), ui.Children(1), 0)
	start := rexui.Button(k.Kit, create, rexui.ButtonOpts{Variant: rexui.ButtonPlain, Size: theme.SizeRegular})
	e.TabStop(screen.StopEmptyNewChat, start.ID)
	if start.Clicked {
		s.OpenDialog(state.Dialog{Kind: state.DialogNewChat})
	}
	find := rexui.Button(k.Kit, search, rexui.ButtonOpts{Variant: rexui.ButtonPlain, Size: theme.SizeRegular})
	e.TabStop(screen.StopEmptySearch, find.ID)
	if find.Clicked {
		s.Spotlight = true
		s.Touch()
	}
	k.EndContainer()
	if s.Settings.ShowShortcutHints {
		c.NextSize(ui.Px(1), ui.Px(e.Pt(8)))
		c.Box(0, "hint gap")
		k.NextWidth(ui.Pct(1))
		k.NextAlign(ui.AlignCenter)
		rexui.Label(k.Kit, sh.emptyHint(), rexui.LabelOpts{Style: rexui.TextCallout, Color: rexui.Of(theme.Label2), Wrap: true})
	}
	c.Pop()
	c.Pop()
	e.End()
}

// emptyHint is "Ctrl+K to search · ? for keyboard shortcuts" in the
// language shown, in this platform's key names (screen.KeyHint), made
// again only when the language changes.
func (sh *Shell) emptyHint() string {
	if loc := i18n.Current(); sh.hint.text == "" || sh.hint.loc != loc {
		sh.hint.text, sh.hint.loc = screen.KeyHint(i18n.T("Ctrl+K to search · ? for keyboard shortcuts")), loc
	}
	return sh.hint.text
}

// railStops are the destinations' places in the Tab order.
var railStops = [...]screen.TabStop{destChats: screen.StopChats, destCalls: screen.StopCalls, destStarred: screen.StopStarred,
	destArchived: screen.StopArchived, destLocked: screen.StopLocked, destSettings: screen.StopSettings,
	destSplit: screen.StopSplit, destAI: screen.StopGlobalAI, destSearch: screen.StopGlobalSearch, destFloat: screen.StopFloat, destShortcuts: screen.StopShortcuts}

// The rail's destinations (zf:src/ui/rail.rs:62).
type destination uint8

const (
	destChats destination = iota
	destCalls
	destStarred
	destArchived
	destLocked
	destSplit
	destAI
	destSearch
	destFloat
	destShortcuts
	destSettings
)

// rail builds the navigation rail on the field: Chats, Calls and Starred at
// the top below the traffic lights; Archived and Locked while there are
// such chats, and Settings at the foot. The expanded rail also holds the
// account switcher. While the list is hidden the chats' avatars fill the space
// between (ui/chatlist's Compact).
func (sh *Shell) rail(a *state.Account, x, railW, H, tbH float32) {
	s, e, k := sh.S, &sh.env, sh.env.K
	c := k.Context()
	sh.count(a)
	theme.At(c, x, 0, railW, H)
	slide := &sh.glide.list
	if slide.moving {
		c.NextFlags(ui.Clip)
	}
	c.NextAxis(ui.AxisY)
	c.NextCross(ui.CrossStart)
	rail := c.Box(base.Floating, "rail")
	if k.Theme().Backdrop {
		rexui.GlassRegion(k.Kit, rail, rexui.GlassSidebar, 0)
	}
	c.Push(rail)
	compact := e.Pt(railPt)
	if slide.moving && slide.rail > compact {
		// Keep labels and avatars at their normal sizes. Fade between
		// the two arrangements instead of truncating names on every frame.
		if slide.phase >= 0.5 {
			railW = slide.rail
			c.PushOpacity(ease((slide.phase - 0.5) / 0.3))
		} else {
			railW = compact
			c.PushOpacity(ease((0.5 - slide.phase) / 0.3))
		}
		defer c.PopOpacity()
	}
	c.NextSize(ui.Pct(1), ui.Px(tbH))
	c.Box(0, "lights") // the traffic lights overhang the rail here
	// Below the lights the rail scrolls when the window is too short for
	// it, and Tab brings the focused button into view (SH-005,
	// zf:src/ui/rail.rs:32-33).
	sh.railScroll.HideBars = true
	k.NextWidth(ui.Px(railW))
	k.NextHeight(ui.Px(max(H-tbH, 0)))
	v := k.BeginScroll("Rail", &sh.railScroll, base.ScrollVertical)
	wide := railW > compact
	sh.railAccountKey = 0
	cell := e.Pt(cellPt)
	if wide {
		cell = theme.Snap(k.Theme().Window.Sidebar.RowH)
	}
	dest := func(d destination, ic icon.ID, name, tip string, lit bool) bool {
		if wide {
			return sh.labeledDestination(d, ic, name, tip, lit, railW, cell)
		}
		return sh.dest(d, ic, name, tip, lit)
	}
	y := float32(0)
	at := func(focused bool, h float32) {
		if focused {
			c.ScrollIntoView(v.Inner, [4]float32{0, y, railW, y + h})
		}
		y += h
	}
	chats := s.Page == state.PageChats
	// The tooltips are upstream's labels, with the shortcut (rail.rs:286-333).
	at(dest(destChats, sh.ic.chats, i18n.T("Chats"), c.Fmt().Str(i18n.T("Chats")).Str(" (⌘+Shift+1)").String(), chats && a.Mode == state.ListChats), cell)
	at(dest(destCalls, sh.ic.calls, i18n.T("Calls"), c.Fmt().Str(i18n.T("Calls")).Str(" (⌘+Shift+2)").String(), s.Page == state.PageCalls), cell)
	at(dest(destStarred, sh.ic.starred, i18n.T("Starred messages"), "", chats && a.Mode == state.ListStarred), cell)
	archived := sh.archived > 0 || a.Mode == state.ListArchived
	locked := sh.locked > 0 || a.Mode == state.ListLocked
	extra := func() {
		if archived {
			at(dest(destArchived, sh.ic.archived, i18n.T("Archived"), "", chats && a.Mode == state.ListArchived), cell)
		}
		if locked {
			at(dest(destLocked, sh.ic.locked, i18n.T("Locked"), "", chats && a.Mode == state.ListLocked), cell)
		}
	}
	if wide {
		extra()
		sp := k.Theme().Window.Sidebar
		h := theme.Snap(sp.HeaderH + sp.GroupGap)
		c.NextSize(ui.Pct(1), ui.Px(h))
		c.NextPadding(theme.Snap(sp.HeaderX), theme.Snap(sp.GroupGap), 0, 0)
		c.NextAxis(ui.AxisX)
		c.NextCross(ui.CrossCenter)
		c.Push(c.Box(0, "section"))
		header := rexui.SidebarLook.Header
		if k.Inactive() {
			header = rexui.SidebarLook.HeaderInactive
		}
		c.NextFont(k.Theme().Styles[theme.StyleSidebarHeader].Font)
		c.NextTextColor(header.RGBA(k.Theme()))
		c.NextSize(ui.TextSize(0), ui.Px(sp.HeaderH))
		c.NextRole(ui.RoleLabel)
		c.Box(ui.DrawText, "Zap")
		c.Pop()
		at(false, h)
	}
	ch, open := a.OpenChatView()
	if s.Page != state.PageAI && a.SplitOn() {
		at(dest(destSplit, sh.ic.unsplit, i18n.T("Close the split"), i18n.T("Close the split (⌃⌥U)"), false), cell)
	} else if s.Page != state.PageAI && !e.Narrow() && (!open || !ch.Locked()) && len(sh.Set.MorePanes) > 0 && sh.Set.Spotlight != nil {
		at(dest(destSplit, sh.ic.split, i18n.T("Split view"), i18n.T("Open beside the open chat"), s.SplitPicker), cell)
	}
	at(dest(destAI, sh.ic.ai, i18n.T("AI settings"), i18n.T("AI access"), s.Page == state.PageAI), cell)
	// In compact mode leave at least two avatar slots at short heights.
	if wide || H-y-tbH > e.Pt(340) {
		at(dest(destSearch, sh.ic.search, i18n.T("Search everything"), c.Fmt().Str(i18n.T("Search everything")).Str(" (⌘K)").String(), s.Spotlight && !s.SplitPicker), cell)
		if open && !ch.Locked() && chats {
			at(dest(destFloat, sh.ic.float, i18n.T("Float chat"), c.Fmt().Str(i18n.T("Float the chat over other apps")).Str(" (⌃⌥P)").String(), s.Pip.Acct == a.ID && s.Pip.Ref == a.Open), cell)
		}
	}
	foot := e.K.Theme().Px.Inset
	bottom := cell + foot
	if wide {
		bottom += cell + e.Pt(40)
	} else {
		bottom += cell // the account
		if archived {
			bottom += cell
		}
		if locked {
			bottom += cell
		}
	}
	mid := H - tbH - y - bottom
	// The rail's empty middle: a double click shows or hides the chat list
	// (the avatars of a hidden list over it take their own presses).
	if s.Page == state.PageAI {
		c.NextSize(ui.Pct(1), ui.Px(max(mid, 0)))
		c.Box(0, "spacer")
	} else if !wide && (sh.listHidden() || slide.moving) && sh.Set.ChatList != nil && mid > e.Pt(64) {
		dh := e.Pt(9)
		sh.railDivider(dh)
		at(false, dh)
		mid -= dh
		c.NextSize(ui.Pct(1), ui.Px(mid))
		// (the pictures' list over it has its own empty part, chatlist)
		sh.toggleOnDoubleClick(c.Box(ui.Clickable, "compact"))
		if sh.compact != nil {
			if slide.moving {
				c.PushOpacity(ease(1 - slide.phase/0.4))
			}
			// in the rail's scrolled content, under its destinations
			sh.compact.Compact(e, screen.Rect{X: x, Y: y, W: railW, H: mid})
			if slide.moving {
				c.PopOpacity()
			}
		}
	} else {
		c.NextSize(ui.Pct(1), ui.Px(max(mid, 0)))
		c.NextRole(ui.RoleGroup)
		c.NextSemName(railHint(sh.listHidden()))
		sh.toggleOnDoubleClick(c.Box(ui.Clickable, "spacer"))
	}
	at(false, max(mid, 0))
	if !wide {
		extra()
	} else {
		at(dest(destShortcuts, sh.ic.shortcuts, i18n.T("Keyboard shortcuts"), i18n.T("Keyboard shortcuts (? when not typing)"), false), cell)
	}
	// Upstream leaves these two untranslated (rail.rs:325-331).
	settingsTip := c.Fmt().Str(i18n.T("Settings")).Str(" (⌘+,)").String()
	if s.Win.Open[state.WinSettings] {
		settingsTip = c.Fmt().Str(i18n.T("Close settings")).Str(" (⌘+,)").String()
	}
	at(dest(destSettings, sh.ic.settings, i18n.T("Settings"), settingsTip, s.Win.Open[state.WinSettings]), cell)
	if wide {
		at(sh.railAccount(a, railW, e.Pt(40)), e.Pt(40))
	} else {
		at(sh.compactAccount(a), cell)
	}
	c.NextSize(ui.Pct(1), ui.Px(foot))
	c.Box(0, "foot")
	k.CloseScrollContent(&v)
	k.CloseScroll(&v)
	c.Pop()
}

// liftChat reports whether the chat's title row may share the titlebar
// band once the list is hidden: Chats with a chat open beside a rail, no
// tabs or update button in the band, and one chat pane (a split's panes
// keep their rows under the band).
func (sh *Shell) liftChat(a *state.Account, railW float32, narrow, untabbed bool) bool {
	_, open := a.OpenChatView()
	return untabbed && open && railW > 0 && !narrow && !a.SplitOn() && sh.S.Page == state.PageChats
}

// railHint names the rail's empty part: what a double click there does.
func railHint(hidden bool) string {
	if hidden {
		return i18n.T("Double-click to show the chat list")
	}
	return i18n.T("Double-click to hide the chat list")
}

// toggleOnDoubleClick shows or hides the chat list (⌘B) on a double click
// on box id, an empty part of the sidebar.
func (sh *Shell) toggleOnDoubleClick(id ui.ID) {
	if sh.env.C().Signal(id).DoubleClicked {
		sh.showList(sh.listHidden())
	}
}

// place remembers where the main window is, once, at its first frame (the
// window opened in its place: restoreFrame). After that the frame is read
// only when the window may have moved (noteFrame), never per frame: the
// platform's lookup is not free.
func (sh *Shell) place() {
	if sh.placed || sh.a == nil || sh.a.Win == nil {
		return
	}
	w := sh.a.Window()
	if w == nil {
		return
	}
	sh.placed = true
	if w.Fullscreen() || w.Zoomed() {
		return // the user frame is the one saved, which zooming kept
	}
	if x, y, fw, fh := w.Frame(); fw > 0 && fh > 0 {
		sh.keepFrame(x, y)
	}
}

// noteSize remembers the window's user size for the next start (points,
// Settings.WindowW and WindowH): a zoomed window keeps the size it unzooms
// to, and WindowMaximized says it is zoomed (zf:src/app.rs
// sync_window_state). The platform is asked only when the size changed.
func (sh *Shell) noteSize(pw, ph float32) {
	st := &sh.S.Settings
	if w := sh.mainWin(); w != nil && w.Zoomed() {
		st.WindowMaximized = true
		return
	}
	st.WindowW, st.WindowH = pw, ph
	sh.noteFrame() // a resize from a left or top edge moves it too
}

// sizeSettleNs is how long a new window size holds before it is noted.
const sizeSettleNs = 250_000_000

// mainWin is the main window's handle while it is open, nil otherwise.
func (sh *Shell) mainWin() *app.Win {
	if sh.a == nil || sh.a.Win == nil {
		return nil
	}
	if w := sh.a.Window(); w != nil && w.Open() {
		return w
	}
	return nil
}

// noteFrame remembers where the main window is now: its size changed, the
// app was left (EvDeactivated), the window is asked to close, or the app
// quits. Full screen leaves the place alone; a zoomed window keeps the
// place it unzooms to, and WindowMaximized says it is zoomed.
func (sh *Shell) noteFrame() {
	if !sh.placed {
		return
	}
	w := sh.mainWin()
	if w == nil || w.Fullscreen() {
		return
	}
	st := &sh.S.Settings
	if w.Zoomed() {
		st.WindowMaximized = true
		return
	}
	st.WindowMaximized = false
	if x, y, fw, fh := w.Frame(); fw > 0 && fh > 0 {
		sh.keepFrame(x, y)
	}
}

func (sh *Shell) keepFrame(x, y float64) {
	st := &sh.S.Settings
	if !st.HasWindowPos || float32(x) != st.WindowX || float32(y) != st.WindowY {
		st.WindowX, st.WindowY, st.HasWindowPos = float32(x), float32(y), true
	}
}

// noChatDrop takes files and pictures dropped on the window while no chat
// is open: "Open a chat first", as staging with no chat says upstream
// (zf:src/app.rs:5498-5500, CP-020). The composer's own target takes drops
// once a chat is open.
func (sh *Shell) noChatDrop(W, H float32) {
	c := sh.env.K.Context()
	theme.At(c, 0, 0, W, H)
	id := c.BoxKeyed(base.Floating, ui.HashString(0, "zapfast/no-chat-drop"), nil)
	c.AcceptDrop(id, ui.DropSpec{Kinds: ui.DropFiles | ui.DropImage, Ops: ui.DropCopy})
	if c.DropSignal(id).Dropped {
		sh.S.Toast([]byte(i18n.T("Open a chat first")), true)
	}
}

// anchorOf is the box with key as laid out (the popover's anchor: a press
// on it closes the popover and does not reach the button, which would open
// it again), else def.
func (sh *Shell) anchorOf(key ui.Key, def screen.Rect) screen.Rect {
	if rr := sh.env.K.Context().RectOf(key); rr[2] > rr[0] && rr[3] > rr[1] {
		return screen.Rect{X: rr[0], Y: rr[1], W: rr[2] - rr[0], H: rr[3] - rr[1]}
	}
	return def
}

// accountButton is our avatar as the switcher's button, sizePt points on
// the backdrop role (zf:src/ui/accounts.rs:26-55): our picture, and a dot
// when another account has unread chats. A click opens or closes the
// switcher. It returns the button's key.
func (sh *Shell) accountButton(a *state.Account, sizePt float32, backdrop theme.Role) ui.Key {
	s, e, k := sh.S, &sh.env, sh.env.K
	c, r := k.Context(), k.Theme()
	p := k.PressState("Accounts", base.HoverOn)
	p.Name = i18n.T("Switch account") // zf:src/ui/accounts.rs:33
	size := e.Pt(sizePt)
	k.BeginPress(&p, ui.RoleButton, ui.Px(size), ui.Px(size), 0, nil)
	name := a.Model.Me.Name()
	if len(name) == 0 {
		name = a.Model.Me.ID()
	}
	rexui.Avatar(k.Kit, model.S(name), rexui.AvatarOpts{Size: sizePt, Image: sh.myPicture(a, int32(size)), Backdrop: rexui.Of(backdrop)})
	if sh.unreadElsewhere() > 0 {
		// Ringed in the backdrop's colour so it reads on any picture.
		ring, dot := e.Pt(12), e.Pt(9)
		theme.At(c, size-e.Pt(3)-ring/2, e.Pt(3)-ring/2, ring, ring)
		c.NextBG(r.Colors[backdrop])
		c.NextRadius(ring / 2)
		c.NextAuditExempt(ui.AuditOverflow.Mask() | ui.AuditCovered.Mask())
		c.Push(c.Box(base.Floating|ui.DrawBackground, "elsewhere"))
		c.NextCenter()
		c.NextSize(ui.Px(dot), ui.Px(dot))
		c.NextBG(r.Colors[theme.Accent])
		c.NextRadius(dot / 2)
		c.Box(base.Floating|ui.DrawBackground, "dot")
		c.Pop()
	}
	sig := k.EndPress(&p)
	e.TabStop(screen.StopProfile, sig.ID)
	if sig.Clicked {
		s.AccountMenu = !s.AccountMenu
		s.Touch()
	}
	return p.Key
}

// myPicture is our profile picture at px pixels from the window's image
// cache (asked for once; it follows the file the core reports), 0 while
// there is none.
func (sh *Shell) myPicture(a *state.Account, px int32) img.Handle {
	m := &sh.me
	me := a.Model.Me.ID()
	// A relinked number is a new session (Serial) and, once it says so, a
	// new Me: its picture is asked for again.
	if m.acct != a || m.serial != a.Serial || m.me != a.Model.Me.Gen() || len(me) == 0 {
		*m = myAvatar{acct: a, serial: a.Serial, me: a.Model.Me.Gen(), path: m.path[:0]}
		if len(me) == 0 {
			return 0
		}
	}
	if l := a.Model.Link.Status(); !m.asked && l != abi.LinkStatusTagLoggedOut && l != abi.LinkStatusTagUnlinked {
		// An unlinked core has none to give, and would spend the one ask.
		m.asked = true
		a.FetchAvatar(me, false) // the file arrives as an event
	}
	if g := a.Model.Avatars.Gen(); !m.read || g != m.gen {
		m.read, m.gen = true, g
		path, id, ok := a.Model.Avatars.Picture(me, false)
		if !ok {
			path = nil
		}
		if string(path) != string(m.path) {
			m.path = append(m.path[:0], path...)
		}
		// the picture's identity: a new one reuses the last one's file
		m.key = img.Key{Hash: id}
	}
	cache := sh.env.K.Images()
	if len(m.path) == 0 || cache == nil {
		return 0
	}
	key := m.key
	key.W, key.H, key.Flags = px, px, img.Cover
	h, _ := cache.Request(key, img.File(model.S(m.path)))
	return h
}

// unreadElsewhere is the account switcher's unread count.
func (sh *Shell) unreadElsewhere() int {
	return acct.UnreadElsewhere(sh.S, sh.S.Now().Unix())
}

// count shares the active account's counts with the Dock and switcher.
func (sh *Shell) count(a *state.Account) {
	c := a.ChatCounts(sh.S.Now().Unix())
	sh.railUnread, sh.archived, sh.archivedUnread, sh.locked = c.Unread, c.Archived, c.ArchivedUnread, c.Locked
}

var currentDestination = func() rexui.ButtonRecipe {
	recipe := rexui.IconButtonRecipes[rexui.IconBorderless]
	recipe.Label = rexui.Of(theme.Accent)
	recipe.LabelPressed = recipe.Label
	return recipe
}()

// dest builds one destination: its icon on a plate that is lit while the
// window shows it, with tip as its tooltip ("": the name); Archived carries
// how many archived chats are unread.
func (sh *Shell) dest(d destination, ic icon.ID, name, tip string, lit bool) (focused bool) {
	e, k := &sh.env, sh.env.K
	c, r := k.Context(), k.Theme()
	c.NextSize(ui.Pct(1), ui.Px(e.Pt(cellPt)))
	c.NextCross(ui.CrossCenter)
	c.NextJustify(ui.JustifyCenter)
	c.Push(c.Box(0, name))
	plate := e.Pt(platePt)
	c.NextSize(ui.Px(plate), ui.Px(plate))
	c.NextCross(ui.CrossCenter)
	c.NextJustify(ui.JustifyCenter)
	c.NextRadius(plate / 2) // round, as Rex's icon buttons
	flags := ui.Flags(0)
	opts := rexui.IconButtonOpts{Variant: rexui.IconBorderless, Size: theme.SizeLarge}
	if lit {
		c.NextBG(rexui.ChatRowLook.Selected.RGBA(r))
		flags = ui.DrawBackground
		opts.Recipe = &currentDestination
	}
	c.Push(c.Box(flags, "plate"))
	var st ui.SemState
	if lit {
		st = ui.SemSelected
	}
	c.NextSemState(st)
	k.NextSize(ui.Px(plate), ui.Px(plate)) // the whole plate answers, not its glyph
	sig := rexui.IconButton(k.Kit, ic, name, opts)
	if tip == "" {
		tip = name
	}
	rexui.Tooltip(k.Kit, sig.ID, tip)
	if n := sh.archivedUnread; d == destArchived && n > 0 {
		theme.At(c, plate-e.Pt(14), -e.Pt(2), e.Pt(20), e.Pt(16))
		c.NextAuditExempt(ui.AuditOverflow.Mask() | ui.AuditCovered.Mask())
		c.Push(c.Box(base.Floating, "badge"))
		rexui.BadgeCountN(k.Kit, n, rexui.BadgeOpts{Color: rexui.Of(theme.Accent)})
		c.Pop()
	}
	clicked := sig.Clicked
	focused = c.Focused(sig.ID) && c.FocusVisible()
	e.TabStop(railStops[d], sig.ID)
	c.Pop()
	c.Pop()
	if clicked {
		sh.activateDestination(d)
	}
	return focused
}

func (sh *Shell) activateDestination(d destination) {
	s := sh.S
	a := s.Acct()
	switch d {
	case destChats:
		s.Page = state.PageChats
		a.SetMode(state.ListChats)
		sh.showList(true) // Chats shows the chats, wherever the list went
	case destCalls:
		s.Page = state.PageCalls
	case destStarred:
		s.Page = state.PageChats
		a.SetMode(state.ListStarred)
	case destArchived:
		s.Page = state.PageChats
		a.SetMode(state.ListArchived)
	case destLocked:
		if a.Mode == state.ListLocked {
			s.Page = state.PageChats
		} else {
			s.OpenDialog(state.Dialog{Kind: state.DialogUnlockLockedChats})
		}
	case destSplit:
		if a.SplitOn() {
			a.CloseSplit()
		} else {
			sh.pickSplit()
		}
	case destAI:
		e := &sh.env
		s.OpenAI(a, 0)
		w, _ := e.C().Size()
		s.AIList = e.AINarrow(float32(w) - e.Pt(railPt) - e.K.Theme().Surface(theme.SurfacePane, e.K.Inactive()).Inset)
	case destSearch:
		s.Spotlight, s.SplitPicker = true, false
	case destFloat:
		s.FloatChat(a, a.Open)
	case destShortcuts:
		s.OpenDialog(state.Dialog{Kind: state.DialogShortcuts})
	case destSettings:
		s.OpenWindow(state.WinSettings)
	}
	s.Touch()
}

// accounts shows the account switcher at anchor.
func (sh *Shell) accounts(anchor screen.Rect) {
	if sh.Set.Accounts != nil && sh.S.AccountMenu {
		sh.Set.Accounts.Build(&sh.env, anchor)
	}
}

// toasts shows the waiting toasts stacked at the bottom right, above the
// composer, oldest on top (zf:src/ui/mod.rs:618-744), in rexui's toast
// stack: an info toast for 3.2 s (INFO_TOAST_LIFETIME), an error until
// dismissed, with "Copy this message". Workers may post while it runs
// (State.ToastsInto copies).
func (sh *Shell) toasts(W, H float32) {
	s, e, k := sh.S, &sh.env, sh.env.K
	sh.toastBuf = s.ToastsInto(sh.toastBuf[:0])
	if len(sh.toastBuf) == 0 {
		return
	}
	c := k.Context()
	inset := float32(theme.Space5)
	// the stack's room: the window, or what is above the composer, a
	// step over it
	room := H
	if sh.composerH > 0 {
		room = H - sh.composerH + e.Pt(inset-theme.Space3)
	}
	theme.At(c, 0, 0, W, room)
	c.Push(c.Box(base.Floating, "toast room"))
	st := rexui.BeginToastStack(k.Kit, i18n.T("Notifications")+"###toasts", rexui.ToastStackOpts{
		Inset: inset, Width: min(rexui.ToastLook.MaxW, W/k.Scale()-2*inset)})
	for i := range sh.toastBuf {
		t := &sh.toastBuf[i]
		o := rexui.StackToastOpts{Level: rexui.BannerInfo, Duration: float32(infoToastLife.Seconds())}
		head := t.Text
		if t.Error {
			o.Level, o.Duration = rexui.BannerError, 0
			o.ActionIcon, o.ActionIconName = sh.ic.copy, i18n.T("Copy this message")
			// the title is one line: an error's reason ("Could not open the
			// attachment: no such file") goes on the wrapped line below
			if i := bytes.Index(head, colonSpace); i > 0 && i+len(colonSpace) < len(head) {
				head, o.Message = head[:i], model.S(head[i+len(colonSpace):])
			}
		}
		o.Title = model.S(head)
		sig := st.Toast(t.ID, o)
		if sig.IconAction && c.ClipboardSet != nil {
			c.ClipboardSet(t.Text)
		}
		if sig.Dismissed {
			s.DismissToast(t.ID)
		}
	}
	rexui.EndToastStack(k.Kit, &st)
	c.Pop()
}

// ageToasts is the lock screen's part in the toasts: upstream keeps them
// behind the lock and drops an info toast once its lifetime passed
// (zf:src/app.rs, INFO_TOAST_LIFETIME), so an error waits for the reader
// after the unlock and an old info toast does not come back.
func (sh *Shell) ageToasts() {
	s := sh.S
	sh.toastBuf = s.ToastsInto(sh.toastBuf[:0])
	now := s.Now()
	for i := range sh.toastBuf {
		if t := &sh.toastBuf[i]; !t.Error && now.Sub(t.At) >= infoToastLife {
			s.DismissToast(t.ID)
		}
	}
}

// infoToastLife is how long an info toast shows (upstream's
// INFO_TOAST_LIFETIME, the banner's Duration).
const infoToastLife = 3200 * time.Millisecond

var colonSpace = []byte(": ")

type myAvatar struct {
	acct        *state.Account
	serial      uint64
	me          uint32 // Me.Gen when asked
	asked, read bool
	gen         uint32
	path        []byte
	key         img.Key
}

// fillInt appends tmpl to f with key replaced by n, without a string for n.
func fillInt(f *ui.Fmt, tmpl, key string, n int) *ui.Fmt {
	for len(tmpl) > 0 {
		i := strings.Index(tmpl, key)
		if i < 0 {
			return f.Str(tmpl)
		}
		f = f.Str(tmpl[:i]).Int(n)
		tmpl = tmpl[i+len(key):]
	}
	return f
}

// fillStr appends tmpl to f with key replaced by val (a translated pattern).
func fillStr(f *ui.Fmt, tmpl, key, val string) *ui.Fmt {
	for len(tmpl) > 0 {
		i := strings.Index(tmpl, key)
		if i < 0 {
			return f.Str(tmpl)
		}
		f = f.Str(tmpl[:i]).Str(val)
		tmpl = tmpl[i+len(key):]
	}
	return f
}

// bannerGrace is how long connecting or loading the history goes without
// the banner: a start that connects quickly never shows it, so the chat does
// not move down and back up as the window opens.
const bannerGrace = 1_500_000_000

// bannerHeld reports whether the banner is held back this frame: the account
// is connecting, or loading its chats or history, and has been for less than
// bannerGrace. A warning or an error shows at once.
func (sh *Shell) bannerHeld(a *state.Account) bool {
	c := sh.env.K.Context()
	syncing, _, _ := a.Model.Syncing()
	passing := false
	switch a.Model.Link.Status() {
	case abi.LinkStatusTagStarting, abi.LinkStatusTagConnecting:
		passing = true
	case abi.LinkStatusTagConnected:
		passing = syncing || !a.Model.Chats.Loaded()
	}
	now := c.Input().Time
	if !passing || now == 0 {
		sh.bannerFrom = 0
		return false
	}
	if sh.bannerFrom == 0 || sh.bannerAcct != a.Serial {
		sh.bannerFrom, sh.bannerAcct = now, a.Serial
		if sh.bannerOn {
			sh.bannerFrom -= bannerGrace // a banner on screen (Offline) gives way to this one at once
		}
	}
	if left := sh.bannerFrom + bannerGrace - now; left > 0 {
		c.WakeIn(left)
		return true
	}
	return false
}

// banner is the line under the open chat's header, or over the empty pane,
// at r (its height is the banner's): history loading and the connection.
// Upstream draws it there when the window's buttons share the
// headers' edge, as on macOS (zf:src/ui/mod.rs:88-91, :507-611,
// zf:src/ui/conversation.rs:62-108); its words are English there too. It
// returns the height it took (last frame's, laid out).
func (sh *Shell) banner(a *state.Account, r screen.Rect) float32 {
	e, k := &sh.env, sh.env.K
	c := k.Context()
	l := &a.Model.Link
	f := c.Fmt()
	level, action := rexui.BannerInfo, ""
	syncing, pct, hasPct := a.Model.Syncing()
	switch l.Status() {
	case abi.LinkStatusTagConnected:
		switch {
		case syncing && hasPct:
			f = fillInt(f, i18n.T("Loading chat history… {percent}%"), "{percent}", pct)
		case syncing || !a.Model.Chats.Loaded():
			f = f.Str(i18n.T("Loading chat history…"))
		default:
			sh.bannerOn = false
			return 0
		}
	case abi.LinkStatusTagStarting, abi.LinkStatusTagConnecting:
		f = f.Str(i18n.T("Connecting to WhatsApp…"))
	case abi.LinkStatusTagDisconnected:
		f = fillStr(f, i18n.T("Offline ({reason}). Reconnecting…"), "{reason}", model.S(l.Reason()))
		level, action = rexui.BannerWarning, i18n.T("Retry")
	case abi.LinkStatusTagFailed:
		f = f.Str(model.S(l.Error()))
		level, action = rexui.BannerError, i18n.T("Retry")
	default: // Unlinked, LoggedOut
		f = f.Str(i18n.T("Not linked to a phone"))
		level = rexui.BannerWarning
	}
	if sh.bannerHeld(a) {
		sh.bannerOn = false
		return 0
	}
	sh.bannerOn = true
	title := f.Str("###banner").String()
	h := e.Pt(44)
	if rr := c.RectOf(sh.bannerKey); rr[3] > rr[1] {
		h = rr[3] - rr[1]
	}
	// as tall as the banner (h, last frame's, places what is under it); the
	// context's padding, as a raw box takes no kit padding, which would wait
	// for the next kit container (the composer's row)
	c.NextPos(r.X, r.Y)
	c.NextSize(ui.Px(r.W), ui.Children(1))
	c.NextPadding(e.Pt(8), e.Pt(8), e.Pt(8), e.Pt(8))
	id := c.Box(base.Floating, "banner")
	sh.bannerKey = c.KeyOf(id)
	c.Push(id)
	if rexui.Banner(k.Kit, title, rexui.BannerOpts{Level: level, Action: action}).Action {
		a.Send(a.Cmd(abi.CommandTagReconnect))
	}
	c.Pop()
	return h
}

// windows opens the windows the screens asked for, from the main window's
// frame, brings forward the ones open already, and closes the ones asked
// to close. A window that closed is retired by its app.EvWindowClosed
// (WindowClosed); one asked for during a frame opens at the next safe
// point, and one that failed to then is retired here. An offscreen main
// window (tests, -o) opens no real windows: the ask stays in Win.Want.
func (sh *Shell) windows() {
	var op opener
	if sh.a.Win != nil {
		op = sh.a
	}
	sh.manage(op, false)
}

// WindowsAlone is windows with no main window open (the app's own
// events, App): only the windows asked for by State.OpenWindowAlone open,
// through the app's App; the others wait for the main window. It reports
// whether a window opened now is still to come forward (ask again).
func (sh *Shell) WindowsAlone(a *app.App) bool {
	if a == nil {
		return false
	}
	return sh.manage(a, true)
}

// opener opens a window (app.App; a fake in tests).
type opener interface {
	OpenWindow(cfg app.WindowConfig, b app.Builder) (*app.Win, error)
}

func (sh *Shell) manage(op opener, alone bool) (pending bool) {
	s := sh.S
	sh.viewerOver(alone)
	for w := state.Window(0); w < state.NumWindows; w++ {
		if w == state.WinViewer && sh.viewerIn {
			continue // over the main window (viewerOver)
		}
		if h := sh.wins[w]; h != nil {
			switch {
			case h.Err() != nil:
				s.Toast([]byte(h.Err().Error()), true)
				sh.closed(w)
			case s.Win.Shut[w] && h.ID() != 0:
				h.Close()
				s.Win.Shut[w] = false
			case sh.front[w] && h.ID() != 0:
				// opened since it was asked for alone: forward now
				sh.front[w] = false
				h.Show()
				h.Focus()
			}
		}
		if sh.wins[w] == nil {
			s.Win.Shut[w] = false
			sh.front[w] = false
		}
		pending = pending || sh.front[w]
		if !s.Win.Want[w] || op == nil || (alone && !s.Win.Alone[w]) {
			continue
		}
		s.Win.Want[w], s.Win.Alone[w] = false, false
		if h := sh.wins[w]; h != nil {
			h.Show()
			h.Focus()
			continue
		}
		var scr screen.WindowScreen
		switch w {
		case state.WinSettings:
			scr = sh.Set.Settings
		case state.WinViewer:
			scr = sh.Set.Viewer
		case state.WinCall:
			scr = sh.Set.Call
		case state.WinPlayground:
			scr = sh.Set.Playground
		case state.WinPeek:
			scr = sh.Set.PeekWindow
		case state.WinPip:
			scr = sh.Set.PipWindow
		}
		if scr == nil {
			continue
		}
		b := screen.NewWindow(s, w, scr, sh.Set.Theme, sh)
		cfg := scr.Config(s)
		win, err := op.OpenWindow(cfg, b)
		if err != nil {
			s.Toast([]byte(err.Error()), true)
			continue
		}
		sh.wins[w], sh.wbs[w] = win, b
		s.Win.Open[w] = true
		if alone || cfg.Panel != nil {
			// It opens at the app's next safe point; then it comes forward.
			// A panel opens hidden however it opens (the floating peek).
			sh.front[w] = true
			pending = true
		}
	}
	return pending
}

// viewerOver opens, moves and retires the media viewer over the main
// window: it opens there unless asked apart (Win.ViewerApart), only with the
// main window open, and a Detach moves it into a window of its own, which
// the window loop then opens.
func (sh *Shell) viewerOver(alone bool) {
	s, v := sh.S, sh.Set.ViewerInline
	w := state.WinViewer
	if nilSlot(v) {
		return
	}
	if sh.viewerIn {
		switch {
		case s.Win.Shut[w]:
			sh.retireViewerOver()
			sh.closed(w)
		case s.Win.ViewerApart:
			// to a window of its own, on what it shows
			sh.retireViewerOver()
			s.Win.Open[w], s.Win.Want[w] = false, true
		default:
			s.Win.Want[w] = false // asked again: the screen moves to it
		}
		return
	}
	if alone || !s.Win.Want[w] || s.Win.ViewerApart || sh.wins[w] != nil {
		return
	}
	s.Win.Want[w], s.Win.Alone[w] = false, false
	if err := v.Init(&sh.env); err != nil {
		s.Toast([]byte(err.Error()), true)
		return
	}
	sh.viewerIn, s.Win.Open[w] = true, true
	s.Touch()
}

// retireViewerOver ends the viewer over the main window.
func (sh *Shell) retireViewerOver() {
	if !sh.viewerIn {
		return
	}
	sh.viewerIn = false
	if c, ok := sh.Set.ViewerInline.(screen.WindowCloser); ok {
		c.Closed(&sh.env)
	}
	sh.S.Win.Shut[state.WinViewer] = false
}

// WindowClosed retires the window with id, which has closed whichever way
// (app.EvWindowClosed): a window of the screens' has its state cleared,
// its screen's Closed run and its image cache freed. It reports whether the
// window was one of them.
func (sh *Shell) WindowClosed(id uint32) bool {
	if id == 0 {
		return false
	}
	for w, h := range sh.wins {
		if h != nil && h.ID() == id {
			sh.closed(state.Window(w))
			return true
		}
	}
	return false
}

// mainClosed is the main window gone (⌘W, the close button, quitting): it
// no longer has the focus, and its image cache goes (Init makes another).
func (sh *Shell) mainClosed() {
	sh.closeAI()
	sh.placed = false // put back where it was when it opens again
	// Closing the window hides the locked chats again (LK-006;
	// zf:src/app.rs window_gone): the folder, its prompt and its chat.
	if sh.S.Dialog.Kind == state.DialogUnlockLockedChats {
		sh.S.CloseDialog()
	}
	for _, a := range sh.S.Accounts {
		a.CloseLockedFolder()
	}
	sh.S.Focused = false
	if sh.viewerIn {
		// the viewer over the main window goes with it
		sh.retireViewerOver()
		sh.closed(state.WinViewer)
	}
	sh.S.Touch()
	if sh.imgs != nil {
		sh.imgs.Close(0)
		sh.imgs = nil
	}
	sh.mainHandle.Store(nil) // App.Wake posts from here on
}

// closed ends window w, which has closed.
func (sh *Shell) closed(w state.Window) {
	s := sh.S
	if b := sh.wbs[w]; b != nil {
		b.Closed()
	}
	sh.wins[w], sh.wbs[w] = nil, nil
	s.Win.Open[w], s.Win.Want[w], s.Win.Shut[w] = false, false, false
	if w == state.WinViewer {
		s.Win.ViewerHasCard, s.Win.ViewerPlay, s.Win.ViewerAt = false, false, 0
		s.Win.ViewerFrom, s.Win.ViewerApart = [4]float32{}, false
	}
	s.Touch()
}

// WakeWindows gives every open secondary window a frame (the model
// changed under them).
func (sh *Shell) WakeWindows() {
	for _, w := range sh.wins {
		if w != nil {
			w.Wake()
		}
	}
}

// raiseMain brings the main window forward.
func (sh *Shell) raiseMain() {
	if sh.raise != nil {
		sh.raise()
		return
	}
	if sh.a != nil {
		if w := sh.a.Window(); w != nil {
			w.Show()
			w.Focus()
		}
	}
}

// escape is Escape's last resort, when no screen took it
// (zf:src/ui/keys.rs): close the account switcher, leave Calls, Starred,
// Archived or Locked for Chats, or close the open chat.
func (sh *Shell) escape(a *state.Account) {
	s, c := sh.S, sh.env.K.Context()
	if a == nil || s.Lock.Locked || c.ModalOpen() || c.TextFieldFocused() || !c.TakeKey(ui.KeyEscape, 0) {
		return
	}
	switch {
	case s.AccountMenu:
		s.AccountMenu = false
	case s.Page == state.PageAI && s.AIChat != 0 && !s.AIList:
		s.AIChat, s.AIList = 0, true
	case s.Page == state.PageAI:
		s.Page = state.PageChats
	case s.Panes.Pane != state.PaneNone:
		s.Panes.Pane = state.PaneNone
	case s.Page != state.PageChats || a.Mode != state.ListChats:
		s.Page = state.PageChats
		a.SetMode(state.ListChats)
	case a.Open != 0:
		a.OpenChat(0)
	default:
		return
	}
	s.Touch()
}
