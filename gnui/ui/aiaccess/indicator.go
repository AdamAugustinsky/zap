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
	switch {
	case !ok:
		return Off
	case !g.Write:
		return read
	case !g.Auto:
		return approve
	default:
		return reply
	}
}

// Label describes the badge for tooltips and assistive technologies.
func (m Mode) Label(c *ui.Context) string {
	var access string
	switch m {
	case read:
		access = i18n.T("Read only")
	case approve:
		access = i18n.T("Reply with approval")
	case reply:
		access = i18n.T("Read and reply")
	default:
		return ""
	}
	return c.Fmt().Str(i18n.T("AI access")).Str(" · ").Str(access).String()
}

type Icons struct {
	claude, codex, paper, pen icon.ID
	pt                        float32
}

func AddIcons(k *base.Kit, pt float32) Icons {
	return Icons{
		claude: k.AddIcon(icon.ClaudeCode(pt)),
		codex:  k.AddIcon(icon.Codex(pt)),
		paper:  k.AddIcon(icon.Lucide("file-text").Size(pt)),
		pen:    k.AddIcon(icon.Lucide("pencil").Size(pt)),
		pt:     pt,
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
	claude, codex := uint32(0xa94c2fff), uint32(0x5140b4ff)
	if r.Dark() {
		claude, codex = 0xf49a7cff, 0xb3a7ffff
	}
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
