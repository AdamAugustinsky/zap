package av

import (
	"encoding/binary"
	"errors"
	"log/slog"
	"math"
	"sync"
	"time"

	"gonativeui/text"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/i18n"
	"zapfast/internal/speech"
	"zapfast/model"
	"zapfast/state"
	"zapfast/ui/screen"
)

// A voice note's transcript, made on this Mac (internal/speech) and kept
// with the account (state/derived.go): under the player, a "Transcribe"
// button, then "Transcribing…", then the text, wrapped, which selects and
// copies. With Settings.AutoTranscribe, a downloaded note transcribes as
// it comes into view. One note transcribes at a time; the rest wait.

// transcriptGap is the space between the player and its transcript.
const transcriptGap = 8.0

// transcribing is the queue of notes waiting for the recognizer.
var transcribing struct {
	mu      sync.Mutex
	running bool
	queue   []transcribeJob
}

type transcribeJob struct {
	s         *state.State
	a         *state.Account
	msg, path string
}

// startTranscript queues the note for the recognizer.
func (b *blk) startTranscript() {
	ch, ok := b.a.OpenChatView()
	if !ok || len(b.md.Path) == 0 || !b.a.BeginDerive(true, ch.ID(), b.m.ID()) {
		return
	}
	j := transcribeJob{s: b.e.S, a: b.a, msg: string(b.m.ID()), path: string(b.md.Path)}
	transcribing.mu.Lock()
	transcribing.queue = append(transcribing.queue, j)
	if transcribing.running {
		transcribing.mu.Unlock()
		return
	}
	transcribing.running = true
	transcribing.mu.Unlock()
	go runTranscripts()
}

func runTranscripts() {
	for {
		transcribing.mu.Lock()
		if len(transcribing.queue) == 0 {
			transcribing.running = false
			transcribing.mu.Unlock()
			return
		}
		j := transcribing.queue[0]
		transcribing.queue = transcribing.queue[1:]
		transcribing.mu.Unlock()
		start := time.Now()
		text, err := transcribeNote(j.a, j.path)
		slog.Info("zapfast: transcribed a voice note", "took", time.Since(start).Round(time.Millisecond), "lang", i18n.Current().Tag(), "err", err)
		j.a.FinishDerive(true, []byte(j.msg), text, nil, err)
	}
}

// transcribeNote decodes the note and has the system transcribe it.
func transcribeNote(a *state.Account, path string) (string, error) {
	c, err := decodeVoice(a.Conn, path)
	if err != nil {
		return "", err
	}
	ch := max(c.Format.Channels, 1)
	samples, err := floats(c.PCM)
	if err != nil {
		return "", err
	}
	mono := samples
	if ch > 1 {
		mono = make([]float32, len(samples)/ch)
		for i := range mono {
			var sum float32
			for k := range ch {
				sum += samples[i*ch+k]
			}
			mono[i] = sum / float32(ch)
		}
	}
	text, err := speech.Transcribe(mono, c.Format.SampleRate, i18n.Current().Tag())
	if errors.Is(err, speech.ErrNoSpeech) {
		return "", nil // done: nothing to read
	}
	return text, err
}

// transcriptError is why a note was not transcribed, as the person reads it.
func transcriptError(msg string) string {
	switch msg {
	case speech.ErrDenied.Error():
		return i18n.T("Zap may not use speech recognition. Allow it in System Settings → Privacy & Security.")
	case speech.ErrNoOnDevice.Error():
		return i18n.T("This Mac cannot transcribe your system's language on the device.")
	case speech.ErrUnavailable.Error():
		return i18n.T("Speech recognition is not available.")
	}
	return i18n.T("Could not transcribe this message.")
}

var (
	trFonts [1]text.FontKey
	trPara  text.Para
	trStyle ui.RichStyles
	trFont  text.FontKey
)

// transcriptText is what shows under the note now: the text, or a line
// saying how it stands; button is true when it is the Transcribe button.
func (b *blk) transcriptText() (s string, button, wrap bool) {
	if !b.md.Voice || len(b.md.Path) == 0 {
		return "", false, false
	}
	t, st := b.a.Transcript(b.m.ID())
	switch st {
	case state.DerivePending:
		return i18n.T("Transcribing…"), false, false
	case state.DeriveDone:
		if t == "" {
			return i18n.T("No speech recognized"), false, false
		}
		return t, false, true
	case state.DeriveFailed:
		return transcriptError(t), true, true
	}
	return i18n.T("Transcribe"), true, false
}

