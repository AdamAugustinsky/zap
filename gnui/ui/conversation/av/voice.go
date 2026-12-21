package av

import (
	"strings"
	"time"

	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/base"

	"zapfast/abi"
	"zapfast/format"
	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	"zapfast/ui/conversation/mkey"
	"zapfast/ui/screen"
)

// Voice notes and audio files (zf:src/ui/conversation.rs voice_player,
// speed_pill): play and pause, the waveform (a track for an audio file) with
// the progress over it, click or drag to seek, the time, and the speed chip.

// The control row stays the same size while a download starts or a note
// plays. In a narrow pane, trade padding and metadata for a usable scrubber.
const (
	cardWidth  = 320.0 // also used by the video download card
	voiceBtn   = 36.0
	voiceGap   = 8.0
	chipW      = 44.0
	chipH      = 24.0
	barPitch   = 4.0
	barW       = 2.0
	knobRadius = 5.0
	flatBar    = 12 // a waveform not known yet: flat bars
)

type audioLayout struct {
	button, gap, chip    float32
	header, timeY, timeW float32
}

func (b *blk) audioLayout(w float32) audioLayout {
	l := audioLayout{button: b.pt(voiceBtn), gap: b.pt(voiceGap), chip: b.pt(chipW), timeW: b.pt(96)}
	if w < b.pt(200) {
		l.button, l.gap, l.chip, l.timeW = b.pt(30), b.pt(4), b.pt(40), b.pt(48)
	}
	if !b.md.Voice {
		l.header = b.pt(24)
	}
	l.timeY = l.header + l.button
	return l
}

func (b *blk) voiceSize(maxW float32) (w, h float32) {
	w = min(b.pt(cardWidth), maxW)
	return w, b.playerH(w) + b.transcriptH(w)
}

// playerH is the player's height, without the transcript under it.
func (b *blk) playerH(w float32) float32 {
	return b.audioLayout(w).timeY + b.lineH()
}

func (b *blk) voiceBuild(r screen.Rect) {
	full := r
	r.H = min(r.H, b.playerH(r.W))
	defer b.transcriptBuild(r.H, full.W)
	voice := b.md.Voice
	hasPath := len(b.md.Path) > 0
	ph, pos, total := status(b.a, b.m.ID())
	if total == 0 && b.md.HasSeconds {
		total = secs(b.md.Seconds)
	}
	l := b.audioLayout(r.W)
	if !voice {
		b.music(r.W, l.header)
	}
	x := l.button + l.gap
	waveW := r.W - x
	if hasPath {
		waveW -= l.chip + l.gap
	}
	c := b.c
	theme.At(c, 0, l.header, r.W, l.button)
	c.NextAxis(ui.AxisX)
	c.NextCross(ui.CrossCenter)
	c.NextGap(l.gap)
	c.Push(c.BoxKeyed(base.Floating, b.kn(8), nil))
	b.button(l.button, ph, hasPath, voice)
	b.wave(max(waveW, 0), l.button, ph, pos, total, voice, hasPath)
	if hasPath {
		b.chip(l.chip, b.pt(chipH))
	} else {
		b.autoDownload()
	}
	c.Pop()
	if !hasPath && b.md.State == abi.MediaStateTagFailed {
		l.timeW = r.W - x // the message footer gets its own line on failure
	}
	b.duration(x, l.timeY, min(l.timeW, r.W-x), ph, pos, total)
	if ph == playing {
		b.c.WakeIn(int64(frameStep)) // the progress moves
	}
}

