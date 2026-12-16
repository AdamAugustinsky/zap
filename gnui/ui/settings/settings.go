package settings

import (
	"bytes"
	"sync/atomic"

	"gonativeui/app"
	"gonativeui/icon"
	"gonativeui/platform"
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/format"
	"zapfast/i18n"
	"zapfast/state"
	ztheme "zapfast/theme"
	"zapfast/ui/screen"
)

// Layout, in points (zf:src/ui/settings.rs COLUMN_WIDTH, SIDE_MARGIN).
const (
	columnPt = 640 // widest the settings column grows
	sidePt   = 32  // least space beside the column
	padPt    = 10  // a row's side padding (rexui.CardLook.RowPadX) // grid:ok mirrors rexui's RowPadX, which this must match
)

// Screen is the settings window.
type Screen struct {
	env       *screen.Env
	win       atomic.Pointer[app.Win]
	titleLoc  i18n.Locale // the language the window's title is in
	listening bool

	scroll        base.ScrollState
	sections      rexui.SidebarState
	sectionItems  [numSections + 1]rexui.SidebarItem
	sectionGlyphs [numSections + 1]rexui.Glyph
	resetScroll   bool

	// The search: the field's buffer, what it was folded for, and the line
	// shown when nothing matches.
	query     ui.TextBuffer
	searchKey ui.Key
	needle    []byte
	needleRev uint32
	noMatch   string

	tx    textCache
	icons struct{ plus, minus, play, pencil icon.ID }

	// The text fields that are not the search; the locked chats code is
	// masked.
	proxy, giphy ui.TextBuffer
	chatLock     ui.TextBuffer
	search       struct { // the search hint, measured
		loc   i18n.Locale
		scale float32
		hint  float32 // its width in points
	}
	acctBtn struct { // the account buttons, for laying them out
		key     ui.Key
		w       float32 // their width in a row, last frame's
		stacked bool
	}
	proxyEditing  bool
	seeded        bool
	profile       profile
	lock          lockForm
	chatLockReady atomic.Bool // a verifier waits in async
	chatLockSeq   uint64      // the last request for a verifier: the only one whose result is stored

	acct   map[*state.Account]*acctInfo
	files  files
	themes themeList
	sounds [2]soundOpts
	up     *Updates
	async  async
	login  loginState

	privOpts        []string
	updKey          ui.Key
	scrollToUpdates bool

	innerPx float32 // the width inside a row's padding
	built   bool
}

var _ screen.WindowScreen = (*Screen)(nil)

// New returns the window's screen.
func New() *Screen {
	s := &Screen{acct: map[*state.Account]*acctInfo{}, up: NewUpdates()}
	s.up.SetWake(s.wake)
	s.up.tick = s.applyChatLock
	return s
}

// Updates is the updater, for the main window's "ZapFast X is available"
// banner and the daily check (TODO(shell): the banner and the schedule).
func (s *Screen) Updates() *Updates { return s.up }

// quitApp quits the app through its normal path (⌘Q's: the quit policy, then
// the OnQuit hooks and the settings' last write), as app.App.RequestQuit
// does, without keeping a window's App for it; tests replace it.
var quitApp = func() { platform.RequestQuit(platform.QuitApp) }

// Config is the window's configuration.
func (s *Screen) Config(st *state.State) app.WindowConfig {
	cfg := app.WindowConfig{Title: i18n.T("Settings"), Width: 760, Height: 640, MinWidth: 480, MinHeight: 360, Materials: true}
	cfg.Titlebar, cfg.TrafficLights = rexui.TitlebarFor(toolbarStyle)
	return cfg
}

const toolbarStyle = theme.ToolbarUnified

// setWindowTitle titles a window; tests replace it.
var setWindowTitle = (*app.Win).SetTitle

// retitle gives the window the title in the language set since it was opened
// (the title bar, the Window menu and Mission Control keep the old one
// otherwise).
func (s *Screen) retitle() {
	loc := i18n.Current()
	if loc == s.titleLoc {
		return
	}
	s.titleLoc = loc
	if w := s.win.Load(); w != nil {
		setWindowTitle(w, i18n.T("Settings"))
	}
}