// transcriptH is the height of what shows under the note, w wide; 0 for
// nothing.
func (b *blk) transcriptH(w float32) float32 {
	s, _, wrap := b.transcriptText()
	if s == "" {
		return 0
	}
	if !wrap {
		return b.pt(transcriptGap) + b.lineH()
	}
	return b.pt(transcriptGap) + b.wrapH(s, w)
}

func (b *blk) wrapH(s string, w float32) float32 {
	st := &b.r.Styles[theme.StyleSubheadline]
	trFonts[0] = st.Font
	trPara = text.Para{Text: base.StrBytes(s), Fonts: trFonts[:], Width: w, LineHeight: st.Line}
	v := b.e.A.Text.Paragraph(b.e.A.Text.Layout(&trPara))
	return theme.Snap(v.Height)
}

// transcriptBuild builds what shows under the note, at y, w wide.
func (b *blk) transcriptBuild(y, w float32) {
	s, button, wrap := b.transcriptText()
	if s == "" {
		if b.md.Voice && len(b.md.Path) > 0 && b.e.S.Settings.AutoTranscribe {
			b.startTranscript()
		}
		return
	}
	if _, st := b.a.Transcript(b.m.ID()); st == state.DeriveNone && b.e.S.Settings.AutoTranscribe {
		b.startTranscript()
	}
	k, c := b.k, b.c
	y += b.pt(transcriptGap)
	st := &b.r.Styles[theme.StyleSubheadline]
	if button {
		h := st.Line
		if wrap {
			h = b.wrapH(s, w)
		}
		c.NextPos(0, y)
		c.NextFlags(base.Floating)
		pr := k.PressState(b.lbl(s, 401), base.HoverOn)
		c.NextCursor(ui.CursorPointer)
		k.BeginPress(&pr, ui.RoleButton, ui.Px(w), ui.Px(h), 0, nil)
		col := b.accent()
		if pr.Hot > 0 {
			col = theme.WithAlpha(col, 0.8)
		}
		if wrap {
			b.rich(402, s, b.dim(), 0, 0, w, h)
		} else {
			b.text(402, base.StrBytes(s), col, 0, 0, w)
		}
		k.FocusRing(pr.ID, pr.Visual, b.pt(4))
		if k.EndPress(&pr).Clicked {
			b.startTranscript()
		}
		return
	}
	if !wrap {
		b.text(403, base.StrBytes(s), b.dim(), 0, y, w)
		return
	}
	b.rich(404, s, b.ink(), 0, y, w, b.wrapH(s, w))
}

// rich builds s wrapped in the subheadline font.
func (b *blk) rich(n uint64, s string, col uint32, x, y, w, h float32) {
	c := b.c
	st := &b.r.Styles[theme.StyleSubheadline]
	if trFont != st.Font {
		trStyle = ui.RichStyles{}
		trStyle.Set(0, ui.RichStyle{Font: st.Font})
		trFont = st.Font
	}
	c.NextPos(x, y)
	c.NextSize(ui.Px(w), ui.Px(h))
	c.NextFlags(base.Floating)
	c.NextTextColor(col)
	c.NextRole(ui.RoleLabel)
	c.NextSemNameBytes(base.StrBytes(s))
	c.RichText(b.kn(n), base.StrBytes(s), nil, &trStyle, ui.RichOpts{LineHeight: st.Line})
}

// floats reads little-endian float32 PCM.
func floats(pcm []byte) ([]float32, error) {
	if len(pcm)%4 != 0 {
		return nil, errors.New("av: PCM of partial samples")
	}
	out := make([]float32, len(pcm)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(pcm[4*i:]))
	}
	return out, nil
}

// Transcribe queues voice note m for transcription (the message menu's
// Transcribe).
func Transcribe(e *screen.Env, m model.Message) {
	b := use(e, m)
	defer b.done()
	b.a.ForgetDerive(true, m.ID()) // again: in another language, say
	b.startTranscript()
}
