package synth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"

	"zapfast/gocore/av"
	"zapfast/gocore/store"
)

// Me is the account.
var Me = types.NewJID("15550001111", types.DefaultUserServer)

// Shape is how large an account is. The zero value of a field takes
// Real's.
type Shape struct {
	Seed     uint64
	Chats    int // chats in the list, a quarter of them groups
	Contacts int // people in the address book
	Long     int // messages of the longest chat, Person(0)'s
	Messages int // messages of all the others together, a few chats having most
	Photos   int // photo files the picture messages share
	Stickers int // sticker files, one in four animated
	Avatars  int // chats with a profile picture in the cache
}

// Real is an account some years old: thousands of chats, one of 50,000
// messages, photos, stickers and profile pictures on disk.
var Real = Shape{Seed: 1, Chats: 3000, Contacts: 1500, Long: 50_000, Messages: 150_000, Photos: 240, Stickers: 64, Avatars: 2000}

const (
	firstPerson = 4_915_500_000_000
	firstGroup  = 120_363_025_000_000_000
	shapeFile   = "synthetic.json"
	// newest is when the newest message was sent: fixed, so that an
	// account's dates do not depend on the day it was made.
	newest = 1_790_000_000
)

// Person is person i, Person(0) the longest chat's.
func Person(i int) types.JID {
	return types.NewJID(fmt.Sprint(firstPerson+i), types.DefaultUserServer)
}

func personIndex(j types.JID) (int, bool) {
	var n int
	if j.Server != types.DefaultUserServer {
		return 0, false
	}
	if _, err := fmt.Sscan(j.User, &n); err != nil || n < firstPerson {
		return 0, false
	}
	return n - firstPerson, true
}

// Group is group i.
func Group(i int) types.JID { return types.NewJID(fmt.Sprint(firstGroup+i), types.GroupServer) }

var (
	firsts = strings.Fields("Ada Grace Katherine Alan Edsger Barbara Donald Margaret Linus Radia Hedy Dennis Ken Frances Joan Mary Annie Sophie Niklaus Tony Leslie Shafi Lynn Adele Jean Evelyn Betty Kathleen Ruth Marlyn")
	lasts  = strings.Fields("Lovelace Hopper Johnson Turing Dijkstra Liskov Knuth Hamilton Perlman Lamarr Ritchie Thompson Allen Clarke Jackson Easley Wilson Wirth Hoare Lamport Goldwasser Conway Goldberg Bartik Holberton Antonelli Teitelbaum Meltzer Sammet Spence")
	words  = strings.Fields("the a I you we to and is it of in that for on with this be have not are at but do what so can will just my from as your me if or all no when there about out up like time how then one now they know get here see good think go going want need tomorrow tonight later maybe again already sorry thanks great really dinner train meeting photo weekend home work call sent coming ready almost around coffee house address number ticket flight morning evening question answer picture video document agora você obrigado amanhã então também até não está muito fazer")
	emojis = []string{"👍", "❤️", "😂", "🙏", "😮", "🎉"}
)

func name(i int) string { return firsts[i%len(firsts)] + " " + lasts[(i/len(firsts)+i*7)%len(lasts)] }

func contact(i int) types.ContactInfo {
	return types.ContactInfo{Found: true, FirstName: firsts[i%len(firsts)], FullName: name(i), PushName: firsts[i%len(firsts)]}
}

// Keys are the account's keys: one constant, so nothing touches the
// Keychain.
type Keys struct{}

func (Keys) Get(string) ([]byte, error) { return bytes.Repeat([]byte{0x5a}, 32), nil }
func (Keys) Set(string, []byte) error   { return nil }

// StateDir and CacheDir are the roots a synthetic account in dir opens on
// (core.Config).
func StateDir(dir string) string { return filepath.Join(dir, "state") }
func CacheDir(dir string) string { return filepath.Join(dir, "cache") }

