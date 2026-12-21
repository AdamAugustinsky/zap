package chatlist

import (
	"gonativeui/ui"

	"zapfast/i18n"
	"zapfast/state"
	"zapfast/ui/screen"
)

// Quiet hours in the folders' and chats' menus (state/quiet.go): the
// presets, the period set in Settings when it is none of them, WhatsApp's
// mute too, and taking them away.

// quietItems is the Quiet hours submenu of folder (chat nil) or chat.
func quietItems(a *state.Account, folder string, chat []byte) []ui.MenuItem {
	q, set := a.QuietOf(folder, chat)
	names := screen.QuietPresetNames()
	var out []ui.MenuItem
	custom := set
	for i, p := range state.QuietPresets {
		it := ui.MenuItem{ID: miQuiet + i, Title: names[i] + " (" + screen.QuietLine(p) + ")"}
		if set && q.SamePeriod(p) {
			it.Mark, custom = ui.MarkOn, false
		}
		out = append(out, it)
	}
	if custom {
		out = append(out, ui.MenuItem{ID: miQuietEdit, Title: screen.QuietLine(q), Mark: ui.MarkOn})
	}
	out = append(out, ui.MenuSeparator)
	phone := ui.MenuItem{ID: miQuietPhone, Title: i18n.T("Mute on WhatsApp too"), Disabled: !set}
	if set && q.MuteOnPhone {
		phone.Mark = ui.MarkOn
	}
	out = append(out, phone, ui.MenuItem{ID: miQuietEdit, Title: i18n.T("Edit in Settings…")})
	if set {
		out = append(out, ui.MenuItem{ID: miQuietOff, Title: i18n.T("No quiet hours")})
	}
	return out
}

// quietMenuItem is the Quiet hours item of folder's or chat's menu.
func quietMenuItem(a *state.Account, folder string, chat []byte) ui.MenuItem {
	return ui.MenuItem{Title: i18n.T("Quiet hours"), Symbol: "moon", Icon: "moon", Sub: quietItems(a, folder, chat)}
}

// quietAct does what the Quiet hours submenu chose; it reports whether item
// was one of its own.
func quietAct(e *screen.Env, a *state.Account, folder string, chat []byte, item int) bool {
	q, set := a.QuietOf(folder, chat)
	switch {
	case item >= miQuiet && item < miQuiet+len(state.QuietPresets):
		p := state.QuietPresets[item-miQuiet]
		p.MuteOnPhone = set && q.MuteOnPhone
		a.SetQuiet(folder, chat, p)
	case item == miQuietPhone && set:
		q.MuteOnPhone = !q.MuteOnPhone
		a.SetQuiet(folder, chat, q)
	case item == miQuietOff:
		a.ClearQuiet(folder, chat)
	case item == miQuietEdit:
		if !set {
			a.SetQuiet(folder, chat, state.QuietPresets[0])
		}
		e.S.Req.SettingsQuery = i18n.T("Quiet hours")
		e.S.OpenWindow(state.WinSettings)
	default:
		return false
	}
	return true
}