// button is the round button before the waveform: download, a spinner while
// the file downloads or decodes, play or pause.
func (b *blk) button(d float32, ph phase, hasPath, voice bool) {
	k, c := b.k, b.c
	if (!hasPath && b.md.State == abi.MediaStateTagDownloading) || (hasPath && ph == loading) {
		c.NextBG(theme.WithAlpha(b.accent(), 0.14))
		c.NextRadius(d / 2)
		c.NextSize(ui.Px(d), ui.Px(d))
		c.Push(c.BoxKeyed(ui.DrawBackground, b.kn(10), nil))
		name := i18n.T("Loading…")
		if !hasPath {
			name = i18n.T("Downloading")
		}
		c.NextCenter()
		rexui.Spinner(k, b.lbl(name, 11), rexui.SpinnerOpts{Size: theme.SizeSmall})
		c.Pop()
		return
	}
	name, ic := i18n.T("Download"), icDownload
	fill, ink := b.accent(), b.col(theme.OnAccent)
	switch {
	case hasPath && ph == playing:
		name, ic = i18n.T("Pause"), icPause
	case hasPath:
		name, ic = i18n.T("Play"), icPlay
	default:
		ink = b.accent()
		if b.md.State == abi.MediaStateTagFailed {
			ink = b.col(theme.Danger)
		}
		fill = theme.WithAlpha(ink, 0.16)
	}
	pr := k.PressState(b.lbl(name, 12), base.HoverOn)
	c.NextBG(theme.MixRGBA(fill, ink, 0.10*pr.Hot+0.10*pr.Down))
	c.NextRadius(d / 2)
	c.NextCursor(ui.CursorPointer)
	k.BeginPress(&pr, ui.RoleButton, ui.Px(d), ui.Px(d), ui.DrawBackground, nil)
	if flags, disp := b.icons().Prepare(c, ic, ink); flags != 0 {
		c.NextCenter()
		c.BoxKeyed(flags, b.kn(1), disp)
	}
	k.FocusRing(pr.ID, pr.Visual, d/2)
	sig := k.EndPress(&pr)
	if !sig.Clicked || b.a == nil {
		return
	}
	if hasPath {
		toggle(b.e, b.a, b.m.ID(), b.md.Path, voice)
	} else {
		b.download(true)
	}
}

// drag is the waveform being dragged: where it last sought.
var drag struct {
	id   mkey.K
	frac float32
}

// wave is the waveform of a voice note (the track of an audio file) with
// the part played in the accent and the knob; a click or a drag seeks.
func (b *blk) wave(w, h float32, ph phase, pos, total time.Duration, voice, hasPath bool) {
	c := b.c
	frac := float32(0)
	if total > 0 {
		frac = min(float32(float64(pos)/float64(total)), 1)
	}
	played := frac * w
	name := i18n.T("Voice message")
	if !voice {
		name = i18n.T("Audio")
	}
	c.NextSize(ui.Px(w), ui.Px(h))
	c.NextRole(ui.RoleSlider)
	c.NextSemName(name)
	c.NextSemRange(0, total.Seconds(), pos.Seconds(), 5)
	flags := ui.Flags(0)
	if hasPath {
		flags |= ui.Clickable
		c.NextCursor(ui.CursorPointer)
		c.NextSemActions(ui.ActIncrement | ui.ActDecrement | ui.ActSetValue)
	}
	id := c.BoxKeyed(flags, b.kn(20), nil)
	sig := c.Signal(id)
	c.Push(id)
	// Keep the entire row clickable, with the bars centred on the track.
	bar := func(n uint64, x, width, height, radius float32, color uint32) {
		c.NextAnchor(ui.AnchorLeft, x, 0)
		c.NextSize(ui.Px(width), ui.Px(height))
		c.NextBG(color)
		c.NextRadius(radius)
		c.BoxKeyed(ui.DrawBackground, b.kn(n), nil)
	}
	acc, quiet := b.accent(), b.quiet()
	if voice {
		wave := b.waveform()
		bw := b.pt(barW)
		count := int(w / b.pt(barPitch))
		inner := h - b.pt(12)
		for i := 0; i < count; i++ {
			// Preserve short peaks when a split pane has fewer bars than samples.
			start, end := i*len(wave)/count, (i+1)*len(wave)/count
			peak := wave[start]
			for _, sample := range wave[start:end] {
				peak = max(peak, sample)
			}
			level := min(float32(peak)/100, 1)
			bh := theme.Snap(b.pt(3) + level*inner)
			bx := theme.Snap(float32(i) * (w - bw) / float32(max(count-1, 1)))
			col := quiet
			if ph != idle && ph != loading && bx+bw/2 <= played {
				col = acc
			}
			bar(uint64(i), bx, bw, bh, bw/2, col)
		}
	} else {
		th := b.pt(4)
		bar(200, 0, w, th, th/2, quiet)
		if frac > 0 {
			bar(201, 0, theme.Snap(played), th, th/2, acc)
		}
	}
	kr := b.pt(knobRadius)
	if hasPath && (!voice || ph == playing || ph == paused) && w >= 2*kr {
		kx := min(max(played, kr), w-kr)
		bar(202, theme.Snap(kx-kr), 2*kr, 2*kr, kr, acc)
	}
	if hasPath && sig.Hovering && w > 0 && total > 0 {
		x := min(max(sig.Mouse[0], 0), w)
		tick := b.pt(2)
		bar(203, min(theme.Snap(x), w-tick), tick, h-b.pt(4), tick/2, b.ink())
		t := time.Duration(float64(total) * float64(x/w))
		rexui.Tooltip(b.k, id, durationTo(c.Fmt(), t).String())
	}
	c.Pop()
	if !hasPath || b.a == nil {
		return
	}
	key := mkey.Of(b.a, b.m.ID())
	if (sig.Pressed || sig.Dragging) && w > 0 {
		f := min(max(sig.Mouse[0]/w, 0), 1)
		if sig.Pressed || drag.id != key || abs(f-drag.frac) > 0.002 {
			drag.id, drag.frac = key, f
			seek(b.e, b.a, b.m.ID(), b.md.Path, voice, f)
		}
	}
	switch {
	case sig.Action&ui.ActIncrement != 0:
		seekBy(b.m.ID(), b.a, 5*time.Second)
	case sig.Action&ui.ActDecrement != 0:
		seekBy(b.m.ID(), b.a, -5*time.Second)
	case sig.Action&ui.ActSetValue != 0 && total > 0:
		seek(b.e, b.a, b.m.ID(), b.md.Path, voice, float32(sig.ActionValue/total.Seconds()))
	}
}

