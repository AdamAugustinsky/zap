package theme

import (
	"runtime"

	"gonativeui/icon"
	"gonativeui/rexui"
	gtheme "gonativeui/theme"
)

// Every icon Zap draws comes from this file: one family (SF Symbols on macOS,
// Lucide elsewhere) in the sizes below. Screens ask for an icon by its Lucide
// name and by its role, never by a point size or a spec of their own: two
// families, or two sizes, in one row do not line up. TestOneIconFamily (ui)
// fails on an icon made anywhere else and on a name missing from glyphs, and
// TestIconsMatch (here) on a symbol macOS lacks or draws at another size.
//
// The roles, smallest first:
//   - MiniIcon: a mark on another mark (a timer on an avatar, a chip's
//     chevron, the pin in a bubble's foot).
//   - SmallIcon: an indicator in a row's text (a pin, a muted bell, a call's
//     direction) and a small button beside text (a strip's close).
//   - LabelIcon: beside a label, in a button or a line of body text.
//   - RowIcon: a control or a mark in a row of its own (a player's play, a
//     picker's tab, a poll's circle).
//   - ToolIcon: an item of a toolbar, a title row, a composer or a call's
//     controls. SidebarIcon is a sidebar row's.
//   - CardIcon: what a card or a tile is (a document, a failed photo).
//   - PanelIcon: a side panel's empty state, a stage's play button.
//   - HeroIcon: a page's empty state.

// size is a role's size: an SF Symbol's points, scale and weight, whose round
// symbols are as wide as pt (a quarter more at the large scale), and the side
// of the Lucide box that draws as large.
type size struct {
	pt, lucide, weight float32
	scale              icon.Scale
}

var (
	sizeMini  = size{pt: 9, lucide: 10, weight: 0.4}
	sizeSmall = size{pt: 11, lucide: gtheme.SmallIconPt, weight: gtheme.SmallIconWeight}
	sizeLabel = size{pt: 13, lucide: 14}
	sizeRow   = size{pt: 15, lucide: 16}
	sizeCard  = size{pt: 20, lucide: 21}
	sizePanel = size{pt: 26, lucide: 28}
	sizeHero  = size{pt: 36, lucide: 38}
)

func (sz size) of(name string) icon.Spec {
	g := glyphOf(name)
	if g.symbol != "" && runtime.GOOS == "darwin" {
		return icon.Spec{Symbol: g.symbol, Fallback: g.fallback, Pt: sz.pt, Weight: sz.weight, Scale: sz.scale}
	}
	return icon.Spec{Lucide: name, Fill: g.fill, Fallback: g.fallback, Pt: sz.lucide, Weight: sz.weight}
}

// MiniIcon is name as a mark on another mark.
func MiniIcon(name string) icon.Spec { return sizeMini.of(name) }

// SmallIcon is name at the small size, as heavy as the text it sits in.
func SmallIcon(name string) icon.Spec { return sizeSmall.of(name) }

// LabelIcon is name beside a label.
func LabelIcon(name string) icon.Spec { return sizeLabel.of(name) }

// RowIcon is name as a row's own control or mark.
func RowIcon(name string) icon.Spec { return sizeRow.of(name) }

// ToolIcon is name as a toolbar's item.
func ToolIcon(name string) icon.Spec {
	if g := glyphOf(name); g.symbol != "" && runtime.GOOS == "darwin" {
		return rexui.ToolbarSymbol(g.symbol, g.fallback)
	}
	return rexui.ToolbarIcon(name, 0)
}

// SidebarIcon matches the body text beside the symbol in a sidebar row.
func SidebarIcon(name string) icon.Spec {
	return ToolIcon(name).In(icon.StyleBody, icon.ScaleMedium)
}

// CardIcon is name as what a card or a tile shows.
func CardIcon(name string) icon.Spec { return sizeCard.of(name) }

// PanelIcon is name in a side panel's empty state or over a stage.
func PanelIcon(name string) icon.Spec { return sizePanel.of(name) }

// HeroIcon is name in a page's empty state.
func HeroIcon(name string) icon.Spec { return sizeHero.of(name) }

// BrandIcons are the AI agents' own marks, as large as the role's icons.
func BrandIcons(role func(name string) icon.Spec) (claude, codex icon.Spec) {
	sp := role("terminal")
	pt := sp.Pt
	if sp.Scale == icon.ScaleLarge {
		pt *= 1.25
	}
	return icon.ClaudeCode(pt), icon.Codex(pt)
}

// glyph is an icon's SF Symbol, the rune drawn where a system lacks it, and
// whether Lucide's outline is filled to match a filled symbol.
type glyph struct {
	symbol   string
	fallback rune
	fill     bool
}

