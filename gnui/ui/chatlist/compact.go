package chatlist

import (
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/model"
	"zapfast/state"
	"zapfast/ui/screen"
)

// The rail's avatars, in points: a cell as tall as a destination's
// (ui/shell cellPt), so the chats keep the rail's rhythm, and a picture as
// wide as a destination's plate (platePt) on a plate that is lit on hover
// and ringed in the accent while its chat is open.
const (
	compactCell   = 48
	compactAvatar = 36
	compactPlate  = 44
	compactRing   = 2
)

// Compact builds the chats' avatars in the rail at r while the list is
// hidden (zf:src/ui/chats.rs compact_list): the chats the full list would
// show now, under the same chip, search and folder.
func (s *Screen) Compact(e *screen.Env, r screen.Rect) {
	a := e.Acct()
	// Whole cells only: at rest the last picture is never cut by the foot.
	if cell := theme.Snap(compactCell * e.K.Scale()); r.H >= cell {
		r.H = float32(int(r.H/cell)) * cell
	}
	e.Begin(r, "chatlist-compact")
	defer e.End()
	if a == nil {
		return
	}
	k := e.K
	c := k.Context()
	s.takeRequests(e, a)
	s.sync(e, a)
	e.S.Visible = s.refs
	s.px = int32(avatarPt * k.Scale())
	if s.cver != s.version {
		s.cver = s.version
		s.cids = s.cids[:0]
		for _, ref := range s.refs {
			s.cids = append(s.cids, itemID(kChat, uint32(ref)))
		}
		top := atTop(&s.cst)
		s.cst.Reset(s.cids)
		if first, ok := s.cst.First(); ok && top {
			s.cst.SetAnchor(first, 0) // a chat that comes first shows, as in the list
		}
	}
	if len(s.refs) == 0 {
		return
	}
	v := base.BeginVList(c, "compact", &s.cst, base.VListOpts{Estimate: compactCell * k.Scale(), Line: 40})
	for i := v.First; i < v.Last; i++ {
		id := v.Item(i)
		s.compactCell(e, a, model.ChatRef(itemN(id)))
	}
	base.EndVList(&v)
	c.Push(v.Outer)
	s.emptyBelow(e, v, false) // under the pictures: a double click shows the list
	c.Pop()
}

// compactCell is one avatar: a click opens the chat, hovering names it, an
// unread chat carries its badge.
func (s *Screen) compactCell(e *screen.Env, a *state.Account, ref model.ChatRef) {
	ch, ok := a.Model.Chats.Get(ref)
	if !ok {
		return
	}
	k := e.K
	c, r := k.Context(), k.Theme()
	sc := k.Scale()
	in := s.infoOf(ref)
	s.refresh(e, in, ch)
	s.avatarHandle(e, in, s.px)
	in.muted = ch.Muted(e.S.Now().Unix())
	selected := ref == a.Open
	p := k.PressState("cell", base.HoverOn)
	h := theme.Snap(compactCell * sc)
	c.NextAxis(ui.AxisX)
	c.NextCross(ui.CrossCenter)
	c.NextJustify(ui.JustifyCenter)
	var st ui.SemState
	if selected {
		st = ui.SemSelected
	}
	c.NextSemState(st)
	c.NextSemValueBytes(in.announce)
	p.Name = in.title
	k.BeginPress(&p, ui.RoleListItem, ui.Pct(1), ui.Px(h), 0, nil)
	// The plate: round as the destinations' above it, filled on hover,
	// ringed while the chat is open.
	plate := theme.Snap(compactPlate * sc)
	var fl ui.Flags
	if p.Hot > 0.01 {
		c.NextBG(theme.WithAlpha(r.Colors[theme.Fill2], p.Hot))
		fl |= ui.DrawBackground
	}
	if selected {
		c.NextBorder(r.Colors[theme.Accent], theme.Snap(compactRing*sc))
		fl |= ui.DrawBorder
	}
	c.NextSize(ui.Px(plate), ui.Px(plate))
	c.NextRadius(plate / 2)
	c.NextCross(ui.CrossCenter)
	c.NextJustify(ui.JustifyCenter)
	c.Push(c.BoxKeyed(fl, ui.KeyN(p.Key, 62), nil))
	side := theme.Snap(compactAvatar * sc)
	c.NextSize(ui.Px(side), ui.Px(side))
	c.Push(c.BoxKeyed(0, ui.KeyN(p.Key, 60), nil))
	rexui.Avatar(k.Kit, in.title, rexui.AvatarOpts{Size: compactAvatar, Image: in.handle, Backdrop: rexui.Of(theme.Field)})
	if in.unread > 0 || in.marked {
		bo := rexui.BadgeOpts{Color: rexui.Of(theme.Accent)}
		if in.muted {
			bo.Color = rexui.Of(theme.Gray)
		}
		theme.At(c, side-theme.Snap(14*sc), -theme.Snap(4*sc), theme.Snap(20*sc), theme.Snap(16*sc))
		c.NextAuditExempt(ui.AuditOverflow.Mask() | ui.AuditCovered.Mask())
		c.Push(c.BoxKeyed(base.Floating, ui.KeyN(p.Key, 61), nil))
		if in.unread > 0 {
			rexui.BadgeCountN(k.Kit, in.unread, bo)
		} else {
			bo.Variant, bo.Name = rexui.BadgeStatus, "Unread"
			rexui.Badge(k.Kit, "", bo)
		}
		c.Pop()
	}
	c.Pop()
	c.Pop()
	k.FocusRing(p.ID, p.Visual, theme.Snap(8*sc))
	sig := k.EndPress(&p)
	rexui.Tooltip(k.Kit, sig.ID, in.title)
	if sig.Clicked {
		a.OpenChat(ref)
		e.S.Req.FocusComposer = true
	}
}
