package speech

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestWAV(t *testing.T) {
	b := WAV([]float32{0, 1, -1, 2}, 16000)
	if string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" || len(b) != 44+8 {
		t.Fatalf("header %q, %d bytes", b[:12], len(b))
	}
	if r := binary.LittleEndian.Uint32(b[24:]); r != 16000 {
		t.Errorf("rate %d", r)
	}
	got := []int16{int16(binary.LittleEndian.Uint16(b[44:])), int16(binary.LittleEndian.Uint16(b[46:])), int16(binary.LittleEndian.Uint16(b[48:])), int16(binary.LittleEndian.Uint16(b[50:]))}
	if got[1] != 32767 || got[2] != -32767 || got[3] != 32767 {
		t.Errorf("samples %v (clipped to ±1)", got)
	}
}

func TestATestNeverAsksTheSystem(t *testing.T) {
	if _, err := Transcribe([]float32{0.1, 0.2}, 16000, ""); !errors.Is(err, ErrUnavailable) {
		t.Errorf("err %v, want ErrUnavailable", err)
	}
	if _, err := Transcribe(nil, 16000, ""); !errors.Is(err, ErrNoSpeech) {
		t.Errorf("empty: %v", err)
	}
}

func TestDownsample(t *testing.T) {
	out, rate := downsample([]float32{1, 3, 5, 7, 9, 11}, 48000, 16000)
	if rate != 16000 || len(out) != 2 || out[0] != 3 || out[1] != 9 {
		t.Errorf("%v at %d", out, rate)
	}
	if _, r := downsample([]float32{1}, 16000, 16000); r != 16000 {
		t.Errorf("16 kHz resampled to %d", r)
	}
}
