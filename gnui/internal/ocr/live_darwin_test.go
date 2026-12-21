//go:build darwin

package ocr

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// TestLiveRecognition reads a picture of text, when ZAP_LIVE_OCR is set.
func TestLiveRecognition(t *testing.T) {
	if os.Getenv("ZAP_LIVE_OCR") == "" {
		t.Skip("ZAP_LIVE_OCR not set")
	}
	small := image.NewRGBA(image.Rect(0, 0, 160, 40))
	draw.Draw(small, small.Bounds(), image.White, image.Point{}, draw.Src)
	d := font.Drawer{Dst: small, Src: image.NewUniform(color.Black), Face: basicfont.Face7x13, Dot: fixed.P(8, 24)}
	d.DrawString("HELLO VISION")
	const k = 8 // larger, for the recognizer
	big := image.NewRGBA(image.Rect(0, 0, 160*k, 40*k))
	for y := range 40 * k {
		for x := range 160 * k {
			big.Set(x, y, small.At(x/k, y/k))
		}
	}
	path := filepath.Join(t.TempDir(), "a.png")
	f, _ := os.Create(path)
	png.Encode(f, big)
	f.Close()
	lines, err := Recognize(path)
	t.Logf("%+v %v", lines, err)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToUpper(Text(lines)), "VISION") || lines[0].Y <= 0.2 || lines[0].Y >= 0.8 {
		t.Errorf("did not read the text where it is: %+v", lines)
	}
}
