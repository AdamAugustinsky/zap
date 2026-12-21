package dialogs

import (
	"math"
	"strconv"
	"strings"
	"time"

	"gonativeui/icon"
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/abi"
	"zapfast/i18n"
	"zapfast/internal/geoloc"
	"zapfast/internal/places"
	"zapfast/state"
	"zapfast/ui/conversation/kinds"
)

// The Send location sheet (zf:src/ui/locations.rs, redone round a map): the
// map opens where the computer is (internal/geoloc, once the person allows
// it), the field searches places by name (internal/places) or reads a map
// link or coordinates pasted (ParseSpot), a click on the map moves the pin
// there, and what is to go shows under the map before anything goes out.

const (
	pickMapPt    = 220   // the map's height
	pickMapMinPt = 120   // and in a short window
	pickSpan     = 700   // metres it shows top to bottom, as a card's map
	pickSpanMin  = 175   // zoomed in
	pickSpanMax  = 44800 // zoomed out
	searchSpanM  = 20000 // how far around the map's centre a search looks
	searchWait   = 400 * time.Millisecond
	pickResults  = 6 // the places listed under the map
	selNone      = 0
	selHere      = 1 // where the computer is
	selPlace     = 2 // a place found by name
	selPin       = 3 // a spot clicked on the map
	selTyped     = 4 // a link or coordinates pasted
)

// pickMapKey names the picker's map among the maps kept (kinds.MapPicture).
var pickMapKey = []byte("location picker map")

// The system's location and place search: fakes in tests
// (SetLocationServices).
var (
	locate       = geoloc.Request
	located      = geoloc.Current
	searchPlaces = places.Search
)

// location is the Send location sheet's state.
type location struct {
	text ui.TextBuffer

	asked     bool // where the computer is was asked for
	centred   bool // the map has a centre
	lat, lon  float64
	span      float32
	sel       int // what goes (sel*)
	name, adr string
	accuracy  float64

	edited   string // the field's text when it last changed
	editAt   int64  // and when (Input.Time)
	searched string // the text last searched
	results  []places.Place
	gen      int // the search on screen (a late answer to another is dropped)

	mapW float32 // the map's width last frame
	ic   struct{ plus, minus icon.ID }
}

// resetLocation readies the sheet: text is a spot refused before.
func (s *Screen) resetLocation(e *screenEnv, text []byte) {
	l := &s.loc
	ic := l.ic
	*l = location{text: l.text, span: pickSpan, ic: ic}
	l.text.SetBytes(text)
	if l.ic.plus == 0 {
		pt := theme.MacWindow.Capsule.Glyph
		l.ic.plus = e.K.AddIcon(icon.Lucide("plus").Size(pt))
		l.ic.minus = e.K.AddIcon(icon.Lucide("minus").Size(pt))
	}
}

// sendLocation is the sheet.
func (s *Screen) sendLocation(e *screenEnv, a *state.Account, dl *rexui.Dialog) {
	k, c, l := e.K, e.C(), &s.loc
	if !l.asked {
		l.asked = true
		locate(e.S.Wake)
	}
	fix, gst := located()
	if gst == geoloc.Ready && !l.centred {
		l.lat, l.lon, l.centred = fix.Lat, fix.Lon, true
		l.sel, l.accuracy = selHere, fix.Accuracy
	}

	f := rexui.TextField(k.Kit, i18n.T("Search for a place or paste a map link"), &l.text, i18n.T("Search for a place or paste a map link"), rexui.FieldOpts{})
	if s.age == 2 {
		c.SetFocus(f.Key)
	}
	typed := strings.TrimSpace(l.text.String())
	s.readField(e, typed)
	if typed != "" && IsShortLink(typed) {
		// A short link names its spot only on the server it redirects
		// through, which Zap does not ask: the full link is needed.
		para(k, i18n.T("Short links only open online. Paste the full map link or the coordinates."), rexui.TextCaption, secondary)
	}

	s.pickerMap(e, gst)
	s.chosen(e, gst, fix)
	s.results(e, typed)

	beginActions(e)
	dl.Action(i18n.T("Cancel"), rexui.ButtonDefault)
	ok := l.sel != selNone && l.centred
	k.BeginDisabled(!ok || !a.Model.Link.Connected())
	if dl.Action(i18n.T("Send"), rexui.ButtonPrimary) || (f.Submitted && ok && a.Model.Link.Connected() && l.sel == selTyped) {
		s.sendSpot(e, a)
		s.open = false
	}
	k.EndDisabled()
	endActions(e)
}

