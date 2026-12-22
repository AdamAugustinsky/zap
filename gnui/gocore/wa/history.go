// The history sync is from zapfast-go 3104c46 (internal/backend/backend.go
// history), MIT. Changed for Zap: Syncing and SyncProgress, and on-demand
// chunks answer FetchOlder as upstream's worker does (answer_older).

package wa

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"zapfast/abi"
	"zapfast/gocore/store"
)

const (
	// phoneBatch is how many older messages one request asks the phone for
	// (upstream's PHONE_BATCH).
	phoneBatch = 50
	// olderShown is how many archived messages an answered request shows
	// at most.
	olderShown = 500
	// A first page has nothing to read while waiting. Bound each attempt,
	// including the single fallback to a known alternate ID.
	firstPagePatience = 8 * time.Second
)

// olderRequest is a history request waiting for the phone's answer.
type olderRequest struct {
	before     string // the oldest archived message when asked; "" for none
	reload     bool   // a reader's reload around a message: a miss is reported
	background bool   // prefetch only, until a transcript asks for the same page
	serial     uint64
	timer      *time.Timer
}

// setSyncing reports a change of the initial sync.
func (e *Engine) setSyncing(syncing bool) {
	if e.syncing == syncing {
		return
	}
	e.syncing = syncing
	if !syncing && e.syncTimer != nil {
		e.syncTimer.Stop()
		e.syncTimer = nil
	}
	ev := abi.Event{Tag: abi.EventTagSyncing}
	ev.Syncing.Syncing = syncing
	e.out.Emit(&ev)
	if !syncing {
		e.emitSeenNames() // the names history's messages brought
	}
}

// History can still use the legacy phone-number server. ParseWebMessage
// needs the modern server to recognise an incoming direct message.
func historyJID(raw string) types.JID {
	j, ok := jidOf(raw)
	if !ok {
		return types.EmptyJID
	}
	if j.Server == types.LegacyUserServer {
		j.Server = types.DefaultUserServer
	}
	return j
}

// A direct conversation can supply just the other address in pnJID or
// lidJID. whatsmeow stores the chunk's mappings asynchronously, so resolve
// the pair here before matching an outstanding request.
func (e *Engine) historyChat(j types.JID, conv *waHistorySync.Conversation, numbers map[types.JID]types.JID) (string, error) {
	var lid, pn types.JID
	switch j.Server {
	case types.HiddenUserServer:
		lid, pn = j, historyJID(conv.GetPnJID())
		if pn.IsEmpty() {
			pn = numbers[lid]
		}
	case types.DefaultUserServer:
		pn, lid = j, historyJID(conv.GetLidJID())
	}
	if lid.Server != types.HiddenUserServer || pn.Server != types.DefaultUserServer {
		return e.canonical(j), nil
	}
	// An old history page must not replace a different current mapping.
	if known, err := e.cli.PNForLID(e.ctx, lid); err != nil || !known.IsEmpty() && known.ToNonAD() != pn {
		return e.canonical(j), nil
	}
	if known, err := e.cli.LIDForPN(e.ctx, pn); err != nil || !known.IsEmpty() && known.ToNonAD() != lid {
		return e.canonical(j), nil
	}
	e.cli.PutLIDMapping(e.ctx, lid, pn)
	from, to := lid.String(), pn.String()
	if err := e.arch.Canonicalize(from, to); err != nil {
		return "", err
	}
	e.remapEarly(from, to)
	return to, nil
}