// Load is the shape of the account Generate made in dir.
func Load(dir string) (Shape, error) {
	var s Shape
	data, err := os.ReadFile(filepath.Join(dir, shapeFile))
	if err == nil {
		err = json.Unmarshal(data, &s)
	}
	return s, err
}

type generator struct {
	Shape
	r        *rand.Rand
	media    string
	photos   []string
	thumbs   [][]byte
	stickers []string
	arch     *store.Archive
}

// Generate makes the account in dir, which must not exist yet, and says how
// it goes on log.
func Generate(dir string, s Shape, log func(format string, args ...any)) error {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	g := &generator{Shape: s, r: rand.New(rand.NewPCG(s.Seed, 7))}
	state, cache := filepath.Join(StateDir(dir), "accounts", "1"), filepath.Join(CacheDir(dir), "accounts", "1")
	g.media = filepath.Join(cache, "media")
	if err := os.MkdirAll(g.media, 0o700); err != nil {
		return err
	}
	t0 := time.Now()
	if err := g.files(filepath.Join(cache, "avatars")); err != nil {
		return err
	}
	log("files: %v", time.Since(t0).Round(time.Millisecond))
	acct, err := store.OpenAccount(context.Background(), state, Keys{}, nil)
	if err != nil {
		return err
	}
	defer acct.Close()
	g.arch = acct.Archive
	t0 = time.Now()
	total := 0
	for i := range s.Chats {
		n, err := g.chat(i)
		if err != nil {
			return err
		}
		total += n
	}
	log("%d messages in %d chats: %v", total, s.Chats, time.Since(t0).Round(time.Millisecond))
	data, _ := json.MarshalIndent(s, "", "  ")
	return os.WriteFile(filepath.Join(dir, shapeFile), data, 0o600)
}

// Chat is the chat i of the list: a group every fourth.
func Chat(i int) types.JID {
	if i%4 == 3 {
		return Group(i)
	}
	return Person(i)
}

func (g *generator) chat(i int) (int, error) {
	id := Chat(i)
	n := g.Long
	if i > 0 { // about 1/i of the rest: a few chats have most of it
		n = 1 + int(float64(g.Messages)/float64(i)/8)
	}
	c := store.Chat{ID: id.String(), Kind: "direct"}
	var members []string
	if id.Server == types.GroupServer {
		c.Kind, c.Name = "group", "Group "+lasts[i%len(lasts)]+" "+fmt.Sprint(i)
		for m := range 4 + g.r.IntN(120) {
			members = append(members, Person((i*13+m*7)%4000).String())
		}
		c.Participants = append([]string{Me.String()}, members...)
	}
	end := int64(newest - i*i*7 - i*600)
	step := int64(1 + 63_072_000/max(n, 60)) // two years at most
	batch := make([]store.Message, 0, 128)
	var last store.Message
	for m := range n {
		x := g.message(id, members, i, m, end-int64(n-1-m)*step)
		batch = append(batch, x)
		last = x
		if len(batch) == cap(batch) || m == n-1 {
			if err := g.arch.SaveMessages(batch); err != nil {
				return 0, err
			}
			batch = batch[:0]
		}
	}
	c.LastActivity, c.Preview = last.Timestamp, last.Text
	if i%9 == 2 {
		c.Unread = 1 + i%7
	}
	c.Pinned = i < 3
	c.Archived = i%23 == 5
	return n, g.arch.UpsertChat(c)
}

// Text is a message's made-up body.
func text(r *rand.Rand) string {
	n := 2 + r.IntN(12)
	if r.IntN(12) == 0 {
		n = 40 + r.IntN(80)
	}
	var b strings.Builder
	for i := range n {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(words[r.IntN(len(words))])
	}
	switch r.IntN(24) {
	case 0:
		b.WriteString(" https://example.com/" + words[r.IntN(len(words))])
	case 1, 2:
		b.WriteString(" " + emojis[r.IntN(len(emojis))])
	}
	return b.String()
}

