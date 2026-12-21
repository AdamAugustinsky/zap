package logic_test

import (
	"testing"
	"time"

	"zapfast/abi"
	"zapfast/internal/ocr"
	"zapfast/logic"
	"zapfast/state"
)

// A picture that downloads is read for its text, which ⌘K then finds; a
// sticker is not, nor anything with the setting off.
func TestPicturesAreReadAsTheyDownload(t *testing.T) {
	was := ocr.Recognize
	t.Cleanup(func() { ocr.Recognize = was })
	read := make(chan string, 4)
	ocr.Recognize = func(path string) ([]ocr.Line, error) {
		read <- path
		return []ocr.Line{{Text: "Boleto Banco", X: 0.1, Y: 0.1, W: 0.5, H: 0.1}}, nil
	}
	r := newRig(t, nil)
	media := func(id, path string) *abi.Event {
		return ev(abi.EventTagMedia, func(e *abi.Event) {
			e.Media = abi.EventMedia{Chat: []byte(ada), Message: []byte(id)}
			e.Media.Result.Tag = abi.PathResultTagOk
			e.Media.Result.Ok.Path = []byte(path)
		})
	}
	r.emit(media("s1", "/cache/sticker.webp"), media("p1", "/cache/photo.jpg"))
	select {
	case p := <-read:
		if p != "/cache/photo.jpg" {
			t.Fatalf("read %s", p)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the photo was not read")
	}
	for i := 0; i < 100; i++ {
		if d, ok := r.a.ImageText([]byte("p1")); ok && d.Status == state.DeriveDone {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if hits := r.a.SearchImageText(nil, []byte("boleto"), 5); len(hits) != 1 || hits[0].Chat != ada {
		t.Fatalf("search %+v", hits)
	}
	r.s.Settings.ReadImageText = false
	r.emit(media("p2", "/cache/other.jpg"))
	select {
	case p := <-read:
		t.Fatalf("read %s with the setting off", p)
	case <-time.After(100 * time.Millisecond):
	}
	if logic.IsPicture("a.webp") || !logic.IsPicture("A.JPG") {
		t.Error("IsPicture")
	}
}
