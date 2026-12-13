// Package receipt presents the delivery state of an outgoing WhatsApp message.
package receipt

import (
	"gonativeui/icon"
	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/abi"
	"zapfast/i18n"
	ztheme "zapfast/theme"
)

// Display masks direct read receipts when the account turns them off.
// Played receipts and group reads stay visible.
func Display(status abi.Delivery, kind abi.ChatKind, receiptsOff bool) abi.Delivery {
	if status == abi.DeliveryRead && kind == abi.ChatKindDirect && receiptsOff {
		return abi.DeliveryDelivered
	}
	return status
}

// Ink colours a mark on a surface with its own metadata and read colours.
func Ink(k *base.Kit, status abi.Delivery, normal, read uint32) uint32 {
	switch status {
	case abi.DeliveryRead, abi.DeliveryPlayed:
		return read
	case abi.DeliveryFailed:
		return rexui.DangerText.RGBA(k.Theme())
	default:
		return normal
	}
}

// Name is the accessible name of the displayed delivery state.
func Name(status abi.Delivery) string {
	switch status {
	case abi.DeliveryPending:
		return i18n.T("Sending…")
	case abi.DeliverySent:
		return i18n.T("Sent")
	case abi.DeliveryDelivered:
		return i18n.T("Delivered")
	case abi.DeliveryRead:
		return i18n.T("Read")
	case abi.DeliveryPlayed:
		return i18n.T("Played")
	case abi.DeliveryFailed:
		return i18n.T("Not sent")
	}
	return ""
}

// Icons holds one window's delivery-mark glyphs.
type Icons struct{ check, clock, failed icon.ID }

func AddIcons(k *base.Kit) Icons {
	return Icons{
		check:  k.AddIcon(ztheme.TickIcon("check")),
		clock:  k.AddIcon(ztheme.TickIcon("clock")),
		failed: k.AddIcon(ztheme.TickIcon("circle-alert")),
	}
}

func (ic Icons) glyph(status abi.Delivery) (id icon.ID, double bool) {
	switch status {
	case abi.DeliveryPending:
		return ic.clock, false
	case abi.DeliveryFailed:
		return ic.failed, false
	case abi.DeliveryDelivered, abi.DeliveryRead, abi.DeliveryPlayed:
		return ic.check, true
	default:
		return ic.check, false
	}
}

// Width measures the mark as drawn, including the second check's offset.
func (ic Icons) Width(k *base.Kit, status abi.Delivery) float32 {
	if status == abi.DeliveryNone {
		return 0
	}
	id, double := ic.glyph(status)
	w, _ := k.IconSize(id)
	if double {
		w += theme.Snap(w * ztheme.TickStep)
	}
	return w
}

// Draw builds the mark. A heading that already names the state can pass an
// empty label to keep the glyph decorative for assistive technology.
func (ic Icons) Draw(k *base.Kit, status abi.Delivery, ink uint32, label string) {
	if status == abi.DeliveryNone {
		return
	}
	c := k.Context()
	id, double := ic.glyph(status)
	w, h := k.IconSize(id)
	if label != "" {
		c.NextRole(ui.RoleImage)
		c.NextSemName(label)
	}
	c.NextSize(ui.Px(ic.Width(k, status)), ui.Px(h))
	c.Push(c.Box(0, "delivery mark"))
	k.Icon(id, ink)
	if double {
		c.NextAnchor(ui.AnchorLeft, theme.Snap(w*ztheme.TickStep), 0)
		c.NextSize(ui.Px(w), ui.Px(h))
		c.Push(c.Box(0, "second check"))
		k.Icon(id, ink)
		c.Pop()
	}
	c.Pop()
}