// history files one history chunk into the archive.
func (e *Engine) history(evt *events.HistorySync) error {
	h := evt.Data
	onDemand := h.GetSyncType() == waHistorySync.HistorySync_ON_DEMAND
	if !onDemand {
		e.setSyncing(true)
		if e.syncTimer != nil {
			e.syncTimer.Stop()
		}
		// A large chunk can take longer to file than the quiet interval.
		// A previous timer may already have queued its callback.
		defer e.waitForHistory()
		if h.Progress != nil {
			ev := abi.Event{Tag: abi.EventTagSyncProgress}
			ev.SyncProgress.Percent = min(h.GetProgress(), 100)
			e.out.Emit(&ev)
		}
	}
	type filed struct {
		chat string
		more bool
	}
	var answered []filed
	numbers := make(map[types.JID]types.JID, len(h.GetPhoneNumberToLidMappings()))
	for _, pair := range h.GetPhoneNumberToLidMappings() {
		numbers[historyJID(pair.GetLidJID())] = historyJID(pair.GetPnJID())
	}
	for _, conv := range h.GetConversations() {
		if e.ctx.Err() != nil {
			return e.ctx.Err()
		}
		j := historyJID(conv.GetID())
		// Status updates and broadcast lists are no chats
		// (zf:src/backend/worker.rs:5145).
		if j.IsEmpty() || j.Server == types.BroadcastServer {
			continue
		}
		id, err := e.historyChat(j, conv, numbers)
		if err != nil {
			return err
		}
		oldest, watching := e.historyWindows[id]
		watching = watching && len(conv.GetMessages()) > 0
		if err := e.arch.UpdateChat(id, func(c *store.Chat) {
			if conv.GetName() != "" {
				c.Name = conv.GetName()
			}
			if c.Kind == "" {
				c.Kind = archiveKind(id)
			}
			c.LastActivity = max(c.LastActivity, int64(conv.GetLastMsgTimestamp()))
			if onDemand {
				watching = watching && !c.Locked && oldest != 0
				// An answer to a request holds older messages only: the
				// chat's state is the live one already.
				c.HistoryStart = c.HistoryStart || conv.GetEndOfHistoryTransfer()
				return
			}
			if conv.UnreadCount != nil {
				c.Unread = int(conv.GetUnreadCount())
			}
			if conv.Archived != nil {
				c.Archived = conv.GetArchived()
			}
			if conv.Pinned != nil {
				c.Pinned = conv.GetPinned() > 0
				c.PinnedAt = int64(conv.GetPinned())
			}
			if conv.MuteEndTime != nil {
				c.MutedUntil = int64(conv.GetMuteEndTime())
			}
			if conv.ReadOnly != nil {
				c.ReadOnly = conv.GetReadOnly()
			}
			if conv.Locked != nil && c.LockUpdatedAt == 0 {
				c.Locked = c.Locked || conv.GetLocked()
				c.LockKnown = true
			}
			watching = watching && !c.Locked
			c.MarkedUnread = conv.GetMarkedAsUnread()
			c.HistoryStart = c.HistoryStart || conv.GetEndOfHistoryTransfer()
			if at := int64(conv.GetEphemeralSettingTimestamp()); at >= c.EphemeralAt {
				c.EphemeralSeconds, c.EphemeralAt = conv.GetEphemeralExpiration(), at
			}
		}); err != nil {
			return err
		}
		batch := make([]store.Message, 0, 128)
		var polls []*events.Message
		var photos, kept []string
		var calls []store.Message
		var changes []string
		var earlier bool
		var latest store.Message
		flush := func() error {
			if len(batch) == 0 {
				return nil
			}
			err := e.arch.SaveMessages(batch)
			batch = batch[:0]
			return err
		}
		for _, item := range conv.GetMessages() {
			msg, err := e.cli.ParseWebMessage(j, item.GetMessage())
			if err != nil {
				continue
			}
			// Keep a direct page under one identity even if the client's
			// mapping becomes available halfway through filing it.
			sender := id
			if msg.Info.Sender.ToNonAD() != j {
				sender = e.canonical(msg.Info.Sender)
			}
			if edit := editOf(msg, id, sender); edit != nil {
				// Its target may be in this batch, in an earlier page, or
				// still on the way. Refresh visible targets even when this
				// chunk was requested to fill a different part of the chat.
				if err := flush(); err != nil {
					return err
				}
				changed, err := e.applyEdit(edit)
				if err != nil {
					return err
				}
				if changed && watching {
					changes = append(changes, edit.target)
				}
				continue
			}
			if parent, clip, ok := motionClip(unwrap(msg.Message)); ok {
				if err := flush(); err != nil {
					return err
				}
				if err := e.motionArrived(id, parent, clip); err != nil {
					return err
				}
				continue
			}
			m := parseMessage(msg, id, sender)
			m.Order = int64(item.GetMsgOrderID())
			e.nameQuote(&m)
			switch m.Kind {
			case kindProtocol:
				continue
			case kindPollUpdate, kindPin:
				if err := flush(); err != nil {
					return err
				}
				var err error
				if m.Kind == kindPin {
					err = e.pinMessage(msg, id, sender)
				} else {
					err = e.pollVote(msg)
				}
				if err != nil {
					return err
				}
				continue
			case kindReaction:
				if err := flush(); err != nil {
					return err
				}
				if err := e.historyReaction(msg, id, sender); err != nil {
					return err
				}
				if watching && !onDemand {
					changes = append(changes, unwrap(msg.Message).GetReactionMessage().GetKey().GetID())
				}
				continue
			}
			if m.Deleted {
				if err := flush(); err != nil {
					return err
				}
				if err := e.arch.UpdateMessage(id, m.ID, revoked); err != nil && !noRows(err) {
					return err
				}
				if watching && !onDemand {
					changes = append(changes, m.ID)
				}
				continue
			}
			if m.Kind == kindPoll && len(msg.SourceWebMsg.GetPollUpdates()) > 0 {
				polls = append(polls, msg)
			}
			if m.Kind == store.KindImage {
				photos = append(photos, m.ID)
			}
			if m.Kind == store.KindCall {
				calls = append(calls, m)
			}
			kept = append(kept, m.ID)
			batch = append(batch, m)
			if watching && !onDemand && oldest != 0 {
				if m.Timestamp < oldest {
					earlier = true
				} else {
					changes = append(changes, m.ID)
				}
			}
			if m.Timestamp > latest.Timestamp {
				latest = m
			}
			if len(batch) >= 128 {
				if err := flush(); err != nil {
					return err
				}
			}
		}
		if err := flush(); err != nil {
			return err
		}
		for _, p := range polls {
			if err := e.pollSnapshots(p, id); err != nil {
				return err
			}
		}
		for _, photo := range photos {
			e.pendingMotion(id, photo)
		}
		for _, call := range calls {
			e.retireCallTwins(call)
		}
		// The phone may have read, or reacted to, messages it sends only now.
		if _, err := e.settleFiled(id, kept); err != nil {
			return err
		}
		if latest.ID != "" {
			if err := e.arch.UpdateChat(id, func(c *store.Chat) {
				if latest.Timestamp >= c.LastActivity {
					c.LastActivity = latest.Timestamp
					c.Preview = summary(latest)
				}
			}); err != nil {
				return err
			}
		}
		if onDemand {
			answered = append(answered, filed{id, !conv.GetEndOfHistoryTransfer()})
		} else if len(kept) == 0 {
			// A conversation of system notices alone (stub) is no chat on
			// the phone either.
			e.dropIfEmpty(id, false)
		}
		if watching {
			e.refreshHistory(id, oldest, changes, earlier)
		}
	}
	if !onDemand {
		e.emitChats()
		return nil
	}
	for _, f := range answered {
		e.emitChat(f.chat)
		e.answerOlder(f.chat, f.more)
	}
	return nil
}

