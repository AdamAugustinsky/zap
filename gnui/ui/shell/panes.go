package shell

import (
	"unicode/utf8"

	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"
	"gonativeui/widget/workspace"

	"zapfast/format"
	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	ztheme "zapfast/theme"
	"zapfast/ui/screen"
)

// The list and conversation meet at a thin divider. Wide windows put
// the account in the navigation sidebar, leaving the list full height.

// accountChipPt is the width of the titlebar's account block: our picture,
// name and number, as Rex's host block.
const accountChipPt = 200

// trafficPt is the band's room for the window's buttons, before the account
// block.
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

func (sh *Shell) surfaceAt(p workspace.PaneID, r [4]float32, op float32) {
	k := sh.env.K
	c, th := k.Context(), k.Theme()
	fill := th.Colors[theme.Pane]
	if p == paneChat && sh.focusChat == 0 && sh.S.Page == state.PageChats {
		fill = theme.MixRGBA(fill, th.Colors[theme.Field], 0.62)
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
	*tb = rexui.BeginToolbar(sh.env.K.Kit, label, rexui.ToolbarOpts{
		Style: style, ContentEdge: true, Title: title, Header: [4]float32{r[0], r[1], r[2], r[1] + sh.headerH()},
	})
}

// titlebar builds the band over the panes: the window's buttons, then the
// account block (our picture, name and number, which opens the switcher).
func (sh *Shell) titlebar(a *state.Account, railW float32, tabSplit bool) {
	s, e := sh.S, &sh.env
	slide := &sh.glide.list
	wide := railW > e.Pt(railPt) && (!slide.moving || slide.phase >= 0.45)
	var width float32
	if wide {
		width = max(railW, e.Pt(trafficPt+sidebarItemPt))
	}
	// Above the sidebar the system can host the capsule. Elsewhere the
	// toolbar is over our own pixels and draws the measured glass treatment.
	native := wide && !e.K.Inactive() && e.K.Theme().Backdrop
	sh.tb = rexui.BeginToolbar(e.K.Kit, "Toolbar", rexui.ToolbarOpts{Style: ToolbarStyle, Traffic: sh.Traffic, Width: width, ContentEdge: !native})
	tb := &sh.tb
	key := sh.railAccountKey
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
		if wide && railW < e.Pt(trafficPt+2*sidebarItemPt) {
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
	if !wide {
		fade := slide.moving && slide.rail > e.Pt(railPt)
		if fade {
			e.C().PushOpacity(ease(1 - slide.phase/0.45))
		}
		tb.BeginCustom(i18n.T("Accounts")+"###account", ui.Px(e.Pt(accountChipPt)))
		key = sh.accountChip(a, tb.Height())
		tb.EndCustom()
		if fade {
			e.C().PopOpacity()
		}
	}
	if wide && (e.Tabbed() || sh.pillLabel() != "") {
		tb.End()
		c := e.C()
		w, _ := c.Size()
		x := sh.chatPane[0]
		theme.At(c, x, 0, float32(w)-x, sh.toolbarH())
		c.Box(base.Floating|ui.WindowDrag, "drag beside tabs")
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
	if s.AccountMenu {
		sh.accounts(sh.anchorOf(key, screen.Rect{X: e.Pt(trafficPt), Y: e.Pt(9), W: e.Pt(accountChipPt), H: e.Pt(28)}))
	}
}

// updatePill is the titlebar's update button at the band's end, as
// Ghostty's: "Update to 1.2", then the download's progress, then "Restart to
// update" (screen.UpdatePill). Where the update needs Settings (this copy
// cannot replace itself, say) it opens Settings, as the banner's Update.
func (sh *Shell) updatePill(tb *rexui.Toolbar) {
	s, e, k := sh.S, &sh.env, sh.env.K
	label := sh.pillLabel()
	if label == "" {
		sh.pillKey = 0
		return
	}
	c := k.Context()
	tb.BeginCustom("###update", ui.Px(sh.pillW(label)))
	c.NextAxis(ui.AxisX)
	c.NextCross(ui.CrossCenter)
	c.NextSize(ui.Pct(1), ui.Pct(1))
	c.Push(c.Box(0, "update row"))
	sig := rexui.Button(k.Kit, label, rexui.ButtonOpts{Variant: rexui.ButtonPrimary, Size: theme.SizeSmall})
	c.Pop()
	tb.EndCustom()
	sh.pillKey = c.KeyOf(sig.ID)
	e.TabStop(screen.StopUpdate, sig.ID)
	if sig.Clicked && !sh.pills.PressPill() {
		s.OpenWindow(state.WinSettings)
	}
}

// pillLabel is the update button's label, "" when there is none.
func (sh *Shell) pillLabel() string {
	if sh.pills == nil || sh.S.Lock.Locked {
		return ""
	}
	return sh.pills.Pill()
}

// pillW is the update button's width, pixels: last frame's, else one
// estimated from its label for the frame it appears in.
func (sh *Shell) pillW(label string) float32 {
	if r := sh.env.K.Context().RectOf(sh.pillKey); sh.pillKey != 0 && r[2] > r[0] {
		return r[2] - r[0]
	}
	return sh.env.Pt(float32(utf8.RuneCountInString(label))*6.5 + 2*10)
}

// pillRoom is what the update button takes from the end of the titlebar,
// pixels, for the chat tabs, which end before it: 0 with no button.
func (sh *Shell) pillRoom() float32 {
	label := sh.pillLabel()
	if label == "" {
		return 0
	}
	return sh.pillW(label) + sh.env.Pt(pillGapPt)
}

// pillGapPt is the space between the chat tabs and the update button.
const pillGapPt = 8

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

// sidebarItemPt is the toggle's toolbar item and the space after it.
const sidebarItemPt = 36 + 8

// accountChip is the titlebar's account block, h high: one button, our
// picture with the dot of unread chats elsewhere, our name over our number.
func (sh *Shell) accountChip(a *state.Account, h float32) ui.Key {
	s, e, k := sh.S, &sh.env, sh.env.K
	c := k.Context()
	p := k.PressState("Accounts", base.HoverOn)
	p.Name = i18n.T("Switch account") // zf:src/ui/accounts.rs:33
	k.BeginPress(&p, ui.RoleButton, ui.Pct(1), ui.Px(h), 0, nil)
	name := a.Model.Me.Name()
	phone := model.Phone(a.Model.Me.ID())
	if len(name) == 0 {
		name = phone
	}
	size := e.Pt(26)
	c.NextAxis(ui.AxisX)
	c.NextCross(ui.CrossCenter)
	c.NextGap(e.Pt(8))
	c.NextSize(ui.Pct(1), ui.Pct(1))
	c.Push(c.Box(0, "chip"))
	c.NextSize(ui.Px(size), ui.Px(size))
	c.Push(c.Box(0, "picture"))
	rexui.Avatar(k.Kit, model.S(name), rexui.AvatarOpts{Size: 26, Image: sh.myPicture(a, int32(size)), Backdrop: rexui.Of(theme.Field)})
	sh.elsewhereDot()
	c.Pop()
	c.NextAxis(ui.AxisY)
	c.NextSize(ui.Pct(1), ui.Children(0))
	c.Push(c.Box(0, "names"))
	k.NextWidth(ui.Pct(1))
	rexui.LabelBytes(k.Kit, name, rexui.LabelOpts{Style: rexui.TextHeadline})
	if len(phone) > 0 && len(a.Model.Me.Name()) > 0 {
		k.NextWidth(ui.Pct(1))
		sh.phone = format.AppendPhone(sh.phone[:0], model.S(phone))
		// Rex's host block sets the number in its metadata's face
		rexui.LabelBytes(k.Kit, sh.phone, rexui.LabelOpts{Style: rexui.TextCaption, Color: rexui.Of(theme.Label2), MetaPt: ztheme.T.MetaPt})
	}
	c.Pop()
	c.Pop()
	sig := k.EndPress(&p)
	e.TabStop(screen.StopProfile, sig.ID)
	if sig.Clicked {
		s.AccountMenu = !s.AccountMenu
		s.Touch()
	}
	return p.Key
}

// elsewhereDot marks the picture being built when another account has
// unread chats, ringed in the field's colour so it reads on any picture.
func (sh *Shell) elsewhereDot() {
	if sh.unreadElsewhere() == 0 {
		return
	}
	rexui.BadgeDot(sh.env.K.Kit, rexui.BadgeDotOpts{Color: rexui.Of(theme.Accent), Backdrop: rexui.Of(theme.Field), Ring: 12, Dot: 9})
}