// readField takes what the field holds: a link or coordinates move the map
// there; words are searched once typing stops a moment.
func (s *Screen) readField(e *screenEnv, typed string) {
	c, l := e.C(), &s.loc
	now := c.Input().Time
	if typed != l.edited {
		l.edited, l.editAt = typed, now
		if sp, ok := ParseSpot(typed); ok {
			l.lat, l.lon, l.centred, l.span = sp.Latitude, sp.Longitude, true, pickSpan
			l.sel, l.name, l.adr = selTyped, "", ""
			l.results = nil
		}
	}
	if typed == "" || typed == l.searched || IsShortLink(typed) {
		return
	}
	if _, ok := ParseSpot(typed); ok {
		return
	}
	if left := l.editAt + int64(searchWait) - now; left > 0 {
		c.WakeIn(left)
		return
	}
	l.searched = typed
	l.gen++
	gen, wake := l.gen, e.S.Wake
	lat, lon := l.lat, l.lon
	searchPlaces(typed, lat, lon, searchSpanM, func(found []places.Place, err error) {
		if gen != l.gen { // the field changed since
			return
		}
		l.results = found
		wake()
	})
}

// pickerMap is the map with its pin, where a click moves the pin; before it
// has a centre, it says why.
func (s *Screen) pickerMap(e *screenEnv, gst geoloc.Status) {
	c, k, l := e.C(), e.K, &s.loc
	r := k.Theme()
	// as tall as the window leaves room for, the rest of the sheet first
	_, wh := c.Size()
	h := theme.Snap(min(e.Pt(pickMapPt), max(e.Pt(pickMapMinPt), float32(wh)-e.Pt(480))))
	k.Space(4) // apart from the field
	c.NextSize(ui.Pct(1), ui.Px(h))
	c.NextBG(r.Colors[theme.Fill2])
	c.NextRadius(e.Pt(8))
	c.NextRole(ui.RoleGroup)
	c.NextSemName(i18n.T("Map"))
	box := c.Box(ui.DrawBackground|ui.Clip, "location picker")
	c.Push(box)
	rect := c.RectOf(c.KeyOf(box))
	if w := rect[2] - rect[0]; w > 0 {
		l.mapW = w
	}
	w := l.mapW
	if !l.centred || w <= 0 {
		msg := i18n.T("Search for a place, or paste a map link or coordinates.")
		switch gst {
		case geoloc.Asking, geoloc.Idle:
			msg = i18n.T("Finding where you are…")
		case geoloc.Denied:
			msg = i18n.T("Zap may not use your location. Allow it in System Settings, Privacy & Security, Location Services, or search for a place.")
		}
		c.NextSize(ui.Pct(1), ui.Pct(1))
		c.NextAxis(ui.AxisY)
		c.NextJustify(ui.JustifyCenter)
		c.NextCross(ui.CrossCenter)
		c.NextPadding(e.Pt(24), 0, e.Pt(24), 0)
		c.Push(c.Box(0, "location picker note"))
		rexui.Label(k.Kit, msg, rexui.LabelOpts{Wrap: true, Color: secondary})
		c.Pop()
		c.Pop()
		return
	}
	if hd, ok, _ := kinds.MapPicture(e, l.lat, l.lon, l.span, w, h, pickMapKey); ok {
		c.NextPos(0, 0)
		k.NextSize(ui.Px(w), ui.Px(h))
		c.NextFlags(base.Floating)
		k.Image(1, hd, ui.FitFill, e.Pt(8), "")
	}
	// a click moves the pin, and the map with it, there
	c.NextPos(0, 0)
	c.NextSize(ui.Px(w), ui.Px(h))
	c.NextFlags(base.Floating)
	c.NextCursor(ui.CursorPointer)
	c.NextRole(ui.RoleButton)
	c.NextSemName(i18n.T("Put the pin here"))
	hit := c.Box(ui.Clickable|ui.Hoverable, "location picker click")
	if sig := c.Signal(hit); sig.Clicked {
		in := c.Input()
		l.movePin(in.MouseX-rect[0]-w/2, in.MouseY-rect[1]-h/2, h)
	}
	pinAt(e, l.sel == selHere, w/2, h/2)
	// zoom, on a chip of its own in the map's corner, readable over any map
	pad := e.Pt(8)
	c.NextAnchor(ui.AnchorBottomRight, pad, pad)
	c.NextSize(ui.Children(1), ui.Children(1))
	c.NextAxis(ui.AxisX)
	c.NextBG(r.Colors[theme.Raised] | 0xFF)
	c.NextRadius(e.Pt(8))
	c.Push(c.Box(ui.DrawBackground, "picker zoom"))
	for _, z := range [...]struct {
		ic   icon.ID
		name string
		f    float32
	}{{l.ic.minus, i18n.T("Zoom out"), 2}, {l.ic.plus, i18n.T("Zoom in"), 0.5}} {
		if rexui.IconButton(k.Kit, z.ic, z.name, rexui.IconButtonOpts{Size: theme.SizeSmall}).Clicked {
			l.span = min(max(l.span*z.f, pickSpanMin), pickSpanMax)
		}
	}
	c.Pop()
	c.Pop()
}

