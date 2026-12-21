package shell

import (
	"gonativeui/icon"
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/format"
	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	"zapfast/ui/screen"
)

// railPress gives the entire row one focus target, including its trailing count.
func (sh *Shell) railPress(name string, lit bool, w, h, iconWidth float32) (base.Press, rexui.Tint, rexui.Tint) {
	k := sh.env.K
	c, r := k.Context(), k.Theme()
	p := k.PressState(name, base.HoverOn)
	look := &rexui.SidebarLook
	ink, symbol := look.Text, look.Symbol
	if p.Inactive {
		ink, symbol = look.TextInactive, look.TextInactive
	}
	fill := theme.WithAlpha(r.Colors[theme.Label], 0.05*p.Hot+0.06*p.Down)
	if lit {
		c.NextSemState(ui.SemSelected)
		switch {
		case p.Inactive:
			fill, ink = look.SelInactive.RGBA(r), look.OnSelInactive
		case c.FocusKey() == p.Key:
			fill, ink, symbol = look.Sel.RGBA(r), look.OnSel, look.OnSel
		default:
			fill = look.SelUnemph.RGBA(r)
		}
	}
	sel, sp := r.Window.Selection, r.Window.Sidebar
	pad := theme.Snap(sp.IconX - sel.Inset)
	// Wide SF Symbols and the account photo share the same optical centre.
	// Take the extra width from the adjacent gaps to keep labels aligned.
	left := pad - theme.Snap((iconWidth-sp.Icon)/2)
	c.NextBG(fill)
	c.NextRadius(sel.Radius)
	c.NextAxis(ui.AxisX)
	c.NextGap(theme.Snap(sp.TextX - sel.Inset - left - iconWidth))
	c.NextCross(ui.CrossCenter)
	c.NextPadding(left, 0, theme.Snap(sp.HeaderX-sel.Inset), 0)
	k.BeginPress(&p, ui.RoleButton, ui.Px(w-2*theme.Snap(sel.Inset)), ui.Px(h), ui.DrawBackground, nil)
	return p, ink, symbol
}

func (sh *Shell) labeledDestination(d destination, ic icon.ID, name, tip string, lit bool, w, h float32) bool {
	e, k := &sh.env, sh.env.K
	c := e.C()
	c.NextSize(ui.Pct(1), ui.Px(h))
	c.NextJustify(ui.JustifyCenter)
	c.NextAxis(ui.AxisX)
	c.Push(c.Box(0, name))
	iw, _ := k.IconSize(ic)
	slot := max(k.Theme().Window.Sidebar.Icon, iw)
	p, ink, symbol := sh.railPress(name, lit, w, h, slot)
	c.NextSize(ui.Px(slot), ui.Px(h))
	c.Push(c.Box(0, "symbol"))
	c.NextCenter()
	k.Icon(ic, symbol.RGBA(k.Theme()))
	c.Pop()
	count := 0
	switch d {
	case destStarred:
		name = i18n.T("Starred")
	case destChats:
		count = sh.railUnread
	case destArchived:
		count = sh.archivedUnread
	}
	style := rexui.TextBody
	if lit {
		style = rexui.TextSemibold
	} else if d == destShortcuts || d == destSearch || d == destFloat {
		// Leave the glyph column aligned when a localized action is long.
		sp := k.Theme().Window.Sidebar
		room := w - sp.TextX - sp.HeaderX
		if k.TextWidth(k.Theme().Styles[theme.StyleBody].Font, name) > room {
			style = rexui.TextCallout
			if k.TextWidth(k.Theme().Styles[theme.StyleCallout].Font, name) > room {
				style = rexui.TextSubheadline
			}
		}
	}
	k.NextWidth(ui.Pct(1))
	label := rexui.Label(k.Kit, name, rexui.LabelOpts{Style: style, Color: ink})
	if tip == "" && c.Truncated(label) {
		tip = name
	}
	if d == destAI {
		status := i18n.T("Off")
		col := theme.Label2
		if sh.S.Settings.AIAccess {
			status = i18n.T("On")
			if !p.Inactive {
				col = theme.Link
			}
		}
		statusInk := rexui.Of(col)
		if lit && !p.Inactive && c.FocusKey() == p.Key {
			statusInk = ink
		}
		rexui.Label(k.Kit, status, rexui.LabelOpts{Style: rexui.TextCaption, Color: statusInk})
	} else if count > 0 {
		countInk := rexui.Of(theme.Label2)
		if lit && !p.Inactive && c.FocusKey() == p.Key {
			countInk = ink
		}
		rexui.Label(k.Kit, c.Fmt().Int(count).String(), rexui.LabelOpts{Color: countInk, Style: rexui.TextCallout})
	}
	k.FocusRing(p.ID, p.Visual, k.Theme().Window.Selection.Radius)
	sig := k.EndPress(&p)
	if tip != "" {
		rexui.Tooltip(k.Kit, sig.ID, tip)
	}
	e.TabStop(railStops[d], sig.ID)
	c.Pop()
	if sig.Clicked {
		sh.activateDestination(d)
	}
	return c.Focused(sig.ID) && c.FocusVisible()
}

