//go:build darwin

package speech

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestLiveTranscription asks the system to transcribe what say(1) says, when
// ZAP_LIVE_SPEECH is set (the first run asks for permission).
func TestLiveTranscription(t *testing.T) {
	if os.Getenv("ZAP_LIVE_SPEECH") == "" {
		t.Skip("ZAP_LIVE_SPEECH not set")
	}
	path := filepath.Join(t.TempDir(), "say.wav")
	if out, err := exec.Command("say", "-o", path, "--data-format=LEI16@16000", "the weather is lovely today").CombinedOutput(); err != nil {
		t.Fatalf("say: %v %s", err, out)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	i := strings.Index(string(b), "data")
	pcm := b[i+8:]
	samples := make([]float32, len(pcm)/2)
	for j := range samples {
		samples[j] = float32(int16(binary.LittleEndian.Uint16(pcm[2*j:]))) / 32768
	}
	text, err := Transcribe(samples, 16000, "en-US")
	t.Logf("%q %v", text, err)
	if err != nil || !strings.Contains(strings.ToLower(text), "weather") {
		t.Fatalf("got %q, %v", text, err)
	}
}
