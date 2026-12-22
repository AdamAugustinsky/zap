package screen

import (
	"gonativeui/icon"
	"gonativeui/ui"
	"gonativeui/widget/base"
)

// IconSlot builds icon id centred in a slot of width pt, for icons above one
// another with text after them: symbols differ in width, and the text would
// start at another place in each row.
func IconSlot(k *base.Kit, id icon.ID, color uint32, pt float32) {
	c := k.Context()
	c.NextSize(ui.Px(k.Pt(pt)), ui.Children(1))
	c.NextAxis(ui.AxisX)
	c.NextCross(ui.CrossCenter)
	c.NextJustify(ui.JustifyCenter)
	c.Push(c.BoxKeyed(0, ui.KeyN(c.ParentKey(), 6900+uint64(id)), nil))
	k.Icon(id, color)
	c.Pop()
}
