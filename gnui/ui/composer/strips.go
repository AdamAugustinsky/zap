package composer

import (
	"bytes"
	"strings"

	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"

	"zapfast/abi"
	"zapfast/format"
	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	ztheme "zapfast/theme"
	"zapfast/ui/screen"
)

// The strips above the field (zf:src/ui/conversation.rs:2055-2205) are in
// the field's colours, rounded like it.
const (
	stripPadL = 14
	stripPadR = 10
	stripPadY = 6
)

// beginStrip opens a strip: a row in the field's fill.
func beginStrip(e *screen.Env, label string) {
	k := e.K
	c := e.C()
	r := k.Theme()
	look := &rexui.ComposerLook
	c.NextBG(look.Fill.RGBA(r))
	c.NextBorder(look.Border.RGBA(r), e.Pt(look.BorderW))
	c.NextRadius(e.Pt(look.Radius))
	c.NextAxis(ui.AxisX)
	c.NextCross(ui.CrossCenter)
	c.NextGap(e.Pt(8))
	c.NextPadding(e.Pt(stripPadL), e.Pt(stripPadY), e.Pt(stripPadR), e.Pt(stripPadY))
	c.NextSize(ui.Pct(1), ui.Children(1))
	c.NextRole(ui.RoleGroup)
	c.NextSemName(label)
	c.Push(c.Box(ui.DrawBackground|ui.DrawBorder, label))
}

func endStrip(e *screen.Env) { e.C().Pop() }

// closeButton is a strip's ×.
func (s *Screen) closeButton(e *screen.Env, name string) bool {
	return rexui.IconButton(e.K.Kit, s.ic.xmark, name, rexui.IconButtonOpts{Variant: rexui.IconBorderless, Size: theme.SizeSmall}).Clicked
}

// strips builds the strip of an agent's waiting reply (ai.go), a refused
// voice message's, and the edit strip or the reply strip, above the field.
func (s *Screen) strips(e *screen.Env, a *state.Account) {
	k := e.K
	accent := rexui.Of(theme.Accent)
	s.proposal(e, a)
	if s.voice.unsentHere(s) {
		s.voice.unsentStrip(s, e)
	}
	switch {
	case len(s.edit) > 0:
		beginStrip(e, "edit strip")
		k.Icon(s.ic.pencil, k.Theme().Colors[theme.Accent])
		rexui.Label(k.Kit, i18n.T("Editing message"), rexui.LabelOpts{Style: rexui.TextSemibold, Color: accent})
		k.Spacer()
		if s.closeButton(e, i18n.T("Stop editing (Esc)")) {
			s.cancelEdit(e)
		}
		endStrip(e)
	case len(s.reply) > 0:
		c := e.C()
		beginStrip(e, "reply strip")
		if s.replyState != quoteVisible {
			label := i18n.T("This message is no longer available.")
			if len(s.replyChat) > 0 {
				label = i18n.T("Original group message unavailable")
			} else if s.replyState == quoteUnloaded {
				label = i18n.T("Reply")
			}
			k.NextWidth(ui.Pct(1))
			rexui.Label(k.Kit, label, rexui.LabelOpts{Color: rexui.Of(theme.Label2)})
		} else {
			c.NextBG(k.Theme().Colors[theme.Accent])
			c.NextRadius(e.Pt(2))
			c.NextSize(ui.Px(e.Pt(3)), ui.Px(e.Pt(34)))
			c.Box(ui.DrawBackground, "bar")
			k.NextWidth(ui.Pct(1))
			k.Column("quote")
			rexui.Label(k.Kit, s.replyWho, rexui.LabelOpts{Style: rexui.TextSemibold, Color: accent})
			rexui.LabelBytes(k.Kit, s.replyText, rexui.LabelOpts{Color: rexui.Of(theme.Label2)})
			k.EndColumn()
		}
		if s.closeButton(e, i18n.T("Cancel reply (Esc)")) {
			e.S.Panes.Reply.Reset()
			e.S.Panes.ReplyChat.Reset()
			s.reply, s.replyChat = s.reply[:0], s.replyChat[:0]
			e.S.Touch()
		}
		endStrip(e)
	}
}

type quoteState uint8

const (
	quoteVisible  quoteState = iota
	quoteUnloaded            // the archive can still resolve an older reply
	quoteMissing             // a known deletion or revocation
)

