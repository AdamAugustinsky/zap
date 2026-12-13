package format

import (
	"bytes"

	"zapfast/abi"
	"zapfast/i18n"
)

// ContentLabel names a message's kind when a preview cannot show the content.
// Text and interactive messages carry their own wording.
func ContentLabel(c *abi.Content) string {
	switch c.Tag {
	case abi.ContentTagText, abi.ContentTagInteractive:
		return ""
	case abi.ContentTagImage:
		return i18n.T("Photo")
	case abi.ContentTagVideo:
		switch {
		case c.Video.Gif:
			return i18n.T("GIF")
		case c.Video.Note:
			return i18n.T("Video message")
		}
		return i18n.T("Video")
	case abi.ContentTagAudio:
		if c.Audio.VoiceNote {
			return i18n.T("Voice message")
		}
		return i18n.T("Audio")
	case abi.ContentTagDocument:
		return i18n.T("Document")
	case abi.ContentTagSticker:
		return i18n.T("Sticker")
	case abi.ContentTagStickerPack:
		return i18n.T("Sticker pack")
	case abi.ContentTagLocation:
		return i18n.T("Location")
	case abi.ContentTagLiveLocation:
		if c.LiveLocation.Ended {
			return i18n.T("Live location ended")
		}
		return i18n.T("Live location")
	case abi.ContentTagContact:
		return i18n.T("Contact")
	case abi.ContentTagPoll:
		return i18n.T("Poll")
	case abi.ContentTagRevoked:
		return i18n.T("This message was deleted")
	case abi.ContentTagUnsupported:
		return i18n.Format(i18n.T("Unsupported message ({what})"), "{what}", string(c.Unsupported.What))
	case abi.ContentTagWaiting:
		return i18n.T("Waiting for this message")
	case abi.ContentTagPhoneOnly:
		p := &c.PhoneOnly
		switch {
		case p.LiveLocation:
			return i18n.T("Live location")
		case p.HasOnce:
			switch p.Once {
			case abi.OnceMediaPhoto:
				return i18n.T("View once photo")
			case abi.OnceMediaVideo:
				return i18n.T("View once video")
			case abi.OnceMediaVoice:
				return i18n.T("View once voice message")
			default:
				return i18n.T("View once audio")
			}
		case p.ViewOnce:
			return i18n.T("View once message")
		}
	case abi.ContentTagCall:
		switch {
		case c.Call.Status == abi.CallStatusMissed && c.Call.Video:
			return i18n.T("Missed video call")
		case c.Call.Status == abi.CallStatusMissed:
			return i18n.T("Missed voice call")
		case c.Call.Video:
			return i18n.T("Video call")
		}
		return i18n.T("Voice call")
	}
	return i18n.T("Message on your phone")
}

// ContentSummary is the localized preview for search results, starred messages,
// and Message info. It includes the first line of a caption or text message.
func ContentSummary(c *abi.Content) string {
	first := func(b []byte) []byte {
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			return b[:i]
		}
		return b
	}
	switch c.Tag {
	case abi.ContentTagText:
		return string(first(c.Text.Text))
	case abi.ContentTagInteractive:
		return string(first(c.Interactive.Text))
	case abi.ContentTagImage, abi.ContentTagVideo:
		caption, has := c.Image.Caption, c.Image.HasCaption
		if c.Tag == abi.ContentTagVideo {
			caption, has = c.Video.Caption, c.Video.HasCaption
		}
		if line := first(caption); has && len(bytes.TrimSpace(line)) > 0 {
			return ContentLabel(c) + ": " + string(line)
		}
	case abi.ContentTagAudio:
		if c.Audio.HasSeconds {
			return ContentLabel(c) + " (" + string(AppendDuration(nil, c.Audio.Seconds)) + ")"
		}
	case abi.ContentTagDocument:
		if len(c.Document.FileName) > 0 {
			return i18n.Format(i18n.T("Document: {name}"), "{name}", string(c.Document.FileName))
		}
	case abi.ContentTagStickerPack:
		if len(c.StickerPack.Name) > 0 {
			return i18n.Format(i18n.T("Sticker pack: {name}"), "{name}", string(c.StickerPack.Name))
		}
	case abi.ContentTagLocation:
		if c.Location.HasName && len(c.Location.Name) > 0 {
			return i18n.Format(i18n.T("Location: {name}"), "{name}", string(c.Location.Name))
		}
	case abi.ContentTagContact:
		if len(c.Contact.DisplayName) > 0 {
			return i18n.Format(i18n.T("Contact: {name}"), "{name}", string(c.Contact.DisplayName))
		}
	case abi.ContentTagPoll:
		if len(c.Poll.Question) > 0 {
			return i18n.Format(i18n.T("Poll: {question}"), "{question}", string(c.Poll.Question))
		}
	case abi.ContentTagCall:
		if c.Call.Status == abi.CallStatusAnswered && c.Call.Duration > 0 {
			return ContentLabel(c) + " (" + string(AppendCallLength(nil, i18n.Current(), c.Call.Duration)) + ")"
		}
	}
	return ContentLabel(c)
}
