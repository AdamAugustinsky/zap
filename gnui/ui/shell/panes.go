package shell

import (
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"
	"gonativeui/widget/workspace"

	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	"zapfast/ui/screen"
)

// The list and conversation meet at a thin divider. Wide windows put
// the account in the navigation sidebar, leaving the list full height.

// trafficPt is the band's room for the window's buttons.
const trafficPt = 96

// The main window's panes. Their slots in the layout (Slot) are also their
// surfaces' cache slots (theme.Surface.Slot).
const (
	paneList workspace.PaneID = 1 + iota // the chat list, or the Calls page's
	paneChat                             // the conversation, or what the page shows
	paneSide                             // the side pane (info, search, starred…)
	numPanes                             // the split view's other panes follow (splitID)
)

// newPanes is the main window's layout: the list, at its width from the
// settings, before the conversation, and the side pane, closed, after it.
// It returns the layout and the list's divider.
func newPanes() (workspace.Layout, uint32) {
	// The side pane covering a narrow window covers the chat without taking
	// its place: the chat stays in use and the covering pane translucent, as
	// before the workspace.
	l := workspace.Layout{Key: ui.HashString(0, "zapfast/pane"), SoloKeepsFocus: true}
	l.Reset(paneList)
	div := l.Split(paneList, paneChat, workspace.Right, 0.7)
	l.Split(paneChat, paneSide, workspace.Right, 0.3)
	l.SetLimits(paneList, workspace.Limits{Min: [2]float32{minListPt}, Max: [2]float32{maxListPt}})
	l.SetHidden(paneSide, true)
	return l, div
}

// syncPanes tells the layout this frame's state: the list's width and
// whether it is hidden, the side pane and its width, the open chat, and
// which pane a narrow window shows alone. Every call is idempotent.
func (sh *Shell) syncPanes(ref model.ChatRef, open, narrow bool) {
	s, e, l := sh.S, &sh.env, &sh.panes
	w, _ := e.C().Size()
	l.SetFixed(paneList, e.ListWidth(float32(w)))
	l.SetHidden(paneList, s.Panes.ListHidden)
	side := s.Panes.Pane != state.PaneNone && open
	l.SetHidden(paneSide, !side)
	// The side pane shows only with room for its least beside the
	// conversation's 320 points (it yields); without one the conversation
	// takes what the list leaves.
	chat := workspace.Limits{}
	if side {
		chat.Min[0] = 320
		lim := workspace.Limits{Min: [2]float32{sideMinPt}, Max: [2]float32{sideMaxPt}, Yield: true}
		if s.Panes.Pane == state.PaneSearch {
			lim.Min[0], lim.Max[0] = searchMinPt, searchMaxPt // zf:src/ui/pane.rs:22-23
		}
		l.SetLimits(paneSide, lim)
		w := s.Settings.InfoPaneWidth
		if slot := sh.sideSlot(s.Panes.Pane); slot != nil {
			w = slot.Width(e) / e.K.Scale()
		}
		// A width asked below the least (an old or hand-edited file) opens
		// at the least, as upstream clamps it (zf:src/ui/pane.rs:108-109),
		// rather than never; the room left for the chat still decides.
		l.SetFixed(paneSide, max(w, lim.Min[0]))
	}
	l.SetLimits(paneChat, chat)
	// A chat that opens is the pane in use, whichever pane a narrow window
	// showed alone (the focus cannot move to a pane the solo one leaves out,
	// so the solo pane is let go first and set again below, keeping the
	// focus); with none open the conversation (but for the Calls page's
	// content) is empty and passes the focus by.
	if open && ref != sh.focusChat {
		l.SetSolo(0)
		l.SetEmpty(paneChat, false)
		l.SetFocus(paneChat)
	}
	sh.focusChat = ref
	l.SetEmpty(paneChat, !open && (s.Page != state.PageCalls || sh.Set.CallsContent == nil))
	solo := workspace.PaneID(0)
	switch {
	case narrow && side:
		solo = paneSide // covers the window (Panes.Covering)
	case narrow && (open || s.Panes.ListHidden):
		solo = paneChat
	case narrow:
		solo = paneList
	}
	if l.Solo() != solo {
		l.SetSolo(solo)
	}
}