// movePin moves the pin dx, dy pixels from the middle of a map h pixels
// tall (which shows l.span metres top to bottom).
func (l *location) movePin(dx, dy, h float32) {
	const metresPerDegree = 111_320
	perPx := float64(l.span) / float64(h)
	l.lat -= float64(dy) * perPx / metresPerDegree
	l.lon += float64(dx) * perPx / (metresPerDegree * max(math.Cos(l.lat*math.Pi/180), 0.01))
	l.lat = min(max(l.lat, -85), 85)
	l.lon = math.Remainder(l.lon, 360)
	l.sel, l.name, l.adr = selPin, "", ""
}

// pinAt marks the spot at x, y as the location cards do: blue where the
// computer is, red elsewhere.
func pinAt(e *screenEnv, here bool, x, y float32) {
	c, r := e.C(), e.K.Theme()
	col := r.Colors[theme.Red]
	if here {
		col = r.Colors[theme.Accent]
	}
	for i, d := range [...]struct {
		side float32
		col  uint32
	}{{e.Pt(20), 0xFFFFFFFF}, {e.Pt(12), col}} {
		c.NextPos(x-d.side/2, y-d.side/2)
		c.NextSize(ui.Px(d.side), ui.Px(d.side))
		c.NextFlags(base.Floating)
		c.NextBG(d.col)
		c.NextRadius(d.side / 2)
		c.Box(ui.DrawBackground, [...]string{"picker pin ring", "picker pin"}[i])
	}
}

