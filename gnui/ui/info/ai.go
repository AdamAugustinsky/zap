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
