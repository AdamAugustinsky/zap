// Package mapview is a location's map over the window (state.Panes.Map): the
// system's map of the spot at the window's size, which zooms in and out, opens
// in Maps, and follows a live location as its updates arrive. The location
// card opens it with a click on its map (ui/conversation/kinds).
//
// Entry point (the shell's slot, wired in cmd/zapfast/screens.go):
//
//	New() *Screen // screen.Overlay: Set.MapView
package mapview

import (
	"gonativeui/icon"
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/abi"
	"zapfast/i18n"
	"zapfast/model"
	"zapfast/ui/conversation/kinds"
	"zapfast/ui/screen"
)

// The span the map opens at (twice a card's: the window is larger), and how
// far it zooms: a few houses to a city.
const (
	spanStart = 1400
	spanMin   = 175
	spanMax   = 44800
)

// Screen is the map over the window.
type Screen struct {
	shown  bool    // a map showed last frame
	out    bool    // leaving: it fades, then closes
	opened uint32  // openings, which key its fade
	span   float32 // metres from top to bottom
	msg    abi.Message
	ic     struct{ minus, plus, open, close icon.ID }
}

var _ screen.Overlay = (*Screen)(nil)

// New returns the screen.
func New() *Screen { return &Screen{} }

// Init registers the toolbar's icons.
func (s *Screen) Init(e *screen.Env) error {
	pt := theme.MacWindow.Capsule.Glyph + 2
	s.ic.minus = e.K.AddIcon(icon.Lucide("minus").Size(pt))
	s.ic.plus = e.K.AddIcon(icon.Lucide("plus").Size(pt))
	s.ic.open = e.K.AddIcon(icon.Lucide("external-link").Size(pt))
	s.ic.close = e.K.AddIcon(icon.Lucide("x").Size(pt))
	return nil
}

// spot is what the map shows, from its message: false when the message or
// its chat is gone, or it holds no spot.
type spot struct {
	lat, lon float64
	title    string
	live     bool
}

func (s *Screen) spot(e *screen.Env) (sp spot, ok bool) {
	st := e.S
	mv := &st.Panes.Map
	a := st.Acct()
	if a == nil || mv.Msg.Len() == 0 {
		return sp, false
	}
	ch, ok := a.Model.Chats.Get(mv.Chat)
	if !ok {
		return sp, false
	}
	conv := a.Model.Conversation(ch.ID())
	if conv == nil {
		return sp, false
	}
	i := conv.Find(mv.Msg.At(0))
	if i < 0 || conv.Decode(i, &s.msg) != nil {
		return sp, false
	}
	switch c := &s.msg.Content; c.Tag {
	case abi.ContentTagLocation:
		sp.lat, sp.lon = c.Location.Latitude, c.Location.Longitude
		sp.title = i18n.T("Location")
		if c.Location.HasName && len(c.Location.Name) > 0 {
			sp.title = model.S(c.Location.Name)
		}
	case abi.ContentTagLiveLocation:
		sp.lat, sp.lon, sp.live = c.LiveLocation.Latitude, c.LiveLocation.Longitude, true
		sp.title = i18n.T("Live location")
	default:
		return sp, false
	}
	return sp, sp.lat != 0 || sp.lon != 0
}

// Build draws the map while one is asked for.
func (s *Screen) Build(e *screen.Env) {
	st := e.S
	if !st.Panes.Map.Open() {
		s.shown = false
		return
	}
	sp, ok := s.spot(e)
	if !ok || !st.Settings.ShowMaps {
		st.CloseMap()
		s.shown = false
		return
	}
	if !s.shown {
		s.shown, s.out, s.span = true, false, spanStart
		s.opened++
	}
	c, k := e.C(), e.K
	r := k.Theme()
	w, h := c.Size()
	W, H := float32(w), float32(h)

	goal, rate := float32(1), r.Enter(r.Motion.Standard)
	if s.out {
		goal, rate = 0, r.Exit(r.Motion.Standard)
	}
	t := c.AnimateValueFrom(ui.HashString(uint64(s.opened), "map in"), 0, goal, rate)
	if s.out && t < 0.02 {
		st.CloseMap()
		s.shown = false
		return
	}
	// A modal over all of the window, as the viewer over it: the window
	// under it is inert, the composer's native view hides under it.
	c.NextSize(ui.Pct(1), ui.Pct(1))
	c.NextRole(ui.RoleDialog)
	c.NextSemName(i18n.T("Map"))
	c.BeginOverlay(ui.HashString(0, "map view"), ui.OverlayModal, [4]float32{0, 0, W, H}, ui.PlaceCenter)
	defer c.EndOverlay()
	c.PushOpacity(min(t, 1))
	defer c.PopOpacity()

	c.NextBG(r.Colors[theme.Field] | 0xFF)
	theme.At(c, 0, 0, W, H)
	c.Push(c.Box(base.Floating|ui.DrawBackground, "map view"))
	s.keys(e)
	tbH := theme.Snap(r.Window.Toolbars[theme.ToolbarRex].Height)
	s.mapArea(e, sp, screen.Rect{X: 0, Y: tbH, W: W, H: H - tbH})
	s.toolbar(e, sp)
	c.Pop()
}

