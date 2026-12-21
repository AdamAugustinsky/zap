package viewer

import (
	"strconv"
	"time"

	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/format"
	"zapfast/i18n"
	"zapfast/state"
	"zapfast/ui/screen"
)

// The gallery is the chat's media beside the picture (Settings.ViewerGallery),
// as Photos lays out its library: a grid of the pictures and clips in the
// order they were sent, in groups by day, month or year (Settings.ViewerGroup,
// chosen at its top). It replaces the strip along the bottom while it shows,
// and shows only in a window wide enough for both (galleryMinPt).
const (
	galleryMinPt  = 900 // the narrowest window that shows it: under it, the strip
	galleryMinW   = 320 // its width, about 30 % of the window between these
	galleryMaxW   = 380
	galleryPadPt  = 12
	galleryGapPt  = 4
	galleryTilePt = 84 // a tile's least side: its columns are as many as fit (3 to 5)
	galleryHeadPt = 32 // a group's heading
)

// paging is the album's ends as the gallery pages them (askMore): the page
// asked for, to the older (-1) or newer (+1) side, and the sides with no more.
type paging struct {
	asked          int
	oldest, newest bool
}

// galleryState is what the gallery keeps from frame to frame.
type galleryState struct {
	rows    []galRow
	centred bool    // the item on screen was brought into view
	shownAt current // and which one it was
	// anchor holds the gallery still when pages arrive above: the first row
	// in view, by its first item, and where it was.
	anchor  current
	anchorY float32
}

// galRow is a heading or a row of tiles, album[from:to], at y in the grid.
type galRow struct {
	head     bool
	label    string
	from, to int
	y, h     float32
}

// galleryFits reports whether a window w pixels wide has room for the
// gallery beside the picture.
func galleryFits(e *screen.Env, w float32) bool { return w >= e.Pt(galleryMinPt) }

// galleryShown reports whether the gallery shows in a window w pixels wide.
func (s *Screen) galleryShown(e *screen.Env, w float32) bool {
	return e.S.Settings.ViewerGallery && galleryFits(e, w)
}

// galleryWidth is the gallery's width in a window w pixels wide.
func galleryWidth(e *screen.Env, w float32) float32 {
	return theme.Snap(min(max(w*0.3, e.Pt(galleryMinW)), e.Pt(galleryMaxW)))
}

// toggleGallery shows or hides the gallery, for every viewer from now on.
func (s *Screen) toggleGallery(e *screen.Env) {
	st := e.S
	st.Settings.ViewerGallery = !st.Settings.ViewerGallery
	st.SettingsChanged()
	s.gal.centred = false
	e.C().RequestFrame()
}

// groupChoices are the segments over the gallery, as Settings.ViewerGroup
// values in their order.
var groupChoices = [...]state.GalleryGroup{state.GroupDay, state.GroupMonth, state.GroupYear}