// Init readies the screen for its window.
func (s *Screen) Init(e *screen.Env) error {
	s.env = e
	s.win.Store(e.A.Window())
	s.titleLoc = i18n.Current()
	pt := theme.MacWindow.Capsule.Glyph
	s.icons.plus = e.K.AddIcon(icon.Lucide("plus").Size(pt))
	s.icons.minus = e.K.AddIcon(icon.Lucide("minus").Size(pt))
	s.icons.play = e.K.AddIcon(icon.Lucide("play").Filled().Size(pt))
	s.icons.pencil = e.K.AddIcon(icon.Lucide("pencil").Size(pt))
	for i, name := range [numSections + 1]string{
		0: "layout-grid", secAppearance + 1: "palette", secChats + 1: "message-circle",
		secNotifications + 1: "bell", secPrivacy + 1: "shield",
		secSystem + 1: "settings", secUpdates + 1: "download", secAccount + 1: "user",
		secFiles + 1: "folder", secAbout + 1: "info",
	} {
		s.sectionGlyphs[i] = rexui.Sym(e.K.AddIcon(ztheme.SidebarIcon(name)))
	}
	s.sections.Sel = 1          // All settings
	for _, in := range s.acct { // the window measures the cache each time it opens
		in.storageAsked = false
	}
	if !s.lock.busy {
		s.lock.reset()
	}
	s.chatLock.Wipe() // the code is stored; the field opens empty
	s.profile.editing = false
	if !s.listening {
		s.listening = true
		s.listen(e)
	}
	s.themes.scan(s.wake)
	s.up.attach(e.S)
	s.up.SetQuit(func() { quitApp() })
	return nil
}

// changed notes that a setting changed: the state's observers (the theme,
// the shell) see its generation, and the state saves the settings soon.
func (s *Screen) changed(e *screen.Env) {
	e.S.SettingsChanged()
	if a := e.Acct(); a != nil {
		a.SettingsChanged()
	}
}

// wake asks for a frame of this window from any goroutine. The window's
// handle is taken on the main thread (App.Window makes it lazily).
func (s *Screen) wake() {
	if w := s.win.Load(); w != nil {
		w.Wake()
	}
}

// Build builds the whole window.
func (s *Screen) Build(e *screen.Env) {
	s.env = e
	c := e.C()
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	W, H := float32(w), float32(h)
	r := e.K.Theme()
	s.refresh(e)
	s.poll(e)
	s.up.CheckIfDue(&e.S.Settings)
	if a := e.Acct(); a != nil {
		s.ask(e, a)
	}
	e.Begin(screen.Rect{W: W, H: H}, "Settings")
	theme.At(c, 0, 0, W, H)
	c.Push(c.Box(base.Floating, "window"))
	var side float32
	if W >= e.Pt(656) {
		side = e.Pt(168)
	}
	tbH := theme.Snap(r.Window.Toolbars[toolbarStyle].Height)
	k := e.K.Kit
	k.NextGap(0)
	k.BeginContainer(ui.AxisX, ui.CrossStart, "settings panes", ui.Px(W), ui.Px(H), 0)
	filter := secID(numSections) // compact windows keep the whole form
	if side > 0 {
		filter = s.categories(e, side, H, tbH)
		W -= side
	}
	// Keep the sidebar clear for its native material. The opaque form
	// background belongs to the scroll view's parent, behind its controls.
	c.NextBG(r.Colors[theme.ControlBackground])
	k.BeginContainer(ui.AxisY, ui.CrossStart, "form pane", ui.Px(W), ui.Px(H), ui.DrawBackground)
	s.mainPage(e, W, H, tbH, filter)
	k.EndContainer()
	k.EndContainer()
	s.toolbar(e, side)
	c.Pop()
	e.End()
	s.keys(e)
	s.built = true
}

// Closed runs once after the window has closed (screen.WindowCloser): what
// was typed in a password field goes with it. The framework gives secure
// event input back by itself.
func (s *Screen) Closed(e *screen.Env) {
	s.lock.clearFields()
	s.chatLock.Wipe()
	s.win.Store(nil)
}

// refresh readies what depends on the language and the search.
func (s *Screen) refresh(e *screen.Env) {
	s.tx.ensure(i18n.Current())
	s.retitle()
	if !s.seeded {
		s.seeded = true
		s.proxy.SetBytes(e.S.Settings.Proxy)
		s.giphy.SetBytes(e.S.Settings.GiphyKey)
	}
	if e.S.Req.FindSettings {
		e.S.Req.FindSettings = false
		e.C().SetFocus(s.searchKey)
	}
	if rev := s.query.Rev(); rev != s.needleRev || (s.needle == nil && s.query.Len() > 0) {
		s.needleRev = rev
		s.resetScroll = true
		s.sections.Sel = 1
		s.needle = format.AppendFold(s.needle[:0], trim(s.query.String()))
		s.noMatch = ""
		if len(s.needle) > 0 {
			s.sections.Sel = 0 // a search across categories, so All can restore the unfiltered form
			s.noMatch = i18n.Format(i18n.T("No settings match “{query}”."), "{query}", trim(s.query.String()))
		}
	}
}

