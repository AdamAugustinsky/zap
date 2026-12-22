// Package aipage is the AI access tab of the main window.
package aipage

import (
	"gonativeui/icon"
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	ztheme "zapfast/theme"
	"zapfast/ui/aiaccess"
	"zapfast/ui/screen"
)

// Page keeps the permission selection separate from the open conversation.
type Page struct {
	overview         aiaccess.Overview
	editor           aiaccess.Editor
	chooser          chooser
	gear, back, open icon.ID
	badge            aiaccess.Icons
}

func (p *Page) Init(e *screen.Env) error {
	k := e.K.Kit
	p.gear = k.AddIcon(ztheme.SidebarIcon("settings"))
	p.back = k.AddIcon(ztheme.ToolIcon("chevron-left"))
	p.open = k.AddIcon(ztheme.ToolIcon("message-circle"))
	p.badge = aiaccess.AddIcons(k, ztheme.LabelIcon)
	p.editor.Init(e)
	e.S.OnQuit(p, p.overview.Leave)
	e.S.OnLock(p, p.overview.Leave)
	return nil
}

// Closed also runs on an account change. The search and list of chat
// references must never follow the user into another account.
func (p *Page) Closed(e *screen.Env) {
	p.editor.Leave()
	p.overview.Leave(e.S)
	p.chooser = chooser{}
}

func (p *Page) Build(e *screen.Env, r screen.Rect) {
	s, a := e.S, e.Acct()
	if a == nil || r.Empty() {
		return
	}
	if s.AIChat != 0 && !a.AITarget(s.AIChat) {
		s.AIChat, s.AIList = 0, true
	}
	profile := e.K.Theme().Surface(theme.SurfacePane, e.K.Inactive())
	narrow := e.AINarrow(r.W)
	if narrow && s.Req.FocusSearch {
		s.AIList = true
	}
	if narrow && s.AIList {
		p.editor.Leave()
		p.overview.Leave(s)
		p.list(e, r, a)
		return
	}
	if !narrow {
		left := r
		w, _ := e.C().Size()
		left.W = min(e.Pt(max(260, min(340, e.ListWidth(float32(w))))), r.W-profile.Gutter-e.Pt(360))
		p.list(e, left, a)
		r.X += left.W + profile.Gutter
		r.W -= left.W + profile.Gutter
	}
	body, tb := pane(e, r, "ai detail", i18n.T("AI settings"))
	if narrow && tb.Item(p.back, i18n.T("Back to chats")).Clicked {
		s.AIList = true
		s.Touch()
	}
	if s.AIChat == 0 {
		p.editor.Leave()
		tb.Title()
		tb.End()
		p.overview.Build(e, body)
		return
	}
	p.overview.Leave(s)
	ch := a.Model.Chats.At(s.AIChat)
	p.chatHeader(e, &tb, a, ch)
	tb.End()
	p.editor.Build(e, body, a, ch)
}

// pane uses the same full-height columns and header as the conversation, leaving
// the scrollable body in window coordinates for the selected controls.
func pane(e *screen.Env, r screen.Rect, key, title string) (screen.Rect, rexui.Toolbar) {
	k, c := e.K.Kit, e.C()
	th := k.Theme()
	h := theme.Snap(th.Window.Toolbars[theme.ToolbarUnified].Height)
	theme.At(c, r.X, r.Y, r.W, r.H)
	c.NextFlags(base.Floating)
	k.NextSize(ui.Px(r.W), ui.Px(r.H))
	flat := rexui.FlatPane{Fill: rexui.Of(theme.Pane), Drag: h / k.Scale()}
	pc := rexui.BeginPaneCard(k, rexui.PaneCardOpts{Key: ui.HashString(c.ParentKey(), key), Flat: &flat})
	rexui.EndPaneCard(k, &pc)
	tb := rexui.BeginToolbar(k, key+" header", rexui.ToolbarOpts{
		Style: theme.ToolbarUnified, Title: title, ContentEdge: true, Header: [4]float32{r.X, r.Y, r.X + r.W, r.Y + h},
	})
	return screen.Rect{X: r.X, Y: r.Y + h, W: r.W, H: max(0, r.H-h-e.Pt(4))}, tb
}

func avatar(e *screen.Env, a *state.Account, ch model.Chat, size float32) {
	k := e.K.Kit
	img := screen.Avatar(k.Images(), a, ch.ID(), false, int32(e.Pt(size)))
	rexui.Avatar(k, model.S(a.Model.ChatName(ch)), rexui.AvatarOpts{Size: size, Image: img})
}

func (p *Page) chatHeader(e *screen.Env, tb *rexui.Toolbar, a *state.Account, ch model.Chat) {
	k := e.K.Kit
	tb.BeginCustom("ai target", ui.Pct(1))
	k.NextPadding(8, 0, 8, 0)
	k.NextGap(8)
	k.BeginContainer(ui.AxisX, ui.CrossCenter, "selection", ui.Pct(1), ui.Px(tb.Height()), 0)
	avatar(e, a, ch, 28)
	k.NextWidth(ui.TextSize(0).Strict(0))
	rexui.LabelBytes(k, a.Model.ChatName(ch), rexui.LabelOpts{Style: rexui.TextHeadline})
	if mode := aiaccess.ForChat(e, a, ch); mode != aiaccess.Off {
		p.badge.Draw(k, mode, mode.Label(e.C()))
	}
	k.EndContainer()
	tb.EndCustom()
	if tb.Item(p.open, i18n.T("Open chat")).Clicked {
		a.OpenChat(ch.Ref())
	}
}
