package state

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"zapfast/format"
)

// Text Zap reads out of media on this Mac: voice notes transcribed with the
// system's on-device speech recognition (internal/speech) and the text in
// pictures (internal/ocr). Nothing leaves the computer. The text is kept
// beside the account's media, in Cache/accounts/<id>/derived-text.json,
// as readable as the media it comes from, and goes with the account. In
// the demo and tests (no cache folder) it is kept in memory only.
//
// Workers write here and the main thread reads, so the store has a lock;
// reading allocates nothing.

// DeriveStatus is how far a message's text has got.
type DeriveStatus uint8

const (
	DeriveNone    DeriveStatus = iota // not asked for
	DerivePending                     // a worker is on it
	DeriveDone                        // Text holds it (maybe empty: nothing found)
	DeriveFailed                      // Text holds why
)

// TextLine is a line of text found in a picture, and where: X, Y, W, H are
// fractions of the picture's size, from its top left corner.
type TextLine struct {
	Text       string     `json:"t"`
	X, Y, W, H float32    `json:"-"`
	Box        [4]float32 `json:"b"`
}

// Derived is one message's text.
type Derived struct {
	Status DeriveStatus `json:"-"`
	Chat   string       `json:"c"`
	Text   string       `json:"x,omitempty"`
	Lines  []TextLine   `json:"l,omitempty"` // a picture's lines
	Err    string       `json:"-"`
	fold   []byte       // Text folded, for the search
}

type derivedStore struct {
	mu     sync.Mutex
	loaded bool
	path   string // "" in memory only
	voice  map[string]*Derived
	image  map[string]*Derived
	dirty  bool
	saveAt time.Time
}

type derivedFile struct {
	Voice map[string]*Derived `json:"voice,omitempty"`
	Image map[string]*Derived `json:"image,omitempty"`
}

// derivedSaveDelay is how long after a change the file is written.
const derivedSaveDelay = 2 * time.Second

func (a *Account) derived() *derivedStore {
	d := &a.derivedText
	if !d.loaded {
		d.loaded = true
		d.voice, d.image = map[string]*Derived{}, map[string]*Derived{}
		if dir := string(a.Model.CacheDir); dir != "" {
			d.path = filepath.Join(filepath.Dir(filepath.Clean(dir)), "derived-text.json")
			d.read()
		}
	}
	return d
}

func (d *derivedStore) read() {
	b, err := os.ReadFile(d.path)
	if err != nil {
		return
	}
	var f derivedFile
	if json.Unmarshal(b, &f) != nil {
		return
	}
	for id, x := range f.Voice {
		if x != nil {
			x.Status = DeriveDone
			x.fold = format.AppendFold(nil, x.Text)
			d.voice[id] = x
		}
	}
	for id, x := range f.Image {
		if x != nil {
			x.Status = DeriveDone
			for i := range x.Lines {
				l := &x.Lines[i]
				l.X, l.Y, l.W, l.H = l.Box[0], l.Box[1], l.Box[2], l.Box[3]
			}
			x.fold = format.AppendFold(nil, x.Text)
			d.image[id] = x
		}
	}
}

// Transcript is the voice note msg's text and how far it has got.
func (a *Account) Transcript(msg []byte) (text string, st DeriveStatus) {
	d := a.derived()
	d.mu.Lock()
	defer d.mu.Unlock()
	if x, ok := d.voice[string(msg)]; ok {
		if x.Status == DeriveFailed {
			return x.Err, x.Status
		}
		return x.Text, x.Status
	}
	return "", DeriveNone
}

// ImageText is the text found in the picture msg.
func (a *Account) ImageText(msg []byte) (Derived, bool) {
	d := a.derived()
	d.mu.Lock()
	defer d.mu.Unlock()
	if x, ok := d.image[string(msg)]; ok {
		return *x, true
	}
	return Derived{}, false
}

