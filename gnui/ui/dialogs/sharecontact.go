package dialogs

import (
	"bytes"
	"strings"

	"gonativeui/rexui"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/abi"
	"zapfast/format"
	"zapfast/i18n"
	"zapfast/logic"
	"zapfast/model"
	"zapfast/state"
	"zapfast/ui/screen"
)

// contactShare binds the review to the account and conversation where the
// picker opened. A reconnect or a switch of panes must never retarget Send.
type contactShare struct {
	serial              uint64
	destination         string
	selected            contactRow
	checked             bool
	contacts, chats, me uint32
}

func (s *contactShare) reset(a *state.Account, d *state.Dialog) {
	*s = contactShare{serial: a.Serial}
	if chat, ok := a.Model.Chats.Get(d.Chat); ok {
		s.destination = string(chat.ID())
	}
	if d.IDs.Len() > 0 {
		id := d.IDs.At(0)
		if name := shareName(a, id); name != "" {
			s.selected = contactRow{id: bytes.Clone(id), name: name, phone: format.Phone(model.S(model.Phone(id)))}
		}
	}
}

// Push names and chat titles are not address-book entries. Use the same
// saved name for selection, review and the command sent to the core.
func shareName(a *state.Account, id []byte) string {
	i := a.Model.Contacts.Find(id)
	if i < 0 || a.Model.Me.Is(id) || locked(a, id) {
		return ""
	}
	if _, ok := InternationalPhone(model.S(model.Phone(id))); !ok {
		return ""
	}
	return strings.Join(strings.Fields(string(a.Model.Contacts.At(i).FullName())), " ")
}

func (s *Screen) shareContact(e *screenEnv, a *state.Account, dl *rexui.Dialog) {
	sh, d, k := &s.share, &e.S.Dialog, e.K
	chat, ok := a.Model.Chats.Get(d.Chat)
	if !ok || a.Serial != sh.serial || a.Index != d.Account || a.Open != d.Chat || string(chat.ID()) != sh.destination || !logic.CanSend(chat) {
		s.open = false
		return
	}
	to := i18n.Format(i18n.T("Send to {chat}"), "{chat}", model.S(chatTitle(a, chat)))
	rexui.LabelBytes(k.Kit, base.StrBytes(to), rexui.LabelOpts{Style: rexui.TextCallout, Color: secondary})
	pick := &sh.selected
	if pick.name != "" && (!sh.checked || sh.contacts != a.Model.Contacts.Gen() || sh.chats != a.Model.Chats.Gen() || sh.me != a.Model.Me.Gen()) {
		sh.contacts, sh.chats, sh.me = a.Model.Contacts.Gen(), a.Model.Chats.Gen(), a.Model.Me.Gen()
		sh.checked = true
		if shareName(a, pick.id) != pick.name {
			// The entry changed or was locked while the review was open.
			*pick = contactRow{}
			s.age = 1
		}
	}
	if pick.name == "" {
		if row := s.pickContact(e, a, true); row != nil {
			*pick = *row
			sh.checked = false
			e.C().RequestFrame()
		}
		beginActions(e)
		dl.Action(i18n.T("Cancel"), rexui.ButtonDefault)
		endActions(e)
		return
	}

	card := rexui.BeginCard(k.Kit, "contact preview", rexui.CardOpts{Variant: rexui.CardBox})
	k.NextGap(12)
	k.BeginContainer(ui.AxisX, ui.CrossCenter, "identity", ui.Pct(1), ui.Children(1), 0)
	rexui.Avatar(k.Kit, pick.name, rexui.AvatarOpts{Size: 44, Image: s.avatar(a, pick.id)})
	k.NextGap(4)
	k.BeginContainer(ui.AxisY, ui.CrossStart, "details", ui.Pct(1), ui.Children(1), 0)
	rexui.LabelBytes(k.Kit, base.StrBytes(pick.name), rexui.LabelOpts{Style: rexui.TextHeadline})
	rexui.Label(k.Kit, pick.phone, rexui.LabelOpts{Color: secondary})
	k.EndContainer()
	k.EndContainer()
	rexui.EndCard(k.Kit, &card)
	beginActions(e)
	if dl.Action(i18n.T("Back"), rexui.ButtonDefault) {
		*pick = contactRow{}
		s.age = 1
		s.open = true
	}
	dl.Action(i18n.T("Cancel"), rexui.ButtonDefault)
	k.BeginDisabled(!a.Model.Link.Connected())
	if dl.Action(i18n.T("Send"), rexui.ButtonPrimary) && pick.name != "" {
		s.open = !sendSharedContact(e, a, chat, pick.name, model.S(model.Phone(pick.id)))
	}
	k.EndDisabled()
	endActions(e)
}

func sendSharedContact(e *screen.Env, a *state.Account, chat model.Chat, name, phone string) bool {
	cmd := a.Cmd(abi.CommandTagSendContact)
	cmd.SendContact.Chat, cmd.SendContact.Name, cmd.SendContact.Phone = chat.ID(), []byte(name), []byte(phone)
	if err := a.Send(cmd); err != nil {
		e.S.Toast([]byte(err.Error()), true)
		return false
	}
	return true
}
