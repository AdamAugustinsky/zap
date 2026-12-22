package calls

import (
	"gonativeui/icon"
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"

	"zapfast/i18n"
	ztheme "zapfast/theme"
	"zapfast/ui/screen"
)

// Content is the Calls page's content pane while no chat is open beside the
// history: WhatsApp's start of a call, which opens the new-call list
// (zf:src/ui/calls.rs:642, CA-023). It is the shell's CallsContent slot.
type Content struct {
	h  *hub
	ic icon.ID
}

var _ screen.Pane = (*Content)(nil)

// NewContent returns the Calls page's content pane.
func NewContent() *Content { return &Content{} }

// Init readies the pane for the main window.
func (p *Content) Init(e *screen.Env) error {
	p.h = hubOf(e.S)
	p.ic = e.K.AddIcon(ztheme.RowIcon("phone-forwarded"))
	return nil
}

// Build builds the pane at r.
func (p *Content) Build(e *screen.Env, r screen.Rect) {
	e.Begin(r, "Start call")
	defer e.End()
	a := e.Acct()
	if a == nil || p.h == nil {
		return
	}
	k := e.K
	const pad = 24
	k.NextPadding(pad, 0, pad, 0)
	k.NextJustify(ui.JustifyCenter)
	k.NextGap(8)
	k.BeginContainer(ui.AxisY, ui.CrossCenter, "start call", ui.Px(r.W), ui.Px(r.H), 0)
	rexui.Label(k.Kit, i18n.T("Calls"), rexui.LabelOpts{Style: rexui.TextTitle1})
	k.NextWidth(ui.Px(min(e.Pt(320), max(0, r.W-e.Pt(2*pad)))))
	k.NextAlign(ui.AlignCenter)
	rexui.Label(k.Kit, i18n.T("Call one person by voice or video, or choose a call in the list to see it."),
		rexui.LabelOpts{Color: rexui.Of(theme.Label2), Wrap: true})
	k.Space(4)
	start := rexui.ButtonIcon(k.Kit, p.ic, i18n.T("Start call"), rexui.ButtonOpts{Variant: rexui.ButtonPrimary, Size: theme.SizeLarge})
	e.TabStop(stopStartCall, start.ID)
	if start.Clicked {
		p.h.acct(a).newCall = true
		p.h.gen++
		e.S.Touch()
	}
	k.EndContainer()
}

// stopStartCall is Start call's place in the Tab order: after the page's
// own. Upstream leaves it to the pointer; a pane that registers no stop
// leaves the whole window's Tab to build order, so it takes the last place.
const stopStartCall = screen.StopManageLabels + 100