func (e *Engine) waitForHistory() {
	var timer *time.Timer
	timer = time.AfterFunc(e.syncQuiet, func() {
		e.post(func() {
			if e.syncTimer == timer {
				e.setSyncing(false)
			}
		})
	})
	e.syncTimer = timer
}

// refreshHistory merges only the rows that fall in the loaded transcript.
// Older rows stay on disk until the reader scrolls up. An empty transcript
// gets just the newest page, even during a large initial sync.
func (e *Engine) refreshHistory(chat string, oldest int64, changes []string, earlier bool) {
	if oldest == 0 {
		e.refreshEmptyHistory(chat)
		return
	}
	for ids := range slices.Chunk(changes, 128) {
		rows, err := e.arch.HistoryUpdates(chat, oldest, ids)
		if err != nil {
			slog.Warn("zapfast wa: reading synced changes", "err", err)
			return
		}
		if len(rows) > 0 {
			e.emitMessages(chat, rows, false, false)
		}
	}
	if earlier {
		e.emitOlderFetched(chat, true, true)
	}
}

func (e *Engine) refreshEmptyHistory(chat string) bool {
	rows, more, err := e.arch.Messages(chat, "", page)
	if err != nil {
		slog.Warn("zapfast wa: reading synced history", "err", err)
		return false
	}
	if len(rows) == 0 {
		return false
	}
	e.historyWindows[chat] = rows[0].Timestamp
	e.emitMessages(chat, rows, false, !more)
	return true
}

func (e *Engine) historyReaction(msg *events.Message, chat, sender string) error {
	x := unwrap(msg.Message).GetReactionMessage()
	at := x.GetSenderTimestampMS()
	if at <= 0 {
		at = msg.Info.Timestamp.UnixMilli()
	}
	_, err := e.arch.ApplyReaction(chat, x.GetKey().GetID(), store.Reaction{Sender: sender, Emoji: x.GetText(), Timestamp: at / 1000}, at)
	if noRows(err) {
		// Its target may come in a later chunk (early.go).
		e.early.waitReaction(earlyReaction{chat: chat, target: x.GetKey().GetID(), sender: sender, emoji: x.GetText(), at: at}, time.Now())
		return nil
	}
	return err
}

