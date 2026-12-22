package aiaccess

import (
	"time"

	"gonativeui/icon"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/agent"
	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	ztheme "zapfast/theme"
	"zapfast/ui/screen"
)

// Mode describes the AI access currently available in a chat.
type Mode uint8

const (
	Off Mode = iota
	read
	approve
	reply
)

// Grant schedules a redraw when a visible permission expires, even if the
// window is idle. The account checks the same deadline as the agent.
func Grant(e *screen.Env, a *state.Account, jid []byte) (agent.Grant, bool) {
	g, ok := a.AIGrant(jid)
	if ok && g.Expires != 0 {
		e.C().WakeIn(int64(time.Unix(g.Expires, 0).Sub(e.S.Now())))
	}
	return g, ok
}

func ForChat(e *screen.Env, a *state.Account, ch model.Chat) Mode {
	if !e.S.Settings.AIAccess || ch.Locked() {
		return Off
	}
	g, ok := Grant(e, a, ch.ID())
	if !ok {
		return Off
	}
	return grantMode(g)
}

func grantMode(g agent.Grant) Mode {
	switch {
	case !g.Write:
		return read
	case !g.Auto:
		return approve
	default:
		return reply
	}
}

// Status distinguishes a saved but paused permission from an ungranted
// chat. Only an effective grant should display the provider badge.
func Status(e *screen.Env, a *state.Account, ch model.Chat) (Mode, string) {
	mode := ForChat(e, a, ch)
	if !e.S.Settings.AIAccess && !ch.Locked() {
		if _, ok := Grant(e, a, ch.ID()); ok {
			return Off, i18n.T("Paused")
		}
	}
	return mode, mode.Summary()
}

// Summary names the permission without its section title.
func (m Mode) Summary() string {
	switch m {
	case read:
		return i18n.T("Read only")
	case approve:
		return i18n.T("Reply with approval")
	case reply:
		return i18n.T("Read and reply")
	default:
		return i18n.T("Off")
	}
}

// Label describes the badge for tooltips and assistive technologies.
func (m Mode) Label(c *ui.Context) string {
	if m == Off {
		return ""
	}
	return c.Fmt().Str(i18n.T("AI access")).Str(" · ").Str(m.Summary()).String()
}

// BrandColors returns the Claude Code and Codex tints for this appearance.
func BrandColors(r *theme.Resolved) (claude, codex uint32) {
	if r.Dark() {
		return 0xf49a7cff, 0xb3a7ffff
	}
	return 0xa94c2fff, 0x5140b4ff
}

type Icons struct {
	claude, codex, paper, pen icon.ID
	pt                        float32
}

// AddIcons adds the badge's icons at a role's size: ztheme.LabelIcon, or
// ztheme.SmallIcon beside small text.
func AddIcons(k *base.Kit, role func(name string) icon.Spec) Icons {
	claude, codex := ztheme.BrandIcons(role)
	return Icons{
		claude: k.AddIcon(claude),
		codex:  k.AddIcon(codex),
		paper:  k.AddIcon(role("file-text")),
		pen:    k.AddIcon(role("pencil")),
		pt:     claude.Pt,
	}
}

func (ic Icons) Draw(k *base.Kit, mode Mode, label string) {
	c, r := k.Context(), k.Theme()
	h := k.Pt(ic.pt + 3)
	c.NextAxis(ui.AxisX)
	c.NextCross(ui.CrossCenter)
	c.NextGap(k.Pt(theme.Space1))
	c.NextPadding(k.Pt(4), 0, k.Pt(4), 0)
	c.NextSize(ui.Children(1), ui.Px(h))
	c.NextRadius(h / 2)
	c.NextBG(theme.MixRGBA(r.Colors[theme.Window], r.Colors[theme.Label], 0.10))
	badge := c.Box(ui.DrawBackground, "ai-access-indicator")
	c.Push(badge)
	claude, codex := BrandColors(r)
	k.Icon(ic.claude, claude)
	k.Icon(ic.codex, codex)
	permission := ic.paper
	if mode != read {
		permission = ic.pen
	}
	k.Icon(permission, r.Colors[theme.Label])
	c.Pop()
	// The badge is passive so a click still reaches the chat row or header.
	c.NativeTooltip(badge, label)
}