// syncReply follows state.Panes.Reply (and ReplyChat, the quoted message's
// chat for a private reply): the strip names whom the reply quotes, and a
// reply started while editing starts a new message (zf:src/app.rs:6636).
func (s *Screen) syncReply(e *screen.Env, a *state.Account) {
	p := &e.S.Panes
	if p.Reply.Len() == 0 {
		s.reply, s.replyChat = s.reply[:0], s.replyChat[:0]
		p.ReplyChat.Reset()
		return
	}
	id := p.Reply.At(0)
	var from []byte
	if p.ReplyChat.Len() > 0 {
		from = p.ReplyChat.At(0)
	}
	// A private reply's quote hides while its chat may not be seen (a
	// locked chat with the folder closed, or one that is gone), and shows
	// again once it may (MM-007).
	hidden := e.S.QuoteHidden(a)
	same := bytes.Equal(id, s.reply) && bytes.Equal(from, s.replyChat) && hidden == s.replyHidden
	s.replyHidden = hidden
	conv := a.Conversation()
	if from != nil {
		conv = nil
		if !hidden {
			conv = a.Model.Conversation(from)
		}
	}
	i := -1
	if conv != nil {
		i = conv.Find(id)
	}
	status := quoteVisible
	switch {
	case i >= 0:
		if conv.At(i).Kind() == abi.ContentTagRevoked {
			status = quoteMissing
		}
	case same && s.replyState != quoteUnloaded, conv != nil && conv.Complete():
		status = quoteMissing
	default:
		status = quoteUnloaded
	}
	chats, contacts := a.Model.Chats.Gen(), a.Model.Contacts.Gen()
	if same && status == s.replyState {
		if status != quoteVisible || s.replyGen == conv.At(i).Gen() && s.replyLang == i18n.Current() &&
			s.replyChats == chats && s.replyContacts == contacts {
			return
		}
	}
	if len(s.edit) > 0 {
		s.cancelEdit(e)
	}
	s.reply = append(s.reply[:0], id...)
	s.replyChat = append(s.replyChat[:0], from...)
	s.replyState = status
	if !same {
		s.st.Focus(e.K.Kit)
	}
	if status != quoteVisible {
		// Keep the target until the reader cancels. Losing the preview
		// must never turn a reply into a standalone send.
		s.replyWho, s.replyText = "", s.replyText[:0]
		return
	}
	m := conv.At(i)
	s.replyGen, s.replyLang = m.Gen(), i18n.Current()
	s.replyChats, s.replyContacts = chats, contacts
	s.quoteName = a.Model.AppendSenderName(s.quoteName[:0], m)
	s.replyWho = i18n.Format(i18n.T("Replying to {who}"), "{who}", string(s.quoteName))
	s.replyText = s.replyText[:0]
	if text := m.Text(); len(text) > 0 && m.Kind() != abi.ContentTagUnsupported {
		s.replyText = append(s.replyText, text...)
	} else {
		var msg abi.Message
		if m.Decode(&msg) == nil {
			s.replyText = append(s.replyText, format.ContentSummary(&msg.Content)...)
		}
	}
}

// readOnly is the notice that replaces the composer of a chat we cannot
// write in (zf:src/ui/conversation.rs:1347-1408).
func (s *Screen) readOnly(e *screen.Env, a *state.Account, ch model.Chat) {
	k := e.K
	c := e.C()
	dim := rexui.LabelOpts{Color: rexui.Of(theme.Label2)}
	c.NextAxis(ui.AxisX)
	c.NextJustify(ui.JustifyCenter)
	c.NextCross(ui.CrossCenter)
	c.NextGap(e.Pt(4))
	c.NextSize(ui.Pct(1), ui.Px(e.Pt(36)))
	c.Push(c.Box(0, "read only"))
	switch {
	case ch.Kind() == abi.ChatKindBroadcast && ch.Left():
		rexui.Label(k.Kit, i18n.T("You left this channel"), dim)
	case ch.Kind() == abi.ChatKindBroadcast:
		rexui.Label(k.Kit, i18n.T("Channels are read-only in Zap"), dim)
	case ch.Locked():
		rexui.Label(k.Kit, i18n.T("Locked chats are read-only in Zap"), dim)
	case s.leftGroup(a, ch):
		rexui.Label(k.Kit, i18n.T("You left this group"), dim)
	default:
		// "Only {admins} can send messages": the word is the accent label.
		before, after, _ := strings.Cut(i18n.T("Only {admins} can send messages"), "{admins}")
		if before != "" {
			rexui.Label(k.Kit, strings.TrimRight(before, " "), dim)
		}
		rexui.Label(k.Kit, i18n.T("admins"), rexui.LabelOpts{Style: rexui.TextSemibold, Color: rexui.Of(theme.Accent)})
		if after != "" {
			rexui.Label(k.Kit, strings.TrimLeft(after, " "), dim)
		}
	}
	c.Pop()
}