func trim(q string) string {
	i, j := 0, len(q)
	for i < j && (q[i] == ' ' || q[i] == '\t' || q[i] == '\n') {
		i++
	}
	for j > i && (q[j-1] == ' ' || q[j-1] == '\t' || q[j-1] == '\n') {
		j--
	}
	return q[i:j]
}

// keys takes Escape: it clears the search first, then closes the window
// (SE-001, SE-003).
func (s *Screen) keys(e *screen.Env) {
	c := e.C()
	if c.ModalOpen() || c.TextFieldFocused() || !c.TakeKey(ui.KeyEscape, 0) {
		return
	}
	switch {
	case s.query.Len() > 0:
		s.query.Reset()
	default:
		e.S.CloseWindow(state.WinSettings)
	}
}

// toolbar is the window's band: the title and the search field.
func (s *Screen) toolbar(e *screen.Env, side float32) {
	k := e.K.Kit
	title := i18n.T("Settings")
	tb := rexui.BeginToolbar(k, "Toolbar", rexui.ToolbarOpts{Style: toolbarStyle, Title: title, ContentEdge: true,
		Traffic: traffic, Panes: [2]float32{side, 0}})
	if side > 0 {
		tb.NextPane()
	}
	tb.Title()
	tb.Flexible()
	was := s.query.Len()
	fs := tb.Search(i18n.T("Search settings"), &s.query, i18n.T("Search settings"), s.searchWidth(e))
	s.searchKey = fs.Key
	if fs.Cancelled && was == 0 { // Escape in an empty search field: step back out
		e.S.CloseWindow(state.WinSettings)
	}
	tb.End()
}

// searchWidth is the search field's width in points: 200, or what its hint
// needs in a language where that is longer (upstream's field takes the whole
// column), up to what the toolbar has left beside the traffic lights and the
// title. The hint's width is measured once per language and scale.
func (s *Screen) searchWidth(e *screen.Env) float32 {
	k := e.K.Kit
	loc, scale := i18n.Current(), k.Scale()
	if s.search.loc != loc || s.search.scale != scale || s.search.hint == 0 {
		s.search.loc, s.search.scale = loc, scale
		s.search.hint = k.TextWidth(k.Theme().Styles[theme.StyleBody].Font, i18n.T("Search settings")) / scale
	}
	w, _ := e.C().Size()
	room := float32(w)/scale - 240
	return min(max(200, s.search.hint+56), max(room, 120))
}

// traffic draws the traffic lights (offscreen renders; tests set it).
var traffic bool

// categories keeps the full form one click away and lets a desktop window
// show a single section. The toolbar search always searches across sections.
func (s *Screen) categories(e *screen.Env, width, height, top float32) secID {
	items := s.sectionItems[:0]
	items = append(items, rexui.SidebarItem{ID: 1, Title: i18n.T("All"), Glyph: s.sectionGlyphs[0]})
	for sec := secID(0); sec < numSections; sec++ {
		if sec == secAccount && e.Acct() == nil {
			if s.sections.Sel == uint32(secAccount)+2 {
				s.sections.Sel = 1
			}
			continue
		}
		items = append(items, rexui.SidebarItem{ID: uint32(sec) + 2, Title: s.tx.sec[sec], Glyph: s.sectionGlyphs[sec+1]})
	}
	if s.scrollToUpdates && s.sections.Sel != 1 {
		// Opening Updates from a single category shows the section at its top.
		// Its old scroll position belongs to the previously selected category.
		s.scrollToUpdates = false
		s.resetScroll = true
		s.sections.Sel = uint32(secUpdates) + 2
		s.query.Reset()
		s.needle = s.needle[:0]
		s.needleRev = s.query.Rev()
	}
	k := e.K.Kit
	k.NextSize(ui.Px(width), ui.Px(height))
	materials := k.Materials
	k.Materials = materials && e.S.Settings.Transparency && len(e.S.Settings.CustomTheme) == 0
	choice := rexui.Sidebar(k, i18n.T("Settings"), &s.sections, items, rexui.SidebarOpts{Top: top, Pad: 12})
	k.Materials = materials
	if choice.Changed {
		if s.query.Len() > 0 {
			s.query.Reset()
			s.needle = s.needle[:0]
			s.needleRev = s.query.Rev()
		}
		s.resetScroll = true
	}
	if s.sections.Sel > 1 {
		return secID(s.sections.Sel - 2)
	}
	return numSections
}

