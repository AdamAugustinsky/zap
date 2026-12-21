package logic

import (
	"path/filepath"
	"strings"
	"sync"

	"zapfast/abi"
	"zapfast/internal/ocr"
	"zapfast/state"
)

// The text in pictures (state/derived.go), read on this Mac as each picture
// downloads, when Settings.ReadImageText is on: one picture at a time on a
// worker, the queue capped so that a burst of downloads (a history sync)
// does not pile up without end.

// imageTextQueue is the most pictures waiting.
const imageTextQueue = 256

var ocrq struct {
	mu      sync.Mutex
	running bool
	queue   []imageJob
}

type imageJob struct {
	a         *state.Account
	msg, path string
}

// IsPicture reports whether path is a photo Vision reads: not a sticker
// (WebP) nor a video.
func IsPicture(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".heic", ".heif", ".tif", ".tiff", ".gif", ".bmp":
		return true
	}
	return false
}

// ReadImageText queues the picture msg of chat, at path, for its text; it
// reports whether it was queued (not read or queued already, the queue not
// full).
func ReadImageText(a *state.Account, chat, msg []byte, path string) bool {
	if !IsPicture(path) {
		return false
	}
	ocrq.mu.Lock()
	full := len(ocrq.queue) >= imageTextQueue
	ocrq.mu.Unlock()
	if full || !a.BeginDerive(false, chat, msg) {
		return false
	}
	ocrq.mu.Lock()
	ocrq.queue = append(ocrq.queue, imageJob{a: a, msg: string(msg), path: path})
	start := !ocrq.running
	ocrq.running = true
	ocrq.mu.Unlock()
	if start {
		go readImages()
	}
	return true
}

func readImages() {
	for {
		ocrq.mu.Lock()
		if len(ocrq.queue) == 0 {
			ocrq.running = false
			ocrq.mu.Unlock()
			return
		}
		j := ocrq.queue[0]
		ocrq.queue = ocrq.queue[1:]
		ocrq.mu.Unlock()
		lines, err := ocr.Recognize(j.path)
		out := make([]state.TextLine, len(lines))
		for i, l := range lines {
			out[i] = state.TextLine{Text: l.Text, X: l.X, Y: l.Y, W: l.W, H: l.H}
		}
		j.a.FinishDerive(false, []byte(j.msg), ocr.Text(lines), out, err)
	}
}

// imageArrived reads the text of a picture that finished downloading.
func imageArrived(s *state.State, a *state.Account, e *abi.EventMedia) {
	if !s.Settings.ReadImageText || e.HasCard || e.Result.Tag != abi.PathResultTagOk {
		return
	}
	ReadImageText(a, e.Chat, e.Message, string(e.Result.Ok.Path))
}