// gallery draws the gallery in r.
func (s *Screen) gallery(e *screen.Env, r screen.Rect) {
	c, k := e.C(), e.K
	th := k.Theme()
	st := e.S
	pad, gap := e.Pt(galleryPadPt), e.Pt(galleryGapPt)

	c.NextBG(th.Colors[theme.TextBackground])
	theme.At(c, r.X, r.Y, r.W, r.H)
	c.NextAxis(ui.AxisY)
	c.NextPadding(0, pad, 0, 0)
	c.NextGap(pad)
	c.NextRole(ui.RoleGroup)
	c.NextSemName(i18n.T("Gallery"))
	c.Push(c.Box(base.Floating|ui.DrawBackground|ui.Clip, "gallery"))
	// the hairline that parts it from the picture
	theme.At(c, 0, 0, 1, r.H)
	c.NextBG(th.Colors[theme.Separator])
	c.Box(base.Floating|ui.DrawBackground, "gallery edge")

	// Day, Month, Year
	sel := 1
	for i, g := range groupChoices {
		if g == st.Settings.ViewerGroup {
			sel = i
		}
	}
	c.NextSize(ui.Pct(1), ui.Children(1))
	c.NextPadding(pad, 0, pad, 0)
	c.NextAxis(ui.AxisX)
	c.NextJustify(ui.JustifyCenter)
	c.Push(c.Box(0, "gallery groups"))
	labels := []string{i18n.T("Day"), i18n.T("Month"), i18n.T("Year")}
	if rexui.SegmentedControl(k.Kit, i18n.T("Group the gallery by"), &sel, labels, rexui.SegmentedOpts{Size: theme.SizeSmall}).Changed {
		st.Settings.ViewerGroup = groupChoices[sel]
		st.SettingsChanged()
		s.gal.centred = false
	}
	c.Pop()

	inner := r.W - 2*pad
	cols := min(max(int((inner+gap)/(e.Pt(galleryTilePt)+gap)), 3), 5)
	side := theme.Snap((inner - float32(cols-1)*gap) / float32(cols))
	s.layoutGallery(st, cols, side, gap, e.Pt(galleryHeadPt))
	rows := s.gal.rows
	total := float32(0)
	if n := len(rows); n > 0 {
		total = rows[n-1].y + rows[n-1].h
	}

	c.NextSize(ui.Pct(1), ui.Grow(1))
	c.NextPadding(pad, 0, pad, pad)
	c.NextRole(ui.RoleList)
	c.NextSemName(i18n.T("Photos and videos"))
	// it clips what scrolls past it: a grid scrolled to the item on screen
	// would otherwise show over the segments, and take their clicks
	scroller := c.Box(ui.ScrollY|ui.Clip|ui.Hoverable, "gallery grid")
	c.Push(scroller)
	_, sy := c.Scroll(scroller)
	view := c.RectOf(c.KeyOf(scroller))
	viewH := max(view[3]-view[1], 1)
	top, bottom := float32(sy)-viewH, float32(sy)+2*viewH
	first, last := 0, len(rows)-1
	for first < len(rows) && rows[first].y+rows[first].h < top {
		first++
	}
	for last > first && rows[last].y > bottom {
		last--
	}
	if first > 0 && first < len(rows) {
		c.NextSize(ui.Px(inner), ui.Px(rows[first].y))
		c.Box(0, "gallery before")
	}
	pos := s.position()
	for ri := first; ri <= last && ri < len(rows); ri++ {
		row := &rows[ri]
		if row.head {
			c.NextSize(ui.Px(inner), ui.Px(row.h))
			c.NextAxis(ui.AxisX)
			c.NextCross(ui.CrossEnd)
			c.NextPadding(0, 0, 0, e.Pt(8))
			c.Push(c.BoxKeyed(0, ui.HashString(uint64(ri), "gallery head"), nil))
			rexui.Label(k.Kit, row.label, rexui.LabelOpts{Style: rexui.TextHeadline})
			c.Pop()
			continue
		}
		c.NextSize(ui.Px(inner), ui.Px(row.h))
		c.NextAxis(ui.AxisX)
		c.NextGap(gap)
		c.Push(c.BoxKeyed(0, ui.HashString(uint64(ri), "gallery row"), nil))
		for i := row.from; i < row.to; i++ {
			s.tile(e, &s.album[i], i, i == pos, side)
		}
		c.Pop()
	}
	if last+1 < len(rows) {
		c.NextSize(ui.Px(inner), ui.Px(total-rows[last+1].y))
		c.Box(0, "gallery after")
	}
	c.Pop()

	// pages arrived above: the rows in view stay where they were
	if y, ok := s.rowOf(s.gal.anchor); ok && y != s.gal.anchorY && len(s.gal.anchor.id) > 0 {
		sy += float64(y - s.gal.anchorY)
		c.SetScroll(scroller, 0, max(sy, 0))
	}
	// the item on screen in view, once it changes
	if moved := !s.gal.centred || !s.gal.shownAt.is(s.cur); moved && pos >= 0 {
		if y, h, ok := s.tileRow(pos); ok && (y < float32(sy) || y+h > float32(sy)+viewH || !s.gal.centred) {
			sy = float64(max(y-(viewH-h)/2, 0))
			c.SetScroll(scroller, 0, sy)
		}
		s.gal.shownAt.set(s.cur)
		s.gal.centred = true
	}
	// the first row in view anchors the next frame
	s.gal.anchor = current{id: s.gal.anchor.id[:0]}
	for ri := range rows {
		if row := &rows[ri]; !row.head && row.y+row.h > float32(sy) {
			it := &s.album[row.from]
			s.gal.anchor = current{id: append(s.gal.anchor.id[:0], it.id...), card: it.card, hasCard: it.hasCard}
			s.gal.anchorY = row.y
			break
		}
	}
	s.askMore(e, float32(sy), viewH, total)
	c.Pop()
}

