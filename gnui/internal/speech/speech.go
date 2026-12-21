// Package speech transcribes voice notes on this Mac with the system's
// speech recognition (the Speech framework's SFSpeechRecognizer), on the
// device only: requiresOnDeviceRecognition, so the audio never leaves the
// computer. The person allows it once, when the system asks
// (NSSpeechRecognitionUsageDescription, gnui.json).
package speech

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
)

var (
	// ErrUnavailable: no speech recognition here (not macOS, the framework
	// missing, or a test).
	ErrUnavailable = errors.New("speech: speech recognition is not available")
	// ErrDenied: the person (or a profile) refused speech recognition to Zap.
	ErrDenied = errors.New("speech: speech recognition is not allowed")
	// ErrNoOnDevice: the system cannot transcribe this language on the
	// device (its model is not installed, or there is none).
	ErrNoOnDevice = errors.New("speech: this language cannot be transcribed on this Mac")
	// ErrNoSpeech: nothing was said, or nothing understood.
	ErrNoSpeech = errors.New("speech: no speech was recognized")
)

// TODO(precision): transcripts are not accurate enough yet. Notes in
// Portuguese came out wrong or in English. Before this ships, measure a
// small set of the team's own notes (never a user's) and try, in order:
// the newer on-device SpeechAnalyzer/SpeechTranscriber (macOS 26) with
// a fallback to SFSpeechRecognizer; taskHint dictation and
// addsPunctuation on the request; contextualStrings from the chat's
// names; and the note's language picked from the chat, not the system's.
// Keep everything on the device (AGENTS.md: no message content to a
// third party).

// Transcribe is the text said in samples (mono, -1 to 1, at rate), in
// lang (a BCP 47 tag, "pt-BR"; "" the system's). It blocks for as long as the recognition takes: call
// it from a worker. The first call may wait for the person to answer the
// system's question. Tests swap it.
var Transcribe = func(samples []float32, rate int, lang string) (string, error) {
	if len(samples) == 0 || rate <= 0 {
		return "", ErrNoSpeech
	}
	dir, err := os.MkdirTemp("", "zap-speech")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	samples, rate = downsample(samples, rate, 16000) // what speech models take
	path := filepath.Join(dir, "note.wav")
	if err := os.WriteFile(path, WAV(samples, rate), 0o600); err != nil {
		return "", err
	}
	return transcribeFile(path, float64(len(samples))/float64(rate), lang)
}

// WAV is samples as a 16-bit mono WAVE file, which the system reads (it does
// not read WhatsApp's Ogg/Opus).
func WAV(samples []float32, rate int) []byte {
	n := len(samples) * 2
	b := make([]byte, 44+n)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+n))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1) // PCM
	binary.LittleEndian.PutUint16(b[22:], 1) // mono
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(rate*2))
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(n))
	for i, s := range samples {
		v := math.Round(float64(max(-1, min(1, s))) * 32767)
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(int16(v)))
	}
	return b
}

// downsample averages samples down to about to Hz (an integer step).
func downsample(samples []float32, rate, to int) ([]float32, int) {
	step := rate / to
	if step <= 1 {
		return samples, rate
	}
	out := make([]float32, len(samples)/step)
	for i := range out {
		var sum float32
		for _, v := range samples[i*step : (i+1)*step] {
			sum += v
		}
		out[i] = sum / float32(step)
	}
	return out, rate / step
}
