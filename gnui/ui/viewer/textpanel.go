package viewer

import (
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/i18n"
	"zapfast/logic"
	"zapfast/state"
	"zapfast/ui/screen"
)

// The text in a photo (state/derived.go, read on this Mac by logic's
// worker): the toolbar's Text button opens a panel beside the picture with
// its lines; a click on a line copies it, Copy All the whole text, and the
// line under the pointer is marked where it lies on the picture. A photo
// downloaded before the setting was on is read when it shows here.

// textPanelPt is the panel's width in points.
const textPanelPt = 280

// photoText is the current photo's text, when it was read and has some.
func (s *Screen) photoText(e *screen.Env) (state.Derived, bool) {
	a := s.account()
	if a == nil || s.r.path == "" || s.showsClip() {
		return state.Derived{}, false
	}
	d, ok := a.ImageText(s.cur.id)
	if !ok && e.S.Settings.ReadImageText {
		logic.ReadImageText(a, s.chatID, s.cur.id, s.r.path)
	}
	return d, ok && d.Status == state.DeriveDone && d.Text != ""
}

// textItem is the toolbar's Text button, when the photo has text.
func (s *Screen) textItem(e *screen.Env, tb *rexui.Toolbar) {
	if _, ok := s.photoText(e); !ok {
		return
	}
	name := i18n.T("Show Text")
	if s.textOpen {
		name = i18n.T("Hide Text")
	}
	if tb.Item(s.ic.text, name).Clicked {
		s.textOpen = !s.textOpen
		e.C().RequestFrame()
	}
}

// textPanelWidth is the panel's width, 0 when it does not show.
func (s *Screen) textPanelWidth(e *screen.Env, w float32) float32 {
	if !s.textOpen {
		return 0
	}
	if _, ok := s.photoText(e); !ok {
		return 0
	}
	return min(e.Pt(textPanelPt), theme.Snap(w*0.4))
}

// copyText puts b on the clipboard and says so.
func (s *Screen) copyText(e *screen.Env, b string) {
	if c := e.C(); c.ClipboardSet != nil {
		c.ClipboardSet([]byte(b))
	}
	e.S.Toast([]byte(i18n.T("Copied text")), false)
}

// textPanel builds the panel in r.
func (s *Screen) textPanel(e *screen.Env, r screen.Rect) {
	d, ok := s.photoText(e)
	if !ok {
		return
	}
	c, k := e.C(), e.K.Kit
	th := k.Theme()
	theme.At(c, r.X, r.Y, r.W, r.H)
	c.NextBG(th.Colors[theme.Fill1])
	k.NextPadding(12, 12, 12, 12)
	k.NextGap(4)
	c.Push(c.Box(base.Floating|ui.DrawBackground, "photo text"))
	k.BeginContainer(ui.AxisY, ui.CrossStart, "photo text column", ui.Pct(1), ui.Pct(1), 0)
	k.BeginContainer(ui.AxisX, ui.CrossCenter, "head", ui.Pct(1), ui.Children(1), 0)
	rexui.Label(k, i18n.T("Text in the photo"), rexui.LabelOpts{Style: rexui.TextSemibold})
	k.Spacer()
	if rexui.Button(k, i18n.T("Copy All"), rexui.ButtonOpts{}).Clicked {
		s.copyText(e, d.Text)
	}
	k.EndContainer()
	rexui.Label(k, i18n.T("Click a line to copy it."), rexui.LabelOpts{Style: rexui.TextCaption, Color: rexui.Of(theme.Label2)})
	s.textHot = -1
	for i, l := range d.Lines {
		pr := k.PressState(c.Fmt().Str(l.Text).Str("###line").Int(i).String(), base.HoverOn)
		if pr.Hot > 0 {
			s.textHot = i
			c.NextBG(th.Colors[theme.Fill2])
		}
		c.NextRadius(e.Pt(6))
		c.NextCursor(ui.CursorPointer)
		k.NextPadding(8, 4, 8, 4)
		k.BeginPress(&pr, ui.RoleButton, ui.Pct(1), ui.Children(1), ui.DrawBackground, nil)
		rexui.Label(k, l.Text, rexui.LabelOpts{Wrap: true})
		k.FocusRing(pr.ID, pr.Visual, e.Pt(6))
		if k.EndPress(&pr).Clicked {
			s.copyText(e, l.Text)
		}
	}
	k.EndContainer()
	c.Pop()
}

// textMark marks the hovered line where it lies on the photo.
func (s *Screen) textMark(e *screen.Env) {
	d, ok := s.photoText(e)
	if !ok || !s.textOpen || s.textHot < 0 || s.textHot >= len(d.Lines) {
		return
	}
	m := s.mediaRect
	w, h := m[2]-m[0], m[3]-m[1]
	if w <= 0 || h <= 0 {
		return
	}
	l := d.Lines[s.textHot]
	c := e.C()
	pad := e.Pt(2)
	theme.At(c, m[0]+l.X*w-pad, m[1]+l.Y*h-pad, l.W*w+2*pad, l.H*h+2*pad)
	acc := e.K.Theme().Colors[theme.Accent]
	c.NextBG(theme.WithAlpha(acc, 0.25))
	c.NextRadius(e.Pt(3))
	c.Box(base.Floating|ui.DrawBackground, "text mark")
}