// answerOlder completes the request an on-demand chunk answers: the
// archived page before the request's anchor, then OlderFetched. A chunk
// nobody here asked for (a poll's request, one from before a restart)
// only says, quietly, that the archive has more to page.
func (e *Engine) answerOlder(chat string, more bool) {
	r := e.older[chat]
	if r == nil {
		e.olderFetched(chat, more, true)
		return
	}
	r.timer.Stop()
	delete(e.older, chat)
	if r.background {
		e.olderFetched(chat, more, true)
		return
	}
	page, localMore, err := e.arch.Messages(chat, r.before, olderShown)
	if err != nil && !noRows(err) {
		slog.Warn("zapfast wa: reading older messages", "err", err)
	}
	if err == nil {
		e.emitMessages(chat, page, true, !localMore)
	}
	e.olderFetched(chat, more, false)
}

func (e *Engine) olderFetched(chat string, more, silent bool) {
	e.emitOlderFetched(chat, more, silent)
	e.pumpPrefetch()
}

func (e *Engine) emitOlderFetched(chat string, more, silent bool) {
	ev := abi.Event{Tag: abi.EventTagOlderFetched}
	ev.OlderFetched = abi.EventOlderFetched{Chat: b(chat), More: more, Silent: silent}
	e.out.Emit(&ev)
}

// History may arrive between an empty LoadChat and WatchHistory, or under
// a privacy ID that becomes known while waiting. Paging before the archive's
// oldest row would skip that entire first page.
func (e *Engine) finishLocalHistory(chat string) bool {
	if oldest, watching := e.historyWindows[chat]; !watching || oldest != 0 {
		return false
	}
	if _, err := e.recoverContactHistory(chat); err != nil {
		slog.Warn("zapfast wa: reconciling chat history", "err", err)
	}
	c, err := e.arch.Chat(chat)
	if err != nil {
		return false
	}
	// A merged lock closes the previously unlocked pane. Finish its wait
	// without sending it the contents of the locked chat.
	if !c.Locked {
		loaded := e.refreshEmptyHistory(chat)
		if !loaded && !c.HistoryStart {
			return false
		}
	}
	if r := e.older[chat]; r != nil {
		r.timer.Stop()
		delete(e.older, chat)
	}
	e.olderFetched(chat, !c.HistoryStart, false)
	return true
}

// fetchOlder asks the phone for messages before the archive's oldest. A
// miss raises no error: the transcript's top offers Retry instead.
func (e *Engine) fetchOlder(chat string) {
	if r := e.older[chat]; r != nil {
		r.background = false
		return
	}
	if c, err := e.arch.Chat(chat); err == nil && c.HistoryStart {
		// The phone already said it has nothing older.
		e.olderFetched(chat, false, false)
		return
	}
	anchor, err := e.arch.OldestMessage(chat)
	if noRows(err) {
		anchor = store.Message{ChatID: chat, Timestamp: time.Now().Unix()}
	} else if err != nil {
		slog.Warn("zapfast wa: reading history anchor", "err", err)
		e.olderFetched(chat, true, false)
		return
	}
	e.requestHistory(chat, anchor, false)
}

// reloadHistory asks the phone again for what precedes a message, to fill
// a gap inside the history.
func (e *Engine) reloadHistory(chat, id string) {
	if e.older[chat] != nil {
		return
	}
	anchor, err := e.arch.Message(chat, id)
	if err != nil {
		e.olderFetched(chat, true, false)
		e.emitError("This message is no longer in the archive")
		return
	}
	e.requestHistory(chat, anchor, true)
}

func (e *Engine) requestHistory(chat string, anchor store.Message, reload bool) {
	j, ok := jidOf(chat)
	if !ok || !e.cli.IsConnected() {
		// Offline: the banner shows the state, and the reader asks again.
		e.olderFetched(chat, true, false)
		return
	}
	e.requestHistoryFrom(chat, j, anchor, reload)
}

