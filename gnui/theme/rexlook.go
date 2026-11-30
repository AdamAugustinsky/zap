package theme

import (
	"gonativeui/rexui"
	gtheme "gonativeui/theme"
	"gonativeui/theme/rex"
)

// The stock look uses a neutral window and selections. Outgoing messages
// and primary actions carry Zap's green.
func init() {
	tuneRecipes()
	rexui.BubbleLook.Outgoing = rexui.OfAlpha(gtheme.Accent, ownTint, ownTintDark)
	rexui.BubbleLook.TextOut = rexui.Of(gtheme.Label)
	rexui.ChatRowLook.Selected = rexui.OfAlpha(gtheme.Label, 0.09, 0.12)
	rexui.ChatRowLook.TitleSelected = rexui.Of(gtheme.Label)
	rexui.ChatRowLook.PreviewSelected = rexui.Of(gtheme.Label2)
	// The selected filter has stronger contrast than an ordinary chip. Its
	// ink and fill follow the window's palette, including custom themes.
	on := &rexui.ToggleOnLook
	on.Fill = rexui.OfAlpha(gtheme.Label, 0.72, 0.72)
	on.Label = rexui.Of(gtheme.ControlBackground)
	on.FillPressed = rexui.OfAlpha(gtheme.Label, 0.84, 0.84)
	on.LabelPressed = on.Label

	rexui.SidebarLook.Symbol = rexui.Of(gtheme.Label2)
	rexui.SidebarLook.Sel = rexui.OfAlpha(gtheme.Label, 0.12, 0.17)
	rexui.SidebarLook.OnSel = rexui.Of(gtheme.Label)
	rexui.AvatarLook.Palette = []gtheme.Role{gtheme.Gray, gtheme.Accent, gtheme.Brown}

	// The titlebar tabs use the same neutral surfaces as the window.
	rexui.TintTabs(&rexui.TabsRecipes[rexui.TabsRex], rexui.TabsTint{
		Capsule: [2]uint32{0xE1E1DE, 0x2C2D2D}, CapsuleInactive: [2]uint32{0xDDDEDA, 0x292A2A},
		Pill: [2]uint32{0xFDFDFB, 0x393A3A}, PillInactive: [2]uint32{0xF9F9F7, 0x353636},
		Ink:  0x2A2C2B,
		Name: [2]uint32{0x595D5B, 0xAFB1AF}, Detail: [2]uint32{0x8F9390, 0x939694}, Chosen: [2]uint32{0x202221, 0xF0F1EE},
		Sep: [2]uint32{0x898D89, 0xB7BAB7},
	})
}

// tuneRecipes puts T's values into Rex's recipes: the bubbles and the chat
// rows on Zap's grid, their corners the radius their contents nest in
// (space.go, tune.go).
func tuneRecipes() {
	b := &rexui.BubbleLook
	b.PadX, b.PadY, b.RowGap = T.BubblePadX, T.BubblePadY, T.RowGap
	b.Radius, b.CodeRadius = T.BubbleRadius, Nested()
	rexui.ChatRowLook.Pad, rexui.ChatRowLook.Gap = T.ListRowPad, T.ListRowGap
}

// tuneMetrics puts T's into th: the panes on the grid, concentric with the
// window, and the five durations, which Rex's components follow (hover,
// fades, the panes' focus dimming).
func tuneMetrics(th *gtheme.Theme) {
	th.SetPaneGrid(T.PaneInset, T.PaneGutter)
	th.SetDurations(gtheme.Durations{Micro: T.DurMicro, Short: T.DurShort, Standard: T.DurStandard, Long: T.DurLong, ExitScale: T.ExitScale})
}

// Outgoing bubbles keep a sage tint in both appearances.
const ownTint, ownTintDark = 0.13, 0.18

// Rex is Zap's stock theme. The field is warm grey in light mode and
// charcoal in dark mode. Standard macOS label and separator roles keep
// their system contrast.
func Rex() *gtheme.Theme {
	th := rex.ThemeWithField(field)
	tuneMetrics(th)
	d := &th.Roles[1]
	th.Dark.Background, th.Dark.Surface, th.Dark.SurfaceRaised = darkField, darkPane, darkRaised
	th.Light.Background = lightField
	th.Roles[0][gtheme.Field], d[gtheme.Field] = lightField, darkField
	// a pane and what is raised over it are the dark field's surfaces
	d[gtheme.Pane], d[gtheme.Raised] = darkPane, darkRaised

	th.SetAccent(accentLight, accentDark)
	// Text-entry rings sit outside the field, on the pane or group box.
	th.Roles[0][gtheme.FocusRing] = gtheme.WithAlpha(accentLight, 0.72)
	d[gtheme.FocusRing] = gtheme.WithAlpha(accentDark, 0.64)
	th.Roles[0][gtheme.Link], d[gtheme.Link] = 0x375F50FF, 0xB1CBBDFF
	return th
}

// The primary accent is deep pine on light surfaces and sage on dark ones.
const accentLight, accentDark = 0x416650FF, 0x90AF9AFF

// Accent is Zap's own accent, in dark or in light: what a space without a
// colour of its own shows (the spaces' crossfade goes through it).
func Accent(dark bool) uint32 {
	if dark {
		return accentDark
	}
	return accentLight
}

// The fields' base colours (the Field role: rings and backdrops drawn on
// it), and the dark panes'.
const (
	lightField = 0xEAEAE7FF
	darkField  = 0x1C1D1DFF
	darkPane   = 0x262727FF
	darkRaised = 0x303131FF
)

// Only the top edge lifts slightly. Unfocused glass sits on the same
// neutral field as the focused pane.
var field = rex.FieldColors{
	Light: []rex.FieldStop{
		{Y: 0, Mid: 0xF2F2F0, Left: 0xF2F2F0, Right: 0xF2F2F0},
		{Y: 80, Mid: 0xEAEAE7, Left: 0xEAEAE7, Right: 0xEAEAE7},
	},
	Dark: []rex.FieldStop{
		{Y: 0, Mid: 0x252626, Left: 0x252626, Right: 0x252626},
		{Y: 80, Mid: 0x1C1D1D, Left: 0x1C1D1D, Right: 0x1C1D1D},
	},
	DarkGlass: 0x2D2E2E,
	Scrim:     [2]uint32{0xEBEBE8, 0x1C1D1D},
}