// keepFocus is Zap's fallback when the pane in use stops showing: the open
// chat, else the list, rather than the pane used before it (so a side pane
// in use that closes gives the focus to the chat, even when the list was
// used in between).
func (sh *Shell) keepFocus(was workspace.PaneID) {
	l := &sh.panes
	if l.Focus() == was || l.Shown(was) {
		return
	}
	if !l.SetFocus(paneChat) {
		l.SetFocus(paneList)
	}
}

// headerH is a pane's title row, pixels.
func (sh *Shell) headerH() float32 {
	return sh.toolbarH()
}

// body is the part of pane rect r under its title row.
func (sh *Shell) body(r [4]float32) screen.Rect {
	hh := sh.headerH()
	return screen.Rect{X: r[0], Y: r[1] + hh, W: r[2] - r[0], H: max(r[3]-r[1]-hh, 0)}
}

// Draw flat, edge-to-edge columns, keeping the field visible in the gutters.
func (sh *Shell) surface(p workspace.PaneID, r [4]float32) { sh.surfaceAt(p, r, 1) }

// chatFill is the conversation pane's colour: the field's tint while no
// chat is open.
func (sh *Shell) chatFill() uint32 {
	th := sh.env.K.Theme()
	fill := th.Colors[theme.Pane]
	if sh.focusChat == 0 && sh.S.Page == state.PageChats {
		fill = theme.MixRGBA(fill, th.Colors[theme.Field], 0.62)
	}
	return fill
}

// bandCap carries the chat's colour over the rail's top, under the window's
// buttons, while the chat's title row shares the band (lifted): the band
// reads as one bar, and the rail starts below it. x is the chat pane's edge.
func (sh *Shell) bandCap(x float32) {
	c := sh.env.C()
	theme.At(c, 0, 0, x, sh.headerH())
	if g := &sh.glide.list; g.moving {
		c.NextOpacity(1 - ease(g.phase)) // the labelled rail's top comes back as the list slides in
	}
	c.NextBG(sh.chatFill())
	c.Box(base.Floating|ui.DrawBackground, "band cap")
}

func (sh *Shell) surfaceAt(p workspace.PaneID, r [4]float32, op float32) {
	k := sh.env.K
	c, th := k.Context(), k.Theme()
	fill := th.Colors[theme.Pane]
	if p == paneChat {
		fill = sh.chatFill()
	}
	theme.At(c, r[0], r[1], r[2]-r[0], r[3]-r[1])
	// The inspector is a full-height split-view material. Keep both
	// reading columns opaque, even when the window loses focus.
	if p == paneSide && len(sh.S.Settings.CustomTheme) == 0 {
		fill = th.Surface(theme.SurfaceInspector, k.Inactive()).Color
		if th.Backdrop {
			fill = rexui.GlassFill(k.Kit, rexui.GlassInspector)
		}
	}
	c.NextOpacity(op)
	c.NextFlags(base.Floating)
	k.NextSize(ui.Px(r[2]-r[0]), ui.Px(r[3]-r[1]))
	flat := rexui.FlatPane{Fill: rexui.OfRGBA(fill), Drag: sh.headerH() / k.Scale()}
	pc := rexui.BeginPaneCard(k.Kit, rexui.PaneCardOpts{Key: sh.panes.PaneKey(p), Flat: &flat})
	rexui.EndPaneCard(k.Kit, &pc)
	if p == paneSide && th.Backdrop {
		rexui.GlassRegion(k.Kit, pc.ID, rexui.GlassInspector, 0)
	}
}

