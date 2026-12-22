package theme

import (
	"runtime"

	"gonativeui/icon"
	"gonativeui/rexui"
	gtheme "gonativeui/theme"
	"gonativeui/theme/rex"
)

// Match AppKit's control recipes before creating any windows or icon atlases.
// Zap keeps its green accent, per-space tints and outgoing bubble treatment.
func init() {
	if runtime.GOOS == "darwin" {
		icon.UseSystemSymbols()
		rexui.UseAppKitControls()
	}
	tuneRecipes()
	rexui.BubbleLook.Outgoing = rexui.OfAlpha(gtheme.Accent, ownTint, ownTintDark)
	rexui.BubbleLook.TextOut = rexui.Of(gtheme.Label)
	rexui.ChatRowLook.Selected = rexui.OfAlpha(gtheme.Label, 0.09, 0.12)
	rexui.ChatRowLook.TitleSelected = rexui.Of(gtheme.Label)
	rexui.ChatRowLook.PreviewSelected = rexui.Of(gtheme.Label2)
	// The focused source-list selection follows the same contrast pair
	// as the rest of the window, including a user's custom space colour.
	rexui.SidebarLook.Sel = rexui.Of(gtheme.Accent)
	// Every symbol sits centred in the icon column, whatever its width, so
	// the titles beside them start at one place.
	rexui.SidebarLook.DotW = 100
	rexui.AvatarLook.Palette = []gtheme.Role{gtheme.Gray, gtheme.Accent, gtheme.Brown}

	// The titlebar tabs use the same neutral surfaces as the window.
	rexui.TintTabs(&rexui.TabsRecipes[rexui.TabsRex], rexui.TabsTint{
		Capsule: [2]uint32{0xE1E1E1, 0x2C2D2D}, CapsuleInactive: [2]uint32{0xDDDEDA, 0x292A2A},
		Pill: [2]uint32{0xFFFFFF, 0x393A3A}, PillInactive: [2]uint32{0xF9F9F7, 0x353636},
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

// Outgoing bubbles keep a green tint in both appearances.
const ownTint, ownTintDark = 0.15, 0.28

// Rex is Zap's stock theme. The content and sidebar follow the measured
// AppKit window colours. Standard labels and separators retain their contrast.
func Rex() *gtheme.Theme {
	th := rex.ThemeWithField(field)
	if runtime.GOOS == "darwin" {
		th.Corners = gtheme.CornersContinuous
	}
	tuneMetrics(th)
	d := &th.Roles[1]
	th.Dark.Background, th.Dark.Surface, th.Dark.SurfaceRaised = darkField, darkPane, darkRaised
	th.Light.Background = lightField
	th.Roles[0][gtheme.Field], d[gtheme.Field] = lightField, darkField
	// a pane and what is raised over it are the dark field's surfaces
	d[gtheme.Pane], d[gtheme.Raised] = darkPane, darkRaised

	th.SetAccent(accentLight, accentDark)
	// Text-entry rings sit outside the field, on the pane or group box.
	th.Roles[0][gtheme.FocusRing] = 0x007D46FF
	d[gtheme.FocusRing] = gtheme.WithAlpha(accentDark, 0.64)
	th.Roles[0][gtheme.Link], d[gtheme.Link] = 0x006D40FF, 0x78E3AEFF
	return th
}

// The primary accent is green in both appearances.
const accentLight, accentDark = 0x008549FF, 0x30D885FF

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
	lightField = 0xECECECFF
	darkField  = 0x282829FF
	darkPane   = 0x1E1E1EFF
	darkRaised = 0x303131FF
)

// Opaque fallback for windows without hosted materials.
var field = rex.FieldColors{
	Light: []rex.FieldStop{
		{Y: 0, Mid: 0xECECEC, Left: 0xECECEC, Right: 0xECECEC},
		{Y: 80, Mid: 0xECECEC, Left: 0xECECEC, Right: 0xECECEC},
	},
	Dark: []rex.FieldStop{
		{Y: 0, Mid: 0x282829, Left: 0x282829, Right: 0x282829},
		{Y: 80, Mid: 0x282829, Left: 0x282829, Right: 0x282829},
	},
	DarkGlass: 0x2D2E2E,
	Scrim:     [2]uint32{0xECECEC, 0x282829},
}
