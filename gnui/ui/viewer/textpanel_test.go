package viewer

import (
	"image/png"
	"os"
	"testing"

	"gonativeui/ui"

	"zapfast/state"
)

// A photo whose text was read shows a Text button; its panel lists the
// lines, and clicking one copies it.
func TestThePhotosTextCopiesLineByLine(t *testing.T) {
	p := writePNG(t, t.TempDir(), "p.png", 400, 300)
	r := open(t, album{mediaItem("m1", p, false)}, "m1")
	r.photo()
	if r.has(ui.RoleButton, "Show Text") {
		t.Fatal("a Text button for a photo with no text read")
	}
	a := r.st.Accounts[0]
	a.FinishDerive(false, []byte("m1"), "Total\nR$ 42,00", []state.TextLine{{Text: "Total", X: 0.1, Y: 0.1, W: 0.3, H: 0.1}, {Text: "R$ 42,00", X: 0.1, Y: 0.3, W: 0.3, H: 0.1}}, nil)
	r.Frames(2)
	r.Click(ui.RoleButton, "Show Text")
	r.Frames(2)
	if dir := os.Getenv("ZF_SHOTS"); dir != "" {
		f, _ := os.Create(dir + "/viewer-text.png")
		png.Encode(f, r.Image())
		f.Close()
	}
	var copied string
	r.Offscreen().UI.ClipboardSet = func(b []byte) { copied = string(b) }
	r.Click(ui.RoleButton, "R$ 42,00")
	r.Frames(2)
	if copied != "R$ 42,00" {
		t.Errorf("copied %q", copied)
	}
	r.Click(ui.RoleButton, "Copy All")
	r.Frames(2)
	if copied != "Total\nR$ 42,00" {
		t.Errorf("copied all %q", copied)
	}
}
