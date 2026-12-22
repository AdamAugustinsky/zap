package wa

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"zapfast/gocore/store"
)

// The edit's own ID and time describe the operation. The target keeps
// its original ID, position, delivery state and attachments.
type messageEdit struct {
	chat, target, sender string
	info                 types.MessageInfo
	content              *waE2E.Message
	at                   int64
	queued               time.Time
	retry                bool
}

// editOf recognises the envelopes before the generic signalling filter.
// ParseWebMessage can already have replaced a protocol edit with its
// content and original ID, leaving the edit metadata only in RawMessage.
func editOf(evt *events.Message, chat, sender string) *messageEdit {
	p := unwrap(evt.Message)
	pm := p.GetProtocolMessage()
	if pm == nil && evt.RawMessage != nil && evt.RawMessage != evt.Message {
		pm = unwrap(evt.RawMessage).GetProtocolMessage()
	}
	var id string
	var at int64
	switch {
	case p.GetSecretEncryptedMessage().GetSecretEncType() == waE2E.SecretEncryptedMessage_MESSAGE_EDIT:
		id = p.GetSecretEncryptedMessage().GetTargetMessageKey().GetID()
	case pm.GetType() == waE2E.ProtocolMessage_MESSAGE_EDIT:
		id, at, p = pm.GetKey().GetID(), pm.GetTimestampMS(), unwrap(pm.GetEditedMessage())
	case evt.NewsletterMeta != nil && !evt.NewsletterMeta.EditTS.IsZero():
		id, at = evt.Info.ID, evt.NewsletterMeta.EditTS.UnixMilli()
	case evt.IsEdit || evt.Info.Edit == types.EditAttributeMessageEdit || evt.Info.Edit == types.EditAttributeAdminEdit:
		id = evt.Info.ID
	default:
		return nil
	}
	if at <= 0 && !evt.Info.Timestamp.IsZero() {
		at = evt.Info.Timestamp.UnixMilli()
	}
	return &messageEdit{chat: chat, target: id, sender: sender, info: evt.Info, content: p, at: at}
}

func (e *Engine) applyEdit(edit *messageEdit) (bool, error) {
	if edit.target == "" || edit.content == nil {
		return false, nil
	}
	old, err := e.arch.Message(edit.chat, edit.target)
	if noRows(err) || (err == nil && old.Kind == kindWaiting) {
		if !edit.retry {
			e.early.waitEdit(edit, time.Now())
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if old.Deleted || old.FromMe != edit.info.IsFromMe {
		return false, nil
	}
	if edit.info.IsGroup && !old.FromMe && e.person(old.Sender) != e.person(edit.sender) {
		return false, nil
	}
	p := edit.content
	at := edit.at
	if enc := p.GetSecretEncryptedMessage(); enc != nil {
		if enc.GetSecretEncType() != waE2E.SecretEncryptedMessage_MESSAGE_EDIT || enc.GetTargetMessageKey().GetID() != edit.target {
			return false, nil
		}
		// whatsmeow needs the original addressing and edit ID here.
		// Its errors can include sender IDs, so keep them out of the log.
		plain, err := e.cli.DecryptSecretEncryptedMessage(e.ctx, &events.Message{Info: edit.info, Message: p})
		if errors.Is(err, whatsmeow.ErrOriginalMessageSecretNotFound) && !edit.retry {
			edit.retry = true
			e.early.waitEdit(edit, time.Now())
			e.retryEdits()
		}
		if err != nil || plain == nil {
			return false, nil
		}
		p = unwrap(plain)
		if pm := p.GetProtocolMessage(); pm != nil {
			if id := pm.GetKey().GetID(); pm.GetType() != waE2E.ProtocolMessage_MESSAGE_EDIT || (id != "" && id != edit.target) {
				return false, nil
			}
			if pm.GetTimestampMS() > 0 {
				at = pm.GetTimestampMS()
			}
			p = unwrap(pm.GetEditedMessage())
		}
	}
	if old.EditedAtMS > at || p == nil {
		return false, nil
	}
	replacement := parseMessage(&events.Message{Info: edit.info, Message: p}, edit.chat, edit.sender)
	switch replacement.Kind {
	case kindText, store.KindImage, store.KindVideo, store.KindDocument:
	default:
		return false, nil
	}
	raw := replacement.Raw
	switch old.Kind {
	case kindText:
		if replacement.Kind != kindText {
			return false, nil
		}
	case store.KindImage, store.KindVideo, store.KindDocument:
		raw = editedCaption(old.Raw, replacement.Text, p)
	default:
		return false, nil
	}
	err = e.arch.UpdateMessage(edit.chat, edit.target, func(m *store.Message) {
		m.Text, m.Mentions, m.LinkPreview = replacement.Text, replacement.Mentions, replacement.LinkPreview
		m.Edited, m.EditedAtMS, m.Raw = true, at, raw
	})
	return err == nil, err
}

// whatsmeow stores history's message secrets asynchronously. Give that
// write a chance to finish, then retry missing secrets once as a batch.
func (e *Engine) retryEdits() {
	if e.early.retrying {
		return
	}
	e.early.retrying = true
	gen := e.gen
	e.job(func(ctx context.Context) func() {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(500 * time.Millisecond):
		}
		return func() {
			if e.gen != gen || e.dead {
				return
			}
			e.early.retrying = false
			for i := len(e.early.edits) - 1; i >= 0; i-- {
				edit := e.early.edits[i]
				if !edit.retry {
					continue
				}
				e.early.edits = slices.Delete(e.early.edits, i, i+1)
				if changed, err := e.applyEdit(edit); err != nil {
					slog.Warn("zapfast wa: could not store a retried edit", "err", err)
				} else if changed {
					e.emitMessage(edit.chat, edit.target)
					e.emitChat(edit.chat)
				}
			}
		}
	})
}

// Replies and forwards use Raw. A caption edit may carry just the new
// text, so patch the original media rather than losing its download data.
func editedCaption(raw []byte, caption string, edit *waE2E.Message) []byte {
	var original waE2E.Message
	if len(raw) == 0 || proto.Unmarshal(raw, &original) != nil {
		return raw
	}
	p := unwrap(&original)
	switch {
	case p.ImageMessage != nil:
		p.ImageMessage.Caption = proto.String(caption)
	case p.VideoMessage != nil:
		p.VideoMessage.Caption = proto.String(caption)
	case p.DocumentMessage != nil:
		p.DocumentMessage.Caption = proto.String(caption)
	default:
		return raw
	}
	mentions := messageContext(edit).GetMentionedJID()
	if ctx := messageContext(p); ctx != nil {
		ctx.MentionedJID = mentions
	} else if len(mentions) > 0 {
		setContext(p, &waE2E.ContextInfo{MentionedJID: mentions})
	}
	if b, err := proto.Marshal(&original); err == nil {
		return b
	}
	return raw
}