// leftGroup: we left the group here, or the phone's member list no longer
// names us.
func (s *Screen) leftGroup(a *state.Account, ch model.Chat) bool {
	if ch.Left() {
		return true
	}
	me, lid := a.Model.Me.ID(), a.Model.Me.LID()
	if len(me) == 0 && len(lid) == 0 || !s.rowOK || len(s.row.Participants) == 0 {
		return false
	}
	for _, p := range s.row.Participants {
		if len(p) > 0 && (bytes.Equal(p, me) || bytes.Equal(p, lid)) {
			return false
		}
	}
	return true
}

// hintStrings are the hints bar's texts for one Enter policy and language.
type hintStrings struct {
	ok      bool
	enter   bool
	loc     i18n.Locale
	hint    string
	all     string
	hideTip string
	// shown is the part of hint that fits a row rowW wide: whole hints,
	// the first ones (fit).
	shown string
	rowW  float32
}

// hintsBar is the shortcut hints under the composer
// (zf:src/ui/conversation.rs:1860-1899).
func (s *Screen) hintsBar(e *screen.Env, rowW float32) {
	h := &s.hints
	enter, loc := e.S.Settings.EnterSends, i18n.Current()
	if !h.ok || h.enter != enter || h.loc != loc {
		h.ok, h.enter, h.loc = true, enter, loc
		if enter {
			h.hint = screen.KeyHint(i18n.T("Enter sends · Shift+Enter for a new line · *bold* _italic_ ~strike~ · Ctrl+V pastes a picture"))
		} else {
			h.hint = screen.KeyHint(i18n.T("Ctrl+Enter sends · *bold* _italic_ ~strike~ · Ctrl+V pastes a picture"))
		}
		h.all = i18n.Format(i18n.T("All shortcuts ({})"), "{}", screen.KeyHint("Ctrl+/"))
		h.hideTip = i18n.T("Hide shortcut hints (bring them back from Keyboard shortcuts)")
		h.rowW = -1
	}
	k := e.K
	if h.rowW != rowW {
		h.rowW = rowW
		h.shown = s.fitHints(e, rowW)
	}
	k.NextGap(hintsGap)
	k.NextCross(ui.CrossCenter)
	k.NextWidth(ui.Pct(1))
	k.Row("hints")
	if s.closeButton(e, h.hideTip) {
		e.S.Settings.ShowShortcutHints = false
		e.S.Touch()
	}
	if len(h.shown) > 0 { // in Rex's metadata face, as its own hint line
		rexui.Label(k.Kit, h.shown, rexui.LabelOpts{Style: rexui.TextSubheadline, Color: rexui.Of(theme.Label2), MetaPt: ztheme.T.MetaPt})
	}
	k.Spacer()
	if rexui.IconButton(k.Kit, s.ic.keyboard, h.all, rexui.IconButtonOpts{Variant: rexui.IconBorderless, Size: theme.SizeSmall}).Clicked {
		e.S.OpenDialog(state.Dialog{Kind: state.DialogShortcuts})
	}
	k.EndRow()
}

// hintsGap is the space between the hints row's parts.
const hintsGap = 4

// hintsSep divides the hints in the line.
const hintsSep = " · "

// fitHints is the hints that fit a row rowW wide beside its two buttons: all
// of them, or whole ones from the start with the last dropped while they do
// not fit, or none. The row is the composer's own width, which a side pane
// narrows; upstream's line is not fitted at all (egui clips it at the
// panel's edge: zf:src/ui/conversation.rs:1860-1899), and a hint cut in
// the middle of a word, or a button drawn under the pane, is not what
// anyone wants to see.
func (s *Screen) fitHints(e *screen.Env, rowW float32) string {
	k := e.K
	r := k.Theme()
	xw, _ := k.IconSize(s.ic.xmark)
	kw, _ := k.IconSize(s.ic.keyboard)
	icon := theme.Snap(r.Sizes[theme.SizeSmall].Icon)
	room := rowW - max(icon, xw) - max(icon, kw) - 3*hintsGap
	font := rexui.MetaFont(k.Kit, ztheme.T.MetaPt) // the hints' size, the metadata's
	h := s.hints.hint
	for len(h) > 0 && k.TextWidth(font, h) > room {
		i := strings.LastIndex(h, hintsSep)
		if i < 0 {
			return ""
		}
		h = h[:i]
	}
	return h
}