// divider is the grab area of the list's divider, whose drag (Update)
// resizes the list within 260–520 points; the width is saved
// (Settings.SidebarWidth, zf:src/ui/chats.rs:18-36).
func (sh *Shell) divider() {
	e, l := &sh.env, &sh.panes
	c := e.C()
	for i := 0; i < l.NumDividers(); i++ {
		d := l.Divider(i)
		if d.ID != sh.listDiv {
			continue
		}
		x, w := (d.Gutter[0]+d.Gutter[2])/2, e.Pt(6)
		theme.At(c, x-w/2, d.Gutter[1], w, d.Gutter[3]-d.Gutter[1])
		c.NextCursor(ui.CursorResizeEW)
		c.NextAuditExempt(ui.AuditOverflow.Mask() | ui.AuditCovered.Mask())
		c.NextRole(ui.RoleSplitter)
		c.NextSemName(i18n.T("Resize"))
		c.BoxKeyed(ui.Clickable|base.Floating, d.Key, nil)
	}
}

// header opens pane r's title row on tb, which lives on the shell: the slots
// take a pointer to it through an interface, which a local would escape by.
func (sh *Shell) header(tb *rexui.Toolbar, label, title string, r [4]float32) {
	style := ToolbarStyle
	// A split's narrow conversation gets compact groups while retaining
	// the same header baseline as the list and inspector.
	if tb != &sh.listTB && tb != &sh.sideTB && r[2]-r[0] < sh.env.Pt(440) {
		style = theme.ToolbarCompact
	}
	// A row raised into the titlebar band starts after the list's toggle.
	x0 := r[0]
	if sh.lifted && tb == &sh.chatTB[0] {
		x0 = max(x0, sh.bandEnd())
	}
	// The toolbar covers the pane's drag strip. Let the band itself move
	// the window, leaving its buttons and splitters in front of it.
	sh.env.C().NextFlags(ui.WindowDrag)
	*tb = rexui.BeginToolbar(sh.env.K.Kit, label, rexui.ToolbarOpts{
		Style: style, ContentEdge: true, Title: title, Header: [4]float32{x0, r[1], r[2], r[1] + sh.headerH()},
	})
}

// titlebar builds the band over the panes: the window's buttons and the
// list's toggle, then the tabs. The account is at the rail's foot.
func (sh *Shell) titlebar(a *state.Account, railW float32, tabSplit bool) {
	s, e := sh.S, &sh.env
	slide := &sh.glide.list
	wide := railW > e.Pt(railPt) && (!slide.moving || slide.phase >= 0.45)
	var width float32
	if wide {
		width = max(railW, e.Pt(trafficPt+sidebarItemPt))
	} else if sh.lifted {
		width = sh.bandEnd() // the chat's title row has the rest
	}
	// Above the sidebar the system can host the capsule. Elsewhere the
	// toolbar is over our own pixels and draws the measured glass treatment.
	native := wide && !e.K.Inactive() && e.K.Theme().Backdrop
	sh.tb = rexui.BeginToolbar(e.K.Kit, "Toolbar", rexui.ToolbarOpts{Style: ToolbarStyle, Traffic: sh.Traffic, Width: width, ContentEdge: !native})
	tb := &sh.tb
	// The switcher opens from the rail's account, built before the band;
	// without a rail this frame (a narrow window's chat alone) it waits.
	key := sh.railAccountKey
	sh.railAccountKey = 0
	// The list's toggle (⌘B) stays beside the traffic lights whether
	// the list is shown or hidden, so it is where the list went: a narrow
	// window has no list to hide (its rail and Back lead to the list).
	if sh.sidebarW() > 0 {
		tip := i18n.T("Hide the chat list (⌘B)")
		if sh.listHidden() {
			tip = i18n.T("Show the chat list (⌘B)")
		}
		var it base.Signal
		// This short band contains exactly one button. A standard toolbar
		// would reserve a second slot for overflow and hide the only item.
		if width > 0 && width < e.Pt(trafficPt+2*sidebarItemPt) {
			tb.BeginCustom("sidebar toggle", ui.Px(e.K.Theme().Window.Toolbars[ToolbarStyle].ItemW))
			e.C().NextCenter()
			it = rexui.IconButton(e.K.Kit, sh.ic.sidebar, tip, rexui.IconButtonOpts{Variant: rexui.IconToolbar, Size: theme.SizeXLarge})
			rexui.Tooltip(e.K.Kit, it.ID, tip)
			tb.EndCustom()
		} else {
			it = tb.Item(sh.ic.sidebar, tip)
		}
		e.TabStop(screen.StopSidebar, it.ID)
		if it.Clicked {
			sh.showList(sh.listHidden())
		}
	}
	if wide && (e.Tabbed() || sh.pill.Label != "") {
		tb.End()
		c := e.C()
		w, _ := c.Size()
		x := max(width, sh.chatPane[0])
		c.NextFlags(ui.WindowDrag)
		*tb = rexui.BeginToolbar(e.K.Kit, "Open chats", rexui.ToolbarOpts{Style: ToolbarStyle, ContentEdge: true, Header: [4]float32{x, 0, float32(w), sh.toolbarH()}})
	}
	tb.Flexible()
	if tabSplit {
		name, ic := i18n.T("Split with the next tab"), sh.ic.split
		if a.SplitOn() {
			name, ic = i18n.T("Add to split"), sh.ic.addPane
		}
		it := tb.Item(ic, name)
		e.TabStop(screen.StopAddPane, it.ID)
		if it.Clicked {
			if a.SplitOn() {
				sh.pickSplit()
			} else {
				sh.splitWithTab(a)
			}
		}
	}
	sh.updatePill(tb)
	tb.End()
	if s.AccountMenu && key != 0 {
		sh.accounts(sh.anchorOf(key, screen.Rect{}))
	}
}