func (sh *Shell) railAccount(a *state.Account, w, h float32) bool {
	e, k := &sh.env, sh.env.K
	c := e.C()
	c.NextSize(ui.Pct(1), ui.Px(h))
	c.NextAxis(ui.AxisX)
	c.NextJustify(ui.JustifyCenter)
	c.Push(c.Box(0, "profile"))
	size := e.Pt(24)
	p, ink, _ := sh.railPress(i18n.T("Switch account"), sh.S.AccountMenu, w, h, size)
	sh.railAccountKey = p.Key
	c.NextSize(ui.Px(size), ui.Px(size))
	c.Push(c.Box(0, "picture"))
	name := a.Model.Me.Name()
	if len(name) == 0 {
		name = a.Model.Me.ID()
	}
	rexui.Avatar(k.Kit, model.S(name), rexui.AvatarOpts{Size: 24, Image: sh.myPicture(a, int32(size)), Backdrop: rexui.Of(theme.Field)})
	sh.elsewhereDot()
	c.Pop()
	k.NextWidth(ui.Pct(1))
	rexui.Label(k.Kit, i18n.T("You"), rexui.LabelOpts{Style: rexui.TextSemibold, Color: ink})
	k.Icon(sh.railMore, ink.RGBA(k.Theme()))
	k.FocusRing(p.ID, p.Visual, k.Theme().Window.Selection.Radius)
	sig := k.EndPress(&p)
	c.Pop()
	e.TabStop(screen.StopProfile, sig.ID)
	if sig.Clicked {
		sh.S.AccountMenu = !sh.S.AccountMenu
		sh.S.Touch()
	}
	return c.Focused(sig.ID) && c.FocusVisible()
}

// railDivider is a short hairline across the compact rail, h high: it
// sets the chats' pictures apart from the destinations above them.
func (sh *Shell) railDivider(h float32) {
	e, k := &sh.env, sh.env.K
	c := k.Context()
	c.NextSize(ui.Pct(1), ui.Px(h))
	c.NextCross(ui.CrossCenter)
	c.NextJustify(ui.JustifyCenter)
	c.Push(c.Box(0, "divider"))
	c.NextSize(ui.Px(e.Pt(dividerPt)), ui.Px(max(1, theme.Snap(k.Scale()))))
	c.NextBG(k.Theme().Colors[theme.Separator])
	c.Box(ui.DrawBackground, "line")
	c.Pop()
}

// compactAccount is the compact rail's account switcher, at its foot as
// in the labelled rail: our picture on a destination's plate, with the dot
// of unread chats elsewhere; the tooltip names the account.
func (sh *Shell) compactAccount(a *state.Account) bool {
	e, k := &sh.env, sh.env.K
	c, r := k.Context(), k.Theme()
	c.NextSize(ui.Pct(1), ui.Px(e.Pt(cellPt)))
	c.NextCross(ui.CrossCenter)
	c.NextJustify(ui.JustifyCenter)
	c.Push(c.Box(0, "profile"))
	plate := e.Pt(platePt)
	p := k.PressState(i18n.T("Switch account"), base.HoverOn)
	sh.railAccountKey = p.Key
	fill := theme.WithAlpha(r.Colors[theme.Label], 0.06*p.Hot+0.06*p.Down)
	if sh.S.AccountMenu {
		c.NextSemState(ui.SemSelected)
		fill = rexui.ChatRowLook.Selected.RGBA(r)
	}
	c.NextBG(fill)
	c.NextRadius(plate / 2)
	c.NextCross(ui.CrossCenter)
	c.NextJustify(ui.JustifyCenter)
	k.BeginPress(&p, ui.RoleButton, ui.Px(plate), ui.Px(plate), ui.DrawBackground, nil)
	size := e.Pt(compactMePt)
	c.NextSize(ui.Px(size), ui.Px(size))
	c.Push(c.Box(0, "picture"))
	name := a.Model.Me.Name()
	if len(name) == 0 {
		name = a.Model.Me.ID()
	}
	rexui.Avatar(k.Kit, model.S(name), rexui.AvatarOpts{Size: compactMePt, Image: sh.myPicture(a, int32(size)), Backdrop: rexui.Of(theme.Field)})
	sh.elsewhereDot()
	c.Pop()
	k.FocusRing(p.ID, p.Visual, plate/2)
	sig := k.EndPress(&p)
	rexui.Tooltip(k.Kit, sig.ID, sh.accountTip(a))
	e.TabStop(screen.StopProfile, sig.ID)
	c.Pop()
	if sig.Clicked {
		sh.S.AccountMenu = !sh.S.AccountMenu
		sh.S.Touch()
	}
	return c.Focused(sig.ID) && c.FocusVisible()
}

// accountTip names the account the switcher shows: our name and number,
// as the titlebar's account block does, in the frame's arena.
func (sh *Shell) accountTip(a *state.Account) string {
	name := a.Model.Me.Name()
	phone := model.Phone(a.Model.Me.ID())
	if len(name) == 0 && len(phone) == 0 {
		return i18n.T("Switch account")
	}
	sh.phone = format.AppendPhone(sh.phone[:0], model.S(phone))
	f := sh.env.C().Fmt().Str(model.S(name))
	if len(name) > 0 && len(phone) > 0 {
		f.Str(" · ")
	}
	return f.Str(model.S(sh.phone)).String()
}