// Symbol is the SF Symbol of name, for a native menu's item; "" for a name
// Zap does not have.
func Symbol(name string) string { return glyphs[name].symbol }

// glyphOf is name's glyph. A name missing from glyphs would be drawn in the
// other family, so a development build stops at it; a released one draws it.
func glyphOf(name string) glyph {
	g, ok := glyphs[name]
	if !ok && strictIcons {
		panic("theme: no glyph for the icon " + name + ": add it to glyphs (icons.go)")
	}
	return g
}

// glyphs is every icon Zap has, by its name on lucide.dev.
var glyphs = map[string]glyph{
	"app-window":           {symbol: "macwindow", fallback: '▢'},
	"archive":              {symbol: "archivebox", fallback: '▤'},
	"archive-restore":      {symbol: "archivebox", fallback: '▤'},
	"arrow-down":           {symbol: "arrow.down", fallback: '↓'},
	"arrow-up":             {symbol: "arrow.up", fallback: '↑'},
	"at-sign":              {symbol: "at", fallback: '@'},
	"ban":                  {symbol: "nosign", fallback: '⊘'},
	"bell":                 {symbol: "bell", fallback: '♢'},
	"bell-off":             {symbol: "bell.slash", fallback: '♢'},
	"book":                 {symbol: "book", fallback: '▯'},
	"briefcase":            {symbol: "briefcase", fallback: '▤'},
	"calendar":             {symbol: "calendar", fallback: '▦'},
	"camera":               {symbol: "camera", fallback: '◉'},
	"chart-column":         {symbol: "chart.bar", fallback: '▥'},
	"check":                {symbol: "checkmark", fallback: '✓'},
	"chevron-down":         {symbol: "chevron.down", fallback: '▾'},
	"chevron-left":         {symbol: "chevron.left", fallback: '‹'},
	"chevron-right":        {symbol: "chevron.right", fallback: '›'},
	"circle":               {symbol: "circle", fallback: '○'},
	"circle-alert":         {symbol: "exclamationmark.circle", fallback: '!'},
	"circle-arrow-down":    {symbol: "arrow.down.circle", fallback: '↓'},
	"circle-check":         {symbol: "checkmark.circle", fallback: '✓'},
	"circle-play":          {symbol: "play.circle", fallback: '▸'},
	"circle-user":          {symbol: "person.crop.circle", fallback: '○'},
	"clipboard-copy":       {symbol: "doc.on.clipboard", fallback: '❏'},
	"clock":                {symbol: "clock", fallback: '◷'},
	"columns-2":            {symbol: "rectangle.split.2x1", fallback: '◫'},
	"copy":                 {symbol: "doc.on.doc", fallback: '❏'},
	"download":             {symbol: "square.and.arrow.down", fallback: '↓'},
	"ellipsis":             {symbol: "ellipsis", fallback: '…'},
	"eraser":               {symbol: "eraser", fallback: '▱'},
	"external-link":        {symbol: "arrow.up.right.square", fallback: '↗'},
	"file-text":            {symbol: "doc.text", fallback: '▤'},
	"flame":                {symbol: "flame", fallback: '♨'},
	"folder":               {symbol: "folder", fallback: '▢'},
	"folder-open":          {symbol: "folder", fallback: '▢'},
	"folder-plus":          {symbol: "folder.badge.plus", fallback: '▢'},
	"forward":              {symbol: "arrowshape.turn.up.right", fallback: '→'},
	"gamepad-2":            {symbol: "gamecontroller", fallback: '◇'},
	"gauge":                {symbol: "gauge.with.dots.needle.67percent", fallback: '◔'},
	"globe":                {symbol: "globe", fallback: '◍'},
	"graduation-cap":       {symbol: "graduationcap", fallback: '▵'},
	"grip-horizontal":      {symbol: "line.3.horizontal", fallback: '≡'},
	"hammer":               {symbol: "hammer", fallback: '⚒'},
	"hash":                 {symbol: "number", fallback: '#'},
	"heart":                {symbol: "heart", fallback: '♡'},
	"heart-off":            {symbol: "heart.slash", fallback: '♡'},
	"history":              {symbol: "clock.arrow.circlepath", fallback: '◷'},
	"house":                {symbol: "house", fallback: '⌂'},
	"image":                {symbol: "photo", fallback: '▧'},
	"info":                 {symbol: "info.circle", fallback: 'ⓘ'},
	"keyboard":             {symbol: "keyboard", fallback: '⌨'},
	"layers":               {symbol: "square.stack", fallback: '▤'},
	"layout-grid":          {symbol: "square.grid.2x2", fallback: '▦'},
	"leaf":                 {symbol: "leaf", fallback: '❧'},
	"link":                 {symbol: "link", fallback: '∞'},
	"list":                 {symbol: "list.bullet", fallback: '≡'},
	"lock":                 {symbol: "lock", fallback: '▣'},
	"lock-open":            {symbol: "lock.open", fallback: '▢'},
	"log-out":              {symbol: "rectangle.portrait.and.arrow.right", fallback: '→'},
	"map":                  {symbol: "map", fallback: '▱'},
	"map-pin":              {symbol: "mappin.and.ellipse", fallback: '⌖'},
	"maximize-2":           {symbol: "arrow.up.left.and.arrow.down.right", fallback: '↗'},
	"message-circle":       {symbol: "bubble.left", fallback: '◯'},
	"message-square-text":  {symbol: "text.bubble", fallback: '◯'},
	"messages-square":      {symbol: "bubble.left.and.bubble.right", fallback: '◯'},
	"mic":                  {symbol: "mic", fallback: '♪'},
	"mic-off":              {symbol: "mic.slash", fallback: '♪'},
	"minimize-2":           {symbol: "arrow.down.right.and.arrow.up.left", fallback: '↙'},
	"minus":                {symbol: "minus", fallback: '−'},
	"moon":                 {symbol: "moon", fallback: '☾'},
	"music":                {symbol: "music.note", fallback: '♪'},
	"palette":              {symbol: "paintpalette", fallback: '◉'},
	"panel-left":           {symbol: "sidebar.left", fallback: '◧'},
	"paperclip":            {symbol: "paperclip", fallback: '∞'},
	"pause":                {symbol: "pause.fill", fallback: '‖', fill: true},
	"paw-print":            {symbol: "pawprint", fallback: '❖'},
	"pencil":               {symbol: "pencil", fallback: '✎'},
	"phone":                {symbol: "phone", fallback: '☎'},
	"phone-forwarded":      {symbol: "phone.badge.plus", fallback: '☎'},
	"phone-incoming":       {symbol: "phone.arrow.down.left", fallback: '☎'},
	"phone-missed":         {symbol: "phone.arrow.down.left", fallback: '☎'},
	"phone-off":            {symbol: "phone.down", fallback: '☎'},
	"phone-outgoing":       {symbol: "phone.arrow.up.right", fallback: '☎'},
	"picture-in-picture-2": {symbol: "pip", fallback: '▣'},
	"pin":                  {symbol: "pin", fallback: '•'},
	"pin-off":              {symbol: "pin.slash", fallback: '•'},
	"plane":                {symbol: "airplane", fallback: '✈'},
	"play":                 {symbol: "play.fill", fallback: '▶', fill: true},
	"plus":                 {symbol: "plus", fallback: '+'},
	"reply":                {symbol: "arrowshape.turn.up.left", fallback: '↩'},
	"rotate-ccw-square":    {symbol: "rotate.left", fallback: '↺'},
	"rotate-cw":            {symbol: "arrow.clockwise", fallback: '↻'},
	"rotate-cw-square":     {symbol: "rotate.right", fallback: '↻'},
	"search":               {symbol: "magnifyingglass", fallback: '⌕'},
	"settings":             {symbol: "gearshape", fallback: '⚙'},
	"shield":               {symbol: "hand.raised", fallback: '◇'},
	"shopping-bag":         {symbol: "bag", fallback: '▯'},
	"shopping-cart":        {symbol: "cart", fallback: '▱'},
	"smartphone":           {symbol: "iphone", fallback: '▯'},
	"smile":                {symbol: "face.smiling", fallback: '☺'},
	"smile-plus":           {symbol: "face.smiling", fallback: '☺'},
	"sparkles":             {symbol: "sparkles", fallback: '✦'},
	"star":                 {symbol: "star", fallback: '☆'},
	"star-off":             {symbol: "star.slash", fallback: '☆'},
	"sun":                  {symbol: "sun.max", fallback: '☀'},
	"sun-moon":             {symbol: "circle.lefthalf.filled", fallback: '◐'},
	"tag":                  {symbol: "tag", fallback: '◈'},
	"terminal":             {symbol: "terminal", fallback: '▷'},
	"timer":                {symbol: "timer", fallback: '◷'},
	"trash-2":              {symbol: "trash", fallback: '×'},
	"user":                 {symbol: "person.crop.circle", fallback: '○'},
	"user-plus":            {symbol: "person.badge.plus", fallback: '○'},
	"users":                {symbol: "person.2", fallback: '○'},
	"video":                {symbol: "video", fallback: '▸'},
	"video-off":            {symbol: "video.slash", fallback: '▸'},
	"volume-2":             {symbol: "speaker.wave.2", fallback: '♪'},
	"volume-x":             {symbol: "speaker.slash", fallback: '♪'},
	"wand-sparkles":        {symbol: "wand.and.stars", fallback: '✦'},
	"x":                    {symbol: "xmark", fallback: '×'},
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
