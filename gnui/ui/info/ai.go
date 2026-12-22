package info

import (
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/i18n"
	"zapfast/state"
	"zapfast/ui/aiaccess"
	"zapfast/ui/screen"
)

// ai opens this chat in the AI tab. Show the effective permission here,
// including when a saved grant is paused by the main switch.
func (s *Screen) ai(e *screen.Env, a *state.Account) {
	k, c := e.K.Kit, e.C()
	th := k.Theme()
	mode, status := aiaccess.Status(e, a, a.Model.Chats.At(s.v.ref))
	p := k.PressState(i18n.T("AI access"), base.HoverOn)
	c.NextAxis(ui.AxisX)
	c.NextCross(ui.CrossCenter)
	c.NextGap(k.Pt(8))
	c.NextRadius(k.Pt(6))
	c.NextBG(theme.WithAlpha(th.Colors[theme.Label], 0.06*p.Hot))
	c.NextSemValueBytes(base.StrBytes(status))
	k.BeginPress(&p, ui.RoleButton, ui.Pct(1), k.Fixed(40), ui.DrawBackground, nil)
	c.SetSemNameBytes(p.ID, c.Fmt().Str(p.Name).Str(" · ").Str(string(s.v.name)).Bytes())
	k.Icon(s.ic.sparkles, th.Colors[theme.Label2])
	k.NextGap(0)
	k.BeginContainer(ui.AxisY, ui.CrossStart, "permission", ui.Pct(1), ui.Children(1), 0)
	rexui.Label(k, p.Name, rexui.LabelOpts{Style: rexui.TextSemibold})
	col := theme.Label2
	if mode != aiaccess.Off {
		col = theme.Accent
	}
	rexui.Label(k, status, rexui.LabelOpts{Style: rexui.TextCaption, Color: rexui.Of(col)})
	k.EndContainer()
	k.Icon(s.ic.chevronRight, th.Colors[theme.Label3])
	sig := k.EndPress(&p)
	e.TabStop(screen.StopInfoControl+mediaRowStop+2, sig.ID)
	if sig.Clicked {
		e.S.OpenAI(a, s.v.ref)
	}
}

// aiDetail is the per-chat shortcut in a conversation's toolbar. It uses
// the AI page's permission editor without leaving the split.
func (s *Screen) aiDetail(e *screen.Env, a *state.Account, r screen.Rect) {
	ic, label := s.ic.closeX, i18n.T("Close")
	if e.S.Panes.Covering {
		ic, label = s.ic.back, i18n.T("Back")
	}
	if s.header(e, ic, label, i18n.T("AI access"), false) {
		s.closePanel(e)
		return
	}
	body := screen.Rect{W: r.W, H: r.H}
	if !s.bandNow {
		body.Y = e.Pt(headerPt)
		body.H = max(0, body.H-body.Y)
	}
	s.editor.Build(e, body, a, a.Model.Chats.At(s.v.ref))
}

// Closed also runs on an account or chat change.
func (s *Screen) Closed(*screen.Env) { s.editor.Leave() }
