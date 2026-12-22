package theme

import (
	"runtime"

	"gonativeui/icon"
	"gonativeui/rexui"
	gtheme "gonativeui/theme"
)

// Zap names its icons as on lucide.dev. On macOS, toolbar controls use
// the corresponding SF Symbols. The rest use Lucide (go-native-ui D96) in
// the framework's three sizes (gonativeui/theme: SmallIconPt, ToolIconPt,
// LargeIconPt, pressed in HitSmall, HitTool, HitLarge):
//   - SmallIcon: an indicator in a row's text (a pin, a muted bell, an @,
//     a call's direction) and a small button beside text (a strip's close,
//     the hints' keyboard).
//   - ToolIcon: a toolbar's or a pane's title row's item, Back
//     and Close.
//   - LargeIcon: the composer's tools, on plates as tall as its field.
//
// An icon in a button with a label is the label's size, beside it.

// SmallIcon is name at the small size, as heavy as the text it sits in.
func SmallIcon(name string) icon.Spec {
	s := icon.Lucide(name).Size(gtheme.SmallIconPt)
	s.Weight = gtheme.SmallIconWeight
	return s
}

// ToolIcon is name as a toolbar's item.
func ToolIcon(name string) icon.Spec {
	if runtime.GOOS == "darwin" {
		if sym, ok := toolbarSymbols[name]; ok {
			return rexui.ToolbarSymbol(sym.name, sym.fallback)
		}
	}
	return rexui.ToolbarIcon(name, 0)
}

// SidebarIcon matches the body text beside the symbol in a sidebar row.
func SidebarIcon(name string) icon.Spec {
	return ToolIcon(name).In(icon.StyleBody, icon.ScaleMedium)
}

// The fallback is used only on older systems missing a particular symbol.
var toolbarSymbols = map[string]struct {
	name     string
	fallback rune
}{
	"layout-grid":          {"square.grid.2x2", '▦'},
	"palette":              {"paintpalette", '◉'},
	"bell":                 {"bell", '♢'},
	"shield":               {"hand.raised", '◇'},
	"download":             {"arrow.down.circle", '↓'},
	"user":                 {"person.crop.circle", '○'},
	"message-circle":       {"bubble.left.and.bubble.right", '◯'},
	"phone":                {"phone", '☎'},
	"phone-off":            {"phone.down", '☎'},
	"video":                {"video", '▸'},
	"search":               {"magnifyingglass", '⌕'},
	"ellipsis":             {"ellipsis", '…'},
	"chevron-left":         {"chevron.left", '‹'},
	"sparkles":             {"sparkles", '✦'},
	"star":                 {"star", '☆'},
	"settings":             {"gearshape", '⚙'},
	"archive":              {"archivebox", '▤'},
	"lock":                 {"lock", '▣'},
	"panel-left":           {"sidebar.left", '◧'},
	"columns-2":            {"rectangle.split.2x1", '◫'},
	"minimize-2":           {"arrow.down.right.and.arrow.up.left", '↙'},
	"plus":                 {"plus", '+'},
	"keyboard":             {"keyboard", '⌨'},
	"picture-in-picture-2": {"pip", '▣'},
	"x":                    {"xmark", '×'},
	"smile":                {"face.smiling", '☺'},
	"mic":                  {"mic", '♪'},
	"arrow-up":             {"arrow.up", '↑'},
	"check":                {"checkmark", '✓'},
	"trash-2":              {"trash", '×'},
	"info":                 {"info.circle", 'ⓘ'},
	"pin":                  {"pin", '•'},
	"folder":               {"folder", '▢'},
	"copy":                 {"doc.on.doc", '❏'},
	"external-link":        {"arrow.up.right.square", '↗'},
	"forward":              {"arrowshape.turn.up.right", '→'},
	"reply":                {"arrowshape.turn.up.left", '↩'},
	"pencil":               {"pencil", '✎'},
	"image":                {"photo", '▧'},
}

// TickIcon is name as a message's delivery mark: as tall as the metadata it
// ends and as heavy (semibold, as the time's figures read). A pair of checks
// overlaps by TickStep of a check's width.
func TickIcon(name string) icon.Spec {
	s := icon.Lucide(name).Size(TickPt)
	s.Weight = 0.45
	return s
}

// TickPt is the delivery marks' size, a Lucide box whose check is two
// thirds of it (SF's 10 pt check drew about as wide); TickStep how far the
// second check of a pair sits from the first, as a share of the box.
const (
	TickPt   = 14
	TickStep = 0.3
)

// LargeIcon is name at the composer's size.
func LargeIcon(name string) icon.Spec { return icon.Lucide(name).Size(gtheme.LargeIconPt) }