// Text is Incoming's body number i.
func Text(i int) string { return text(rand.New(rand.NewPCG(uint64(i), 3))) }

func (g *generator) bytes(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(g.r.Uint32())
	}
	return b
}

func (g *generator) message(chat types.JID, members []string, ci, mi int, ts int64) store.Message {
	m := store.Message{ID: fmt.Sprintf("3A%05X%08X%05X", ci, mi, g.r.Uint32()&0xfffff), ChatID: chat.String(), Sender: chat.String(), Timestamp: ts, Order: int64(mi + 1), Status: "delivered", Kind: "text"}
	if g.r.IntN(5) < 2 {
		m.FromMe, m.Sender, m.Status = true, Me.String(), "read"
	} else if len(members) > 0 {
		m.Sender = members[g.r.IntN(len(members))]
		if j, err := types.ParseJID(m.Sender); err == nil {
			p, _ := personIndex(j)
			m.SenderName = firsts[p%len(firsts)]
		}
	}
	p := &waE2E.Message{}
	switch k := g.r.IntN(100); {
	case k < 7 && len(g.photos) > 0:
		i := g.r.IntN(len(g.photos))
		m.Kind = store.KindImage
		m.Media = &store.Media{Path: g.photos[i], MIME: "image/jpeg", Size: 240_000, Width: 1600, Height: 1200, Thumbnail: g.thumbs[i]}
		if k == 0 {
			m.Text = text(g.r)
		}
		p.ImageMessage = &waE2E.ImageMessage{URL: proto.String("https://mmg.example/" + hex.EncodeToString(g.bytes(40))), Mimetype: proto.String("image/jpeg"),
			Caption: proto.String(m.Text), FileSHA256: g.bytes(32), FileLength: proto.Uint64(240_000), Height: proto.Uint32(1200), Width: proto.Uint32(1600),
			MediaKey: g.bytes(32), FileEncSHA256: g.bytes(32), DirectPath: proto.String("/v/" + hex.EncodeToString(g.bytes(40))), JPEGThumbnail: g.thumbs[i]}
	case k < 12 && len(g.stickers) > 0:
		i := g.r.IntN(len(g.stickers))
		m.Kind = "sticker"
		m.Media = &store.Media{Path: g.stickers[i], MIME: "image/webp", Size: 30_000, Width: 512, Height: 512, Animated: i%4 == 0}
		p.StickerMessage = &waE2E.StickerMessage{URL: proto.String("https://mmg.example/" + hex.EncodeToString(g.bytes(40))), FileSHA256: g.bytes(32), FileEncSHA256: g.bytes(32),
			MediaKey: g.bytes(32), Mimetype: proto.String("image/webp"), Height: proto.Uint32(512), Width: proto.Uint32(512), DirectPath: proto.String("/v/" + hex.EncodeToString(g.bytes(40))),
			FileLength: proto.Uint64(30_000), IsAnimated: proto.Bool(i%4 == 0)}
	default:
		m.Text = text(g.r)
		x := &waE2E.ExtendedTextMessage{Text: proto.String(m.Text), ContextInfo: &waE2E.ContextInfo{}}
		if g.r.IntN(10) == 0 {
			q := &store.Quote{ID: fmt.Sprintf("3AQ%015X", g.r.Uint64()>>4), Sender: m.Sender, Text: text(g.r), Kind: "text"}
			m.Quote = q
			x.ContextInfo.StanzaID, x.ContextInfo.Participant = proto.String(q.ID), proto.String(q.Sender)
			x.ContextInfo.QuotedMessage = &waE2E.Message{Conversation: proto.String(q.Text)}
		}
		p.ExtendedTextMessage = x
	}
	p.MessageContextInfo = &waE2E.MessageContextInfo{MessageSecret: g.bytes(32)}
	if g.r.IntN(16) == 0 {
		m.Reactions = append(m.Reactions, store.Reaction{Sender: chat.String(), Emoji: emojis[g.r.IntN(len(emojis))], Timestamp: ts + 30})
	}
	m.Raw, _ = proto.Marshal(p)
	return m
}