// Keep the request keyed by the open chat, even when asking for its
// alternate address. An answer to either attempt finishes the same page.
func (e *Engine) requestHistoryFrom(chat string, j types.JID, anchor store.Message, reload bool) {
	e.olderNext++
	serial := e.olderNext
	r := &olderRequest{before: anchor.ID, reload: reload, serial: serial}
	wait := e.olderPatience
	if anchor.ID == "" {
		wait = min(wait, firstPagePatience)
	}
	r.timer = time.AfterFunc(wait, func() { e.post(func() { e.olderExpired(chat, serial, j) }) })
	e.older[chat] = r
	msg := historyRequest(e.messageKey(j, anchor), anchor.Timestamp, phoneBatch)
	cli := e.cli
	e.job(func(ctx context.Context) func() {
		if _, err := cli.SendPeerMessage(ctx, msg); err != nil {
			return func() {
				e.olderFailed(chat, serial, "Could not request older messages from your phone: "+err.Error())
			}
		}
		return nil
	})
}

// Only an empty, still-visible direct chat tries the other ID, once.
func (e *Engine) olderExpired(chat string, serial uint64, requested types.JID) {
	r := e.older[chat]
	if r == nil || r.serial != serial {
		return
	}
	if oldest, watching := e.historyWindows[chat]; watching && oldest == 0 && !r.background && r.before == "" {
		if e.finishLocalHistory(chat) {
			return
		}
		if lid := e.contactLID(requested); !lid.IsEmpty() && e.cli.IsConnected() {
			e.requestHistoryFrom(chat, lid, store.Message{ChatID: chat, Timestamp: time.Now().Unix()}, r.reload)
			return
		}
	}
	e.olderFailed(chat, serial, "Your phone did not send older messages. Check that it is online")
}

func (e *Engine) olderFailed(chat string, serial uint64, reason string) {
	r := e.older[chat]
	if r == nil || r.serial != serial {
		return
	}
	r.timer.Stop()
	delete(e.older, chat)
	if r.background {
		e.pumpPrefetch()
		return
	}
	e.olderFetched(chat, true, false)
	if r.reload {
		e.emitError(reason)
	}
}

// messageKey is the key of a stored message in chat, as whatsmeow's
// BuildMessageKey makes it.
func (e *Engine) messageKey(chat types.JID, m store.Message) *waCommon.MessageKey {
	k := &waCommon.MessageKey{FromMe: proto.Bool(m.FromMe), ID: proto.String(m.ID), RemoteJID: proto.String(chat.String())}
	if !m.FromMe && chat.Server != types.DefaultUserServer && chat.Server != types.HiddenUserServer && m.Sender != "" {
		k.Participant = proto.String(m.Sender)
	}
	return k
}

// historyRequest is whatsmeow's BuildHistorySyncRequest for the messages
// before key (sent at timestamp, Unix seconds).
func historyRequest(key *waCommon.MessageKey, timestamp int64, count int) *waE2E.Message {
	return &waE2E.Message{
		ProtocolMessage: &waE2E.ProtocolMessage{
			Type: waE2E.ProtocolMessage_PEER_DATA_OPERATION_REQUEST_MESSAGE.Enum(),
			PeerDataOperationRequestMessage: &waE2E.PeerDataOperationRequestMessage{
				PeerDataOperationRequestType: waE2E.PeerDataOperationRequestType_HISTORY_SYNC_ON_DEMAND.Enum(),
				HistorySyncOnDemandRequest: &waE2E.PeerDataOperationRequestMessage_HistorySyncOnDemandRequest{
					ChatJID:         key.RemoteJID,
					OldestMsgID:     key.ID,
					OldestMsgFromMe: key.FromMe,
					// Despite its name, the field takes seconds.
					OnDemandMsgCount:     proto.Int32(int32(count)),
					OldestMsgTimestampMS: proto.Int64(timestamp),
				},
			},
		},
	}
}

// resendRequest is whatsmeow's BuildUnavailableMessageRequest for keys:
// the phone sends its copies of the messages back.
func resendRequest(keys ...*waCommon.MessageKey) *waE2E.Message {
	var asks []*waE2E.PeerDataOperationRequestMessage_PlaceholderMessageResendRequest
	for _, k := range keys {
		asks = append(asks, &waE2E.PeerDataOperationRequestMessage_PlaceholderMessageResendRequest{MessageKey: k})
	}
	return &waE2E.Message{
		ProtocolMessage: &waE2E.ProtocolMessage{
			Type: waE2E.ProtocolMessage_PEER_DATA_OPERATION_REQUEST_MESSAGE.Enum(),
			PeerDataOperationRequestMessage: &waE2E.PeerDataOperationRequestMessage{
				PeerDataOperationRequestType:    waE2E.PeerDataOperationRequestType_PLACEHOLDER_MESSAGE_RESEND.Enum(),
				PlaceholderMessageResendRequest: asks,
			},
		},
	}
}