// BeginDerive marks msg's text pending (voice or a picture); false when it
// is pending or done already.
func (a *Account) BeginDerive(voice bool, chat, msg []byte) bool {
	d := a.derived()
	d.mu.Lock()
	defer d.mu.Unlock()
	m := d.image
	if voice {
		m = d.voice
	}
	if x, ok := m[string(msg)]; ok && x.Status != DeriveFailed {
		return false
	}
	m[string(msg)] = &Derived{Status: DerivePending, Chat: string(chat)}
	return true
}

// FinishDerive records msg's text, or err; any goroutine. The text of a
// failure is not kept on disk: it is tried again next time.
func (a *Account) FinishDerive(voice bool, msg []byte, text string, lines []TextLine, err error) {
	d := a.derived()
	d.mu.Lock()
	m := d.image
	if voice {
		m = d.voice
	}
	x, ok := m[string(msg)]
	if !ok {
		x = &Derived{}
		m[string(msg)] = x
	}
	if err != nil {
		x.Status, x.Err = DeriveFailed, err.Error()
	} else {
		x.Status, x.Text, x.Lines = DeriveDone, strings.TrimSpace(text), lines
		for i := range x.Lines {
			l := &x.Lines[i]
			l.Box = [4]float32{l.X, l.Y, l.W, l.H}
		}
		x.fold = format.AppendFold(nil, x.Text)
		d.dirty, d.saveAt = true, time.Now().Add(derivedSaveDelay)
	}
	d.mu.Unlock()
	if a.st != nil {
		a.st.Wake()
	}
}

// ImageHit is a picture whose text matched a search.
type ImageHit struct {
	Chat, Msg string
	Line      string // the first line that matched
}

// SearchImageText appends to dst the pictures whose text holds needle
// (folded with format.AppendFold), at most limit.
func (a *Account) SearchImageText(dst []ImageHit, needle []byte, limit int) []ImageHit {
	if len(needle) == 0 {
		return dst
	}
	d := a.derived()
	d.mu.Lock()
	defer d.mu.Unlock()
	var fold []byte
	for id, x := range d.image {
		if len(dst) >= limit {
			break
		}
		if x.Status != DeriveDone || !bytes.Contains(x.fold, needle) {
			continue
		}
		line := x.Text
		for _, l := range x.Lines {
			fold = format.AppendFold(fold[:0], l.Text)
			if bytes.Contains(fold, needle) {
				line = l.Text
				break
			}
		}
		dst = append(dst, ImageHit{Chat: x.Chat, Msg: id, Line: line})
	}
	return dst
}

// saveDerived writes the account's derived text once it settled (Pump).
func (a *Account) saveDerived(force bool) {
	d := &a.derivedText
	d.mu.Lock()
	if !d.dirty || d.path == "" || !force && time.Now().Before(d.saveAt) {
		d.mu.Unlock()
		return
	}
	d.dirty = false
	f := derivedFile{Voice: map[string]*Derived{}, Image: map[string]*Derived{}}
	for id, x := range d.voice {
		if x.Status == DeriveDone {
			c := *x
			f.Voice[id] = &c
		}
	}
	for id, x := range d.image {
		if x.Status == DeriveDone {
			c := *x
			f.Image[id] = &c
		}
	}
	path := d.path
	d.mu.Unlock()
	write := func() {
		b, err := json.Marshal(&f)
		if err == nil {
			err = os.MkdirAll(filepath.Dir(path), 0o700)
		}
		if err == nil {
			tmp := path + ".tmp"
			if err = os.WriteFile(tmp, b, 0o600); err == nil {
				err = os.Rename(tmp, path)
			}
		}
		if err != nil {
			slog.Warn("zapfast: saving the derived text", "err", err)
		}
	}
	if force {
		write()
	} else {
		go write()
	}
}

// ForgetDerive drops msg's text, so that it can be made again.
func (a *Account) ForgetDerive(voice bool, msg []byte) {
	d := a.derived()
	d.mu.Lock()
	m := d.image
	if voice {
		m = d.voice
	}
	if x, ok := m[string(msg)]; ok && x.Status != DerivePending {
		delete(m, string(msg))
		d.dirty, d.saveAt = true, time.Now().Add(derivedSaveDelay)
	}
	d.mu.Unlock()
}