// duration gives elapsed and total time while playing. A narrow player
// retains the elapsed time; the slider also exposes the full duration.
func (b *blk) duration(x, y, w float32, ph phase, pos, total time.Duration) {
	f := b.c.Fmt()
	switch {
	case len(b.md.Path) == 0 && b.md.State == abi.MediaStateTagFailed:
		tmpl := i18n.T("{error}. Click to retry.")
		if i := strings.Index(tmpl, "{error}"); i >= 0 {
			f.Str(tmpl[:i]).Str(model.S(b.failure())).Str(tmpl[i+len("{error}"):])
		} else {
			f.Str(tmpl)
		}
		b.text(21, f.Bytes(), b.col(theme.Danger), x, y, w)
		return
	case ph == playing || ph == paused:
		durationTo(f, pos)
	case total > 0:
		durationTo(f, total)
	default:
		byteSize(f, b.md.Size)
	}
	clock := f.Bytes()
	width := min(w, theme.Snap(b.textW(clock))+1)
	b.text(21, clock, b.dim(), x, y, width)
	if w > b.pt(48) {
		switch {
		case (ph == playing || ph == paused) && total > 0:
			f = durationTo(b.c.Fmt().Str(" / "), total)
		case b.md.Voice && len(b.md.Path) == 0 && b.md.Size > 0 && total > 0:
			f = byteSize(b.c.Fmt().Str(" · "), b.md.Size)
		default:
			return
		}
		if b.textW(f.Bytes()) <= w-width {
			b.text(22, f.Bytes(), b.dim(), x+width, y, w-width)
		}
	}
}

var durBuf [24]byte

// secs is a length in seconds as a duration.
func secs(n uint32) time.Duration { return time.Duration(n) * time.Second }

// durationTo appends d as util::duration does: "0:07".
func durationTo(f *ui.Fmt, d time.Duration) *ui.Fmt {
	return f.Str(model.S(format.AppendDuration(durBuf[:0], uint32(d/time.Second))))
}

// music identifies a file separately from a voice note and keeps its
// metadata out of the scrubber, even at the narrowest split width.
func (b *blk) music(w, h float32) {
	c := b.c
	theme.At(c, 0, 0, w, h)
	c.NextAxis(ui.AxisX)
	c.NextCross(ui.CrossCenter)
	c.NextGap(b.pt(4))
	c.NextRole(ui.RoleImage)
	c.NextSemName(i18n.T("Audio"))
	c.Push(c.BoxKeyed(base.Floating, b.kn(30), nil))
	if flags, disp := b.icons().Prepare(c, icMusic, b.dim()); flags != 0 {
		c.BoxKeyed(flags, b.kn(1), disp)
	}
	rexui.Label(b.k, i18n.T("Audio"), rexui.LabelOpts{Style: rexui.TextSemibold})
	if b.md.Size > 0 {
		rexui.LabelBytes(b.k, byteSize(c.Fmt().Str("· "), b.md.Size).Bytes(), rexui.LabelOpts{Style: rexui.TextCallout, Color: rexui.Of(theme.Label2)})
	}
	c.Pop()
}