// chosen says what will go, and offers where the computer is when
// something else is chosen.
func (s *Screen) chosen(e *screenEnv, gst geoloc.Status, fix geoloc.Fix) {
	k, l := e.K, &s.loc
	if !l.centred || l.sel == selNone {
		return
	}
	title, detail := l.name, l.adr
	coords := strconv.FormatFloat(l.lat, 'f', 5, 64) + ", " + strconv.FormatFloat(l.lon, 'f', 5, 64)
	switch l.sel {
	case selHere:
		title = i18n.T("Your location")
		detail = coords
		if l.accuracy > 0 {
			detail = strings.Replace(i18n.T("Accurate to {metres} m"), "{metres}", strconv.Itoa(int(math.Round(l.accuracy))), 1)
		}
	case selPin:
		title, detail = i18n.T("Dropped pin"), coords
	case selTyped:
		title, detail = i18n.T("Location"), coords
	}
	if detail == "" {
		detail = coords
	}
	rexui.Label(k.Kit, title, rexui.LabelOpts{Style: rexui.TextHeadline})
	rexui.Label(k.Kit, detail, rexui.LabelOpts{Style: rexui.TextCaption, Color: secondary, Wrap: true})
	c := e.C()
	c.NextAxis(ui.AxisX)
	c.NextGap(e.Pt(16))
	c.Push(c.Box(0, "location chosen links"))
	if rexui.Link(k.Kit, i18n.T("Open in Maps"), rexui.LinkOpts{Style: rexui.TextCallout}).Clicked {
		var name []byte
		if l.sel == selPlace {
			name = []byte(l.name)
		}
		openURL(e.S, kinds.MapURL(l.lat, l.lon, name))
	}
	if gst == geoloc.Ready && l.sel != selHere {
		if rexui.Link(k.Kit, i18n.T("Use your location"), rexui.LinkOpts{Style: rexui.TextCallout}).Clicked {
			l.lat, l.lon, l.span, l.accuracy = fix.Lat, fix.Lon, pickSpan, fix.Accuracy
			l.sel, l.name, l.adr = selHere, "", ""
		}
	}
	c.Pop()
}

// results lists the places the search found; one chosen moves the map there.
func (s *Screen) results(e *screenEnv, typed string) {
	c, k, l := e.C(), e.K, &s.loc
	if typed == "" || len(l.results) == 0 {
		if typed != "" && typed == l.searched && l.results != nil && len(l.results) == 0 {
			para(k, i18n.T("No places found."), rexui.TextCaption, secondary)
		}
		return
	}
	for i, p := range l.results[:min(len(l.results), pickResults)] {
		name := c.Fmt().Str(p.Name).Str("###place").Int(i).String()
		pr := k.PressState(name, base.HoverOn)
		c.NextAxis(ui.AxisY)
		c.NextPadding(e.Pt(8), e.Pt(4), e.Pt(8), e.Pt(4))
		c.NextRadius(e.Pt(6))
		if pr.Hot > 0.01 {
			c.NextBG(theme.WithAlpha(k.Theme().Colors[theme.Label], 0.06*pr.Hot))
		}
		k.BeginPress(&pr, ui.RoleButton, ui.Pct(1), ui.Children(1), ui.DrawBackground, nil)
		rexui.Label(k.Kit, p.Name, rexui.LabelOpts{})
		if p.Address != "" {
			rexui.Label(k.Kit, p.Address, rexui.LabelOpts{Style: rexui.TextCaption, Color: secondary})
		}
		if k.EndPress(&pr).Clicked {
			l.lat, l.lon, l.centred, l.span = p.Lat, p.Lon, true, pickSpan
			l.sel, l.name, l.adr = selPlace, p.Name, p.Address
		}
	}
}

func (s *Screen) sendSpot(e *screenEnv, a *state.Account) {
	l := &s.loc
	chat, ok := a.Model.Chats.Get(e.S.Dialog.Chat)
	if !ok {
		return
	}
	cmd := a.Cmd(abi.CommandTagSendLocation)
	sl := &cmd.SendLocation
	sl.Chat, sl.Latitude, sl.Longitude = chat.ID(), l.lat, l.lon
	if l.sel == selPlace && l.name != "" {
		sl.Name, sl.HasName = []byte(l.name), true
		if l.adr != "" {
			sl.Address, sl.HasAddress = []byte(l.adr), true
		}
	}
	if r := &e.S.Panes.Reply; r.Len() > 0 {
		sl.Quoting, sl.HasQuoting = abi.ReplyTarget{ID: r.At(0)}, true
	}
	a.Send(cmd)
}