// picture is a made-up photo: smooth colour with some grain, so that its
// JPEG is about as large as a phone's.
func picture(r *rand.Rand, w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	a, b, c := r.IntN(256), r.IntN(256), 1+r.IntN(5)
	for y := range h {
		for x := range w {
			n := int(r.Uint32() & 15)
			m.SetRGBA(x, y, color.RGBA{uint8((x*255/w + a + n) & 255), uint8((y*255/h*c + b + n) & 255), uint8(((x+y)*255/(w+h) + n) & 255), 255})
		}
	}
	return m
}

func jpegOf(m image.Image, q int) []byte {
	var b bytes.Buffer
	jpeg.Encode(&b, m, &jpeg.Options{Quality: q})
	return b.Bytes()
}

// each runs f for 0 to n-1, four at a time.
func each(n int, f func(i int) error) error {
	var next atomic.Int64
	errs := make([]error, 4)
	var wg sync.WaitGroup
	for w := range errs {
		wg.Go(func() {
			for i := int(next.Add(1) - 1); i < n && errs[w] == nil; i = int(next.Add(1) - 1) {
				errs[w] = f(i)
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// files writes the photos, the stickers and the profile pictures, each
// from a seed of its own.
func (g *generator) files(avatars string) error {
	if err := os.MkdirAll(avatars, 0o700); err != nil {
		return err
	}
	seeded := func(kind, i int) *rand.Rand { return rand.New(rand.NewPCG(g.Seed, uint64(kind<<32+i))) }
	g.photos, g.thumbs, g.stickers = make([]string, g.Photos), make([][]byte, g.Photos), make([]string, g.Stickers)
	if err := each(g.Photos, func(i int) error {
		r := seeded(1, i)
		g.photos[i] = filepath.Join(g.media, fmt.Sprintf("photo-%04d.jpg", i))
		g.thumbs[i] = jpegOf(picture(r, 100, 75), 50)
		return os.WriteFile(g.photos[i], jpegOf(picture(r, 1600, 1200), 72), 0o600)
	}); err != nil {
		return err
	}
	if err := each(g.Stickers, func(i int) error {
		var data []byte
		var err error
		if i%4 > 0 {
			data, err = av.EncodeWebP(sticker(i, 0), 80)
		} else {
			var list []av.WebPFrame
			for f := range 16 {
				list = append(list, av.WebPFrame{Image: sticker(i, f), Duration: 60 * time.Millisecond})
			}
			data, err = av.EncodeAnimatedWebP(list, 60)
		}
		if err != nil {
			return err
		}
		g.stickers[i] = filepath.Join(g.media, fmt.Sprintf("sticker-%03d.webp", i))
		return os.WriteFile(g.stickers[i], data, 0o600)
	}); err != nil {
		return err
	}
	return each(min(g.Avatars, g.Chats), func(i int) error {
		// wa.cacheName: a profile picture's file is named by its id's digest.
		sum := sha256.Sum256([]byte(Chat(i).String()))
		return os.WriteFile(filepath.Join(avatars, hex.EncodeToString(sum[:])+".jpg"), jpegOf(picture(seeded(2, i), 192, 192), 75), 0o600)
	})
}

// sticker is frame f of sticker i: a disc on nothing, which turns.
func sticker(i, f int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, 512, 512))
	for y := range 512 {
		for x := range 512 {
			dx, dy := x-256, y-256
			if dx*dx+dy*dy < 240*240 {
				m.SetNRGBA(x, y, color.NRGBA{uint8(i*37 + x/3 + f*12), uint8(i*91 + y/3), uint8(i*53 + (x+y)/5 + f*8), 255})
			}
		}
	}
	return m
}
