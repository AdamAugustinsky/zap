// Package synth is a synthetic WhatsApp account for measurements: Generate
// writes an account folder of any size through the real archive (SQLCipher,
// the schema's own writes), and Client stands in for whatsmeow over it. No
// network, no Keychain, no WhatsApp account: every name, number, message and
// picture is made up from a seed. The dev build's -synthetic mode runs the
// app on it (cmd/zapfast/synthetic.go); a release build has neither.
package synth

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"zapfast/gocore/calls"
	"zapfast/gocore/wa"
)

var errOffline = errors.New("synth: there is no WhatsApp here")

// Client is a wa.Client linked and connected to nothing: it answers from
// the account's Shape, refuses what would reach WhatsApp, and hands the
// engine the events Emit is given.
type Client struct {
	Shape Shape

	mu        sync.Mutex
	handler   func(any)
	connected bool
	next      int
}

var _ wa.Client = (*Client)(nil)

// Emit hands evt to the engine, as whatsmeow would.
func (c *Client) Emit(evt any) {
	c.mu.Lock()
	h := c.handler
	c.mu.Unlock()
	if h != nil {
		h(evt)
	}
}

func (c *Client) OwnID() (types.JID, types.JID) { return Me, types.EmptyJID }
func (c *Client) Calls() calls.Client           { return nil }
func (c *Client) PushName() string              { return "Me" }

func (c *Client) PNForLID(context.Context, types.JID) (types.JID, error) {
	return types.EmptyJID, nil
}

func (c *Client) LIDForPN(context.Context, types.JID) (types.JID, error) {
	return types.EmptyJID, nil
}

func (c *Client) AddEventHandler(h func(any)) {
	c.mu.Lock()
	c.handler = h
	c.mu.Unlock()
}

func (c *Client) QRChannel(context.Context) (<-chan whatsmeow.QRChannelItem, error) {
	return nil, errOffline
}

// Connect links up at once.
func (c *Client) Connect(context.Context) error {
	c.mu.Lock()
	c.connected = true
	c.mu.Unlock()
	go c.Emit(&events.Connected{})
	return nil
}

func (c *Client) Disconnect() {
	c.mu.Lock()
	c.connected = false
	c.mu.Unlock()
}

func (c *Client) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.connected
}

func (c *Client) ResetConnection()             {}
func (c *Client) Logout(context.Context) error { return errOffline }
func (c *Client) Forget(context.Context) error { return errOffline }

func (c *Client) PairPhone(context.Context, string) (string, error) { return "", errOffline }

func (c *Client) GenerateMessageID() types.MessageID {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	return fmt.Sprintf("3EB0SYNTH%08d", c.next)
}

func (c *Client) SendMessage(_ context.Context, _ types.JID, _ *waE2E.Message, id types.MessageID) (whatsmeow.SendResponse, error) {
	return whatsmeow.SendResponse{ID: id, Timestamp: time.Now()}, nil
}

func (c *Client) SendWithoutBiz(ctx context.Context, chat types.JID, msg *waE2E.Message, id types.MessageID) (whatsmeow.SendResponse, error) {
	return c.SendMessage(ctx, chat, msg, id)
}

func (c *Client) SendPeerMessage(context.Context, *waE2E.Message) (whatsmeow.SendResponse, error) {
	return whatsmeow.SendResponse{}, nil
}

func (c *Client) ParseWebMessage(chat types.JID, w *waWeb.WebMessageInfo) (*events.Message, error) {
	info := types.MessageInfo{
		MessageSource: types.MessageSource{Chat: chat, Sender: chat, IsFromMe: w.GetKey().GetFromMe(), IsGroup: chat.Server == types.GroupServer},
		ID:            w.GetKey().GetID(),
		PushName:      w.GetPushName(),
		Timestamp:     time.Unix(int64(w.GetMessageTimestamp()), 0),
	}
	if info.IsFromMe {
		info.Sender = Me
	} else if info.IsGroup {
		s, err := types.ParseJID(w.GetParticipant())
		if err != nil {
			return nil, err
		}
		info.Sender = s
	}
	return &events.Message{Info: info, Message: w.GetMessage(), SourceWebMsg: w}, nil
}

