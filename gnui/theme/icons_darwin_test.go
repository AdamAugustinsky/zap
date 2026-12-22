package theme

import (
	"testing"

	"gonativeui/gpu"
	"gonativeui/icon"
	"gonativeui/text"

	"zapfast/state"
)

// texture keeps the atlas's pixels, for measuring what an icon draws.
type texture struct {
	w   int
	pix []byte
}

func (t *texture) NewTexture(_ gpu.TextureKind, w, h int) gpu.TextureID {
	t.w, t.pix = w, make([]byte, w*h)
	return 1
}

func (t *texture) Upload(_ gpu.TextureID, x, y, w, h int, pixels []byte, stride int) {
	for r := range h {
		copy(t.pix[(y+r)*t.w+x:][:w], pixels[r*stride:])
	}
}

// drawn is the larger side of what sp draws, in points, and its source.
func drawn(ts *text.System, sp icon.Spec) (float32, icon.Source) {
	const scale = 4
	a, tex := icon.New(ts, sp), &texture{}
	a.Raster(scale)
	a.Attach(tex)
	src := a.Source(icon.NumStandard)
	fw, fh := a.Size(icon.NumStandard)
	w, h := int(fw), int(fh)
	x0, y0, x1, y1 := w, h, 0, 0
	for y := range h {
		for x := range w {
			if tex.pix[y*tex.w+x] > 40 {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
			}
		}
	}
	return float32(max(x1-x0, y1-y0)) / scale, src
}

// TestIconsMatch: macOS has the symbol of every icon, so none is drawn in
// another family, and they come out about as large as one another.
func TestIconsMatch(t *testing.T) {
	ts, err := text.New()
	if err != nil {
		t.Fatal(err)
	}
	for name := range glyphs {
		got, src := drawn(ts, ToolIcon(name))
		if src != icon.SourceImage {
			t.Errorf("%s: macOS has no symbol %q", name, Symbol(name))
			continue
		}
		// the round symbols draw 16.5; a wide pair of bubbles 23
		if got < 13 || got > 23.5 {
			t.Errorf("%s draws %.1f pt in a toolbar, outside 13 to 23.5", name, got)
		}
	}
	for _, sym := range state.FolderIcons {
		if name := state.FolderLucide(sym); Symbol(name) != sym {
			t.Errorf("the folder icon %s is drawn as %s (%q)", sym, name, Symbol(name))
		}
	}
}