// chip is the speed chip (speed_pill): it cycles 1x, 1.5x and 2x, lit above
// 1x. The rate applies at once, so it never waits for a speed to be
// prepared. The message's menu lists every speed.
func (b *blk) chip(w, h float32) {
	k, c := b.k, b.c
	sp := Speed(b.e.S)
	active := sp > 1
	label := SpeedLabel(sp)
	name := speedName(c, label, 9)
	pr := k.PressState(name, base.HoverOn)
	fill, ink := theme.WithAlpha(b.ink(), 0.09), b.ink()
	if active {
		fill, ink = b.accent(), b.col(theme.OnAccent)
	}
	fill = theme.MixRGBA(fill, ink, 0.08*pr.Hot+0.08*pr.Down)
	c.NextBG(fill)
	c.NextRadius(h / 2)
	c.NextCursor(ui.CursorPointer)
	if active {
		c.NextSemState(ui.SemSelected)
	}
	k.BeginPress(&pr, ui.RoleButton, ui.Px(w), ui.Px(h), ui.DrawBackground, nil)
	c.NextCenter()
	c.NextSize(ui.Pct(1), ui.Px(b.r.Styles[theme.StyleCallout].Line))
	c.NextAlign(ui.AlignCenter)
	c.NextFont(b.r.Styles[theme.StyleCallout].Font)
	c.NextTextColor(ink)
	c.BoxKeyed(ui.DrawText, b.kn(1), base.StrBytes(label))
	k.FocusRing(pr.ID, pr.Visual, h/2)
	sig := k.EndPress(&pr)
	rexui.Tooltip(k, pr.ID, i18n.T("Playback speed. Right-click for every speed."))
	if sig.Clicked {
		SetSpeed(b.e.S, nextCycled(sp))
	}
}

// ---- the waveform ----

// waveEnt is the waveform of one message, as its record carries it.
type waveEnt struct {
	id  mkey.K
	gen uint32
	ok  bool
	n   uint8 // bars in the record, 0: none
	v   [bars]byte
}

var waves [512]waveEnt

// heardEnt is a waveform the decoder measured for a message whose record
// had none (upstream's Player::bars).
type heardEnt struct {
	id mkey.K
	ok bool
	v  [bars]byte
}

var heard [64]heardEnt

var flat = func() (f [bars]byte) {
	for i := range f {
		f[i] = flatBar
	}
	return f
}()

func waveKey(a *state.Account, id []byte) mkey.K { return mkey.Of(a, id) }

// rememberBars keeps the waveform the decoder measured for message id of
// chat of account a.
func rememberBars(a *state.Account, chat model.ChatRef, id []byte, v *[bars]byte) {
	k := mkey.In(a, chat, id)
	heard[k.Slot(len(heard))] = heardEnt{id: k, ok: true, v: *v}
}

// waveform is the message's bars: its record's (decoded once per
// generation), else what the decoder measured, else flat ones.
func (b *blk) waveform() []byte {
	k := waveKey(b.a, b.m.ID())
	e := &waves[k.Slot(len(waves))]
	if !e.ok || e.id != k || e.gen != b.m.Gen() {
		*e = waveEnt{id: k, gen: b.m.Gen(), ok: true}
		if d := b.decoded(); d.Content.Tag == abi.ContentTagAudio {
			e.n = uint8(copy(e.v[:], d.Content.Audio.Waveform))
		}
	}
	if e.n > 0 {
		return e.v[:e.n]
	}
	if h := &heard[k.Slot(len(heard))]; h.ok && h.id == k {
		return h.v[:]
	}
	return flat[:]
}

// FooterLine is where the transcript puts an audio message's time and
// ticks (zf:src/ui/conversation.rs voice_player): the duration's line under
// the waveform, {0, y, r.W, h} in the block's coordinates, whose text
// reaches left pixels into it. ok is false for other content, and while the
// line says why a download failed (it is too long to share).
func FooterLine(e *screen.Env, m model.Message, r screen.Rect) (left, y, h float32, ok bool) {
	if m.Kind() != abi.ContentTagAudio || !Has(m) {
		return 0, 0, 0, false
	}
	b := use(e, m)
	defer b.done()
	if len(b.md.Path) == 0 && b.md.State == abi.MediaStateTagFailed {
		return 0, 0, 0, false
	}
	l := b.audioLayout(r.W)
	return l.button + l.gap + l.timeW, l.timeY, b.lineH(), true
}