func (c *Client) MarkRead(context.Context, []types.MessageID, time.Time, types.JID, types.JID, types.ReceiptType) error {
	return nil
}
func (c *Client) SendChatPresence(context.Context, types.JID, types.ChatPresence) error { return nil }
func (c *Client) SendPresence(context.Context, types.Presence) error                    { return nil }
func (c *Client) SubscribePresence(context.Context, types.JID) error                    { return nil }
func (c *Client) SendAppState(context.Context, appstate.PatchInfo) error                { return nil }

func (c *Client) Upload(context.Context, []byte, whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
	return whatsmeow.UploadResponse{}, errOffline
}

func (c *Client) UploadStickerPack(context.Context, []byte, []byte) (whatsmeow.UploadResponse, whatsmeow.UploadResponse, error) {
	return whatsmeow.UploadResponse{}, whatsmeow.UploadResponse{}, errOffline
}

func (c *Client) Download(context.Context, whatsmeow.DownloadableMessage) ([]byte, error) {
	return nil, errOffline
}

func (c *Client) ProfilePicture(context.Context, types.JID, bool) (*types.ProfilePictureInfo, error) {
	return nil, nil
}

func (c *Client) Fetch(context.Context, string, int64) ([]byte, error) { return nil, errOffline }

func (c *Client) Channels(context.Context) ([]*types.NewsletterMetadata, error) { return nil, nil }

func (c *Client) Channel(context.Context, types.JID) (*types.NewsletterMetadata, error) {
	return nil, errOffline
}

func (c *Client) GroupInfo(context.Context, types.JID) (*types.GroupInfo, error) {
	return nil, errOffline
}
func (c *Client) LeaveGroup(context.Context, types.JID) error           { return errOffline }
func (c *Client) SetGroupName(context.Context, types.JID, string) error { return errOffline }
func (c *Client) SetGroupPhoto(context.Context, types.JID, []byte) (string, error) {
	return "", errOffline
}

func (c *Client) GroupInfoFromLink(context.Context, string) (*types.GroupInfo, error) {
	return nil, errOffline
}

func (c *Client) JoinGroupWithLink(context.Context, string) (types.JID, bool, error) {
	return types.EmptyJID, false, errOffline
}

// Contacts are the address book: two in three of the direct chats' people.
func (c *Client) Contacts(context.Context) (map[types.JID]types.ContactInfo, error) {
	m := make(map[types.JID]types.ContactInfo, c.Shape.Contacts)
	for i := range c.Shape.Contacts {
		m[Person(i)] = contact(i)
	}
	return m, nil
}

func (c *Client) Contact(_ context.Context, j types.JID) (types.ContactInfo, error) {
	if i, ok := personIndex(j); ok && i < c.Shape.Contacts {
		return contact(i), nil
	}
	return types.ContactInfo{}, nil
}

func (c *Client) PutContactName(context.Context, types.JID, string, string) error { return nil }
func (c *Client) ResyncContacts(context.Context) error                            { return nil }
func (c *Client) PutLIDMapping(context.Context, types.JID, types.JID)             {}

func (c *Client) IsOnWhatsApp(context.Context, []string) ([]types.IsOnWhatsAppResponse, error) {
	return nil, errOffline
}

func (c *Client) UserInfo(context.Context, []types.JID) (map[types.JID]types.UserInfo, error) {
	return nil, nil
}

func (c *Client) PrivacySettings(context.Context) (*types.PrivacySettings, error) {
	return &types.PrivacySettings{}, nil
}

func (c *Client) SetPrivacySetting(context.Context, types.PrivacySettingType, types.PrivacySetting) (types.PrivacySettings, error) {
	return types.PrivacySettings{}, errOffline
}
func (c *Client) SetAbout(context.Context, string) error { return errOffline }
func (c *Client) SetProxy(string) error                  { return nil }

func (c *Client) BuildPollVote(context.Context, *types.MessageInfo, []string) (*waE2E.Message, error) {
	return nil, errOffline
}

func (c *Client) DecryptPollVote(context.Context, *events.Message) (*waE2E.PollVoteMessage, error) {
	return nil, errOffline
}

func (c *Client) DecryptSecretEncryptedMessage(context.Context, *events.Message) (*waE2E.Message, error) {
	return nil, errOffline
}