// updatePill is the sole update control in the main window. In-flight
// work is a status label, so a press cannot turn into a restart.
func (sh *Shell) updatePill(tb *rexui.Toolbar) {
	p, e := sh.pill, &sh.env
	if p.Label == "" {
		return
	}
	k := e.K.Kit
	tb.BeginCustom("###update", ui.Px(sh.pillW()))
	e.C().NextCenter()
	if p.Press == nil {
		rexui.Label(k, p.Label, rexui.LabelOpts{Style: rexui.TextCallout})
	} else {
		sig := rexui.Button(k, p.Label, rexui.ButtonOpts{Variant: rexui.ButtonPrimary, Size: theme.SizeLarge})
		e.TabStop(screen.StopUpdate, sig.ID)
		if p.Hint != "" {
			rexui.Tooltip(k, sig.ID, p.Hint)
		}
		if sig.Clicked {
			p.Press()
		}
	}
	tb.EndCustom()
}

// Measure this frame's label so a state or language change cannot put
// the button under the tabs, even for the first frame.
func (sh *Shell) pillW() float32 {
	k := sh.env.K
	size := k.Theme().Sizes[theme.SizeLarge]
	font := size.Font.Font
	if sh.pill.Press == nil {
		font = k.Theme().Styles[theme.StyleCallout].Font
	}
	return theme.Snap(k.TextWidth(font, sh.pill.Label) + 2*size.PadX)
}

func (sh *Shell) pillRoom() float32 {
	if sh.pill.Label == "" {
		return 0
	}
	// The toolbar already spends WideGap on its trailing inset. Reserve
	// a separate gap before the button when tabs run right up to it.
	capsule := sh.env.K.Theme().Window.Capsule
	return sh.pillW() + capsule.WideGap + capsule.Gap
}

// sidebarW is the room the list's toggle takes in the titlebar after the
// account block, pixels: none in a narrow window or on a page without the
// chat list.
func (sh *Shell) sidebarW() float32 {
	s, e := sh.S, &sh.env
	if e.Narrow() || s.Page != state.PageChats {
		return 0
	}
	return e.Pt(sidebarItemPt)
}

// bandEnd is where the window's buttons and the list's toggle end in the
// titlebar band, pixels.
func (sh *Shell) bandEnd() float32 { return sh.env.Pt(trafficPt) + sh.sidebarW() }

// sidebarItemPt is the toggle's toolbar item and the space after it.
const sidebarItemPt = 36 + 8

// elsewhereDot marks the picture being built when another account has
// unread chats, ringed in the field's colour so it reads on any picture.
func (sh *Shell) elsewhereDot() {
	if sh.unreadElsewhere() == 0 {
		return
	}
	rexui.BadgeDot(sh.env.K.Kit, rexui.BadgeDotOpts{Color: rexui.Of(theme.Accent), Backdrop: rexui.Of(theme.Field), Ring: 12, Dot: 9})
}