// mapArea draws the map in rect m, the spot's pin at its middle.
func (s *Screen) mapArea(e *screen.Env, sp spot, m screen.Rect) {
	c, k := e.C(), e.K
	w, h := theme.Snap(m.W), theme.Snap(m.H)
	theme.At(c, m.X, m.Y, w, h)
	c.NextRole(ui.RoleImage)
	c.NextSemName(i18n.T("Map"))
	c.Push(c.Box(base.Floating|ui.Clip, "map"))
	hd, ok, failed := kinds.MapPicture(e, sp.lat, sp.lon, s.span, w, h, e.S.Panes.Map.Msg.At(0))
	switch {
	case ok:
		c.NextPos(0, 0)
		k.NextSize(ui.Px(w), ui.Px(h))
		c.NextFlags(base.Floating)
		k.Image(1, hd, ui.FitFill, 0, "")
		pin(e, sp.live, w/2, h/2)
	case failed:
		// offline, or no maps here: Maps may still have it
		bw, bh := min(w, e.Pt(360)), e.Pt(72)
		c.NextPos((w-bw)/2, (h-bh)/2)
		c.NextSize(ui.Px(bw), ui.Px(bh))
		c.NextFlags(base.Floating)
		c.NextAxis(ui.AxisY)
		c.NextCross(ui.CrossCenter)
		c.NextGap(e.Pt(8))
		c.Push(c.Box(0, "no map"))
		rexui.Label(k.Kit, i18n.T("Could not load the map"), rexui.LabelOpts{Color: rexui.Of(theme.Label2)})
		if rexui.Link(k.Kit, i18n.T("Open in Maps"), rexui.LinkOpts{}).Clicked {
			kinds.OpenLink(e.S, e.Acct(), kinds.MapURL(sp.lat, sp.lon, []byte(sp.title)))
		}
		c.Pop()
	default:
		side := e.Pt(48)
		c.NextPos((w-side)/2, (h-side)/2)
		c.NextSize(ui.Px(side), ui.Px(side))
		c.NextFlags(base.Floating)
		c.Push(c.Box(0, "loading"))
		rexui.Spinner(k.Kit, i18n.T("Loading"), rexui.SpinnerOpts{})
		c.Pop()
	}
	c.Pop()
}

// pin marks the spot at x, y as the card does: a dot ringed in white, blue
// while a live location moves, red for a place.
func pin(e *screen.Env, live bool, x, y float32) {
	c, r := e.C(), e.K.Theme()
	col := r.Colors[theme.Red]
	if live {
		col = r.Colors[theme.Accent]
	}
	for i, d := range [...]struct {
		side float32
		col  uint32
	}{{e.Pt(22), 0xFFFFFFFF}, {e.Pt(14), col}} {
		theme.At(c, x-d.side/2, y-d.side/2, d.side, d.side)
		c.NextBG(d.col)
		c.NextRadius(d.side / 2)
		c.Box(base.Floating|ui.DrawBackground, [...]string{"pin ring", "pin"}[i])
	}
}

// toolbar is the map's header: its place, the zoom, Maps and the way out.
func (s *Screen) toolbar(e *screen.Env, sp spot) {
	k := e.K
	tb := rexui.BeginToolbar(k.Kit, "Map toolbar", rexui.ToolbarOpts{Style: theme.ToolbarRex, Title: sp.title})
	tb.Title()
	if tb.Item(s.ic.minus, i18n.T("Zoom out")).Clicked {
		s.zoom(e, 2)
	}
	if tb.Item(s.ic.plus, i18n.T("Zoom in")).Clicked {
		s.zoom(e, 0.5)
	}
	tb.Space(8)
	if tb.Item(s.ic.open, i18n.T("Open in Maps")).Clicked {
		kinds.OpenLink(e.S, e.Acct(), kinds.MapURL(sp.lat, sp.lon, []byte(sp.title)))
	}
	if tb.Item(s.ic.close, i18n.T("Close (Esc)")).Clicked {
		s.close(e)
	}
	tb.End()
}

// zoom multiplies the span by f, within its bounds.
func (s *Screen) zoom(e *screen.Env, f float32) {
	s.span = min(max(s.span*f, spanMin), spanMax)
	e.C().RequestFrame()
}

// keys: Escape closes, + and − zoom.
func (s *Screen) keys(e *screen.Env) {
	c := e.C()
	switch {
	case c.TakeKey(ui.KeyEscape, 0):
		s.close(e)
	case c.TakeKey('=', 0), c.TakeKey('+', 0), c.TakeKey('=', ui.ModShift):
		s.zoom(e, 0.5)
	case c.TakeKey('-', 0):
		s.zoom(e, 2)
	}
}

// close fades the map out; Build closes it once gone.
func (s *Screen) close(e *screen.Env) {
	s.out = true
	e.C().RequestFrame()
}