// mainPage is the settings: sections of rows in a scroll view that runs
// under the band.
func (s *Screen) mainPage(e *screen.Env, W, H, tbH float32, filter secID) {
	k := e.K.Kit
	c := e.C()
	k.NextSize(ui.Px(W), ui.Px(H))
	k.NextScrollInset(tbH)
	v := k.BeginScroll(i18n.T("Settings"), &s.scroll, base.ScrollVertical)
	if s.resetScroll {
		c.SetScroll(v.Inner, 0, 0)
		s.resetScroll = false
	}
	if s.scrollToUpdates && s.updKey != 0 { // About's "Update to X": the update block
		s.scrollToUpdates = false
		tr, ir := c.RectOf(s.updKey), c.Rect(v.Inner)
		_, sy := c.Scroll(v.Inner)
		c.SetScroll(v.Inner, 0, float64(max(tr[1]-ir[1]+float32(sy)-e.Pt(12), 0)))
	}
	// the width the scroll view gives its content (legacy scroll bars take
	// some), as laid out last frame
	avail := W
	if ir := c.Rect(v.Inner); ir[2]-ir[0] > 0 {
		avail = min(avail, ir[2]-ir[0])
	}
	inset := min(e.Pt(sidePt), max(e.Pt(16), (avail-e.Pt(columnPt))/2))
	colW := min(avail-2*inset, e.Pt(columnPt))
	side := theme.Snap(max((avail-colW)/2, 0))
	s.innerPx = max(colW-2*e.Pt(padPt), 0)
	c.NextSize(ui.Pct(1), ui.Children(1))
	c.NextPadding(side, e.Pt(20), side, e.Pt(24))
	c.NextAxis(ui.AxisY)
	c.Push(c.BoxKeyed(0, ui.HashString(0, "form"), nil))
	f := rexui.BeginForm(k, i18n.T("Settings"), rexui.FormOpts{})
	found := false
	for sec := secID(0); sec < numSections; sec++ {
		if (filter == numSections || filter == sec) && s.section(e, &f, sec) {
			found = true
		}
	}
	rexui.EndForm(k, &f)
	if !found {
		c.NextSize(ui.Pct(1), ui.Children(1))
		c.NextPadding(0, e.Pt(24), 0, 0)
		c.Push(c.BoxKeyed(0, ui.HashString(0, "nomatch"), nil))
		rexui.Label(k, s.noMatch, rexui.LabelOpts{Color: rexui.Of(theme.Label2), Wrap: true})
		c.Pop()
	}
	c.Pop()
	k.CloseScrollContent(&v)
	rexui.ScrollBars(k, &v)
	k.CloseScroll(&v)
}

// section builds one section if the search leaves a row in it.
func (s *Screen) section(e *screen.Env, f *rexui.Form, sec secID) bool {
	secMatch := len(s.needle) == 0 || bytes.Contains(s.tx.secFold[sec], s.needle)
	n := 0
	for i := range rowDefs {
		if d := &rowDefs[i]; d.sec == sec && s.exists(e, d) && s.shows(d, secMatch) {
			n++
		}
	}
	if n == 0 {
		return false
	}
	k := e.K.Kit
	f.Section(k, s.tx.sec[sec])
	n, nForm := 0, 0
	for i := range rowDefs {
		if d := &rowDefs[i]; d.sec == sec && s.exists(e, d) && s.shows(d, secMatch) {
			s.row(e, f, d, n, &nForm)
			n++
		}
	}
	footer := ""
	if sec == secUpdates && !s.up.releaseFeed {
		footer = s.tx.feedNote // a test feed, or none
	}
	f.EndSection(k, footer)
	return true
}

// shows reports whether the search leaves the row.
func (s *Screen) shows(d *rowDef, secMatch bool) bool {
	return len(s.needle) == 0 || secMatch || d.always || bytes.Contains(s.tx.fold[d.id], s.needle)
}