// layoutGallery lays the album out in rows of cols tiles of side, in
// groups with a heading each.
func (s *Screen) layoutGallery(st *state.State, cols int, side, gap, headH float32) {
	rows := s.gal.rows[:0]
	l, now := i18n.Current(), time.Now()
	y := float32(0)
	key, group := -1, st.Settings.ViewerGroup
	for i := 0; i < len(s.album); {
		t := time.Unix(s.album[i].ts, 0).In(now.Location())
		if k := groupKey(t, group); k != key || i == 0 {
			key = k
			rows = append(rows, galRow{head: true, label: groupLabel(l, t, now, group), y: y, h: headH})
			y += headH
		}
		to := i + 1
		for to < len(s.album) && to-i < cols && groupKey(time.Unix(s.album[to].ts, 0).In(now.Location()), group) == key {
			to++
		}
		// a row of tiles holds the gap under it
		rows = append(rows, galRow{from: i, to: to, y: y, h: side + gap})
		y += side + gap
		i = to
	}
	s.gal.rows = rows
}

// groupKey names the group of a message sent at t.
func groupKey(t time.Time, g state.GalleryGroup) int {
	y, m, d := t.Date()
	switch g {
	case state.GroupDay:
		return y*10000 + int(m)*100 + d
	case state.GroupYear:
		return y
	}
	return y*100 + int(m)
}

// groupLabel is a group's heading: "Today", "Yesterday", a weekday or the
// date; "November 2026"; "2026".
func groupLabel(l i18n.Locale, t, now time.Time, g state.GalleryGroup) string {
	switch g {
	case state.GroupDay:
		return string(format.AppendDayLabel(nil, l, t, now))
	case state.GroupYear:
		return strconv.Itoa(t.Year())
	}
	return string(format.AppendMonthHeading(nil, l, t))
}

// rowOf is where the row that begins with item it lies, in the grid.
func (s *Screen) rowOf(it current) (float32, bool) {
	for i := range s.gal.rows {
		if row := &s.gal.rows[i]; !row.head && s.album[row.from].is(it.id, it.card, it.hasCard) {
			return row.y, true
		}
	}
	return 0, false
}

// tileRow is the row that holds album[pos].
func (s *Screen) tileRow(pos int) (y, h float32, ok bool) {
	for i := range s.gal.rows {
		if row := &s.gal.rows[i]; !row.head && pos >= row.from && pos < row.to {
			return row.y, row.h, true
		}
	}
	return 0, 0, false
}

// askMore asks for a page past an end of the album once the gallery
// scrolls near it, one page at a time, until that end has no more.
func (s *Screen) askMore(e *screen.Env, sy, viewH, total float32) {
	a := s.account()
	if a == nil || len(s.album) == 0 || s.more.asked != 0 {
		return
	}
	switch {
	case !s.more.oldest && sy < viewH/2:
		s.more.asked = -1
		s.askAround(a, s.album[0].id)
	case !s.more.newest && sy+viewH > total-viewH/2:
		s.more.asked = 1
		s.askAround(a, s.album[len(s.album)-1].id)
	}
}
