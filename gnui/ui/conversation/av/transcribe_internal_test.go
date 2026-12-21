package av

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"

	"gonativeui/media"

	"zapfast/core"
	"zapfast/internal/speech"
	"zapfast/state"
)

func pcmOf(samples ...float32) []byte {
	b := make([]byte, 4*len(samples))
	for i, s := range samples {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(s))
	}
	return b
}

// A note is decoded, mixed down to mono and handed to the recognizer; the
// answer, or why there is none, is kept with the account.
func TestTranscribingANote(t *testing.T) {
	restore := SetHooks(Hooks{Decode: func(core.Conn, string) (Clip, error) {
		return Clip{PCM: pcmOf(0.5, 0.1, -0.5, -0.1), Format: media.Format{SampleRate: 16000, Channels: 2, Sample: media.Float32}}, nil
	}})
	t.Cleanup(restore)
	was := speech.Transcribe
	t.Cleanup(func() { speech.Transcribe = was })
	var got []float32
	speech.Transcribe = func(s []float32, rate int, _ string) (string, error) {
		got = s
		if rate != 16000 {
			t.Errorf("rate %d", rate)
		}
		return " Olá, tudo bem? ", nil
	}
	s := state.New()
	a := s.AddAccount("1", nil, nil)
	if !a.BeginDerive(true, []byte("chat"), []byte("m1")) || a.BeginDerive(true, []byte("chat"), []byte("m1")) {
		t.Fatal("a pending note began twice")
	}
	text, err := transcribeNote(a, "/x.ogg")
	a.FinishDerive(true, []byte("m1"), text, nil, err)
	if len(got) != 2 || got[0] != 0.3 || got[1] != -0.3 {
		t.Errorf("mono %v", got)
	}
	if tx, st := a.Transcript([]byte("m1")); st != state.DeriveDone || tx != "Olá, tudo bem?" {
		t.Errorf("transcript %q %d", tx, st)
	}
	// nothing said: done, empty
	speech.Transcribe = func([]float32, int, string) (string, error) { return "", speech.ErrNoSpeech }
	if text, err := transcribeNote(a, "/x.ogg"); text != "" || err != nil {
		t.Errorf("no speech: %q %v", text, err)
	}
	// refused: a failure the person can retry, worded for them
	speech.Transcribe = func([]float32, int, string) (string, error) { return "", speech.ErrDenied }
	_, err = transcribeNote(a, "/x.ogg")
	a.FinishDerive(true, []byte("m2"), "", nil, err)
	if msg, st := a.Transcript([]byte("m2")); st != state.DeriveFailed || !errors.Is(err, speech.ErrDenied) || transcriptError(msg) == transcriptError("other") {
		t.Errorf("denied: %q %d", msg, st)
	}
	if !a.BeginDerive(true, []byte("chat"), []byte("m2")) {
		t.Error("a failed note cannot be tried again")
	}
}
