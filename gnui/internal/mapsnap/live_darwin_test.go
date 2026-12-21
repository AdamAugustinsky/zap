//go:build darwin

package mapsnap

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// A real map from Apple's servers: only with ZAP_LIVE_MAPS=1 (it goes out to
// the network). ZAP_LIVE_MAPS_DIR saves the pictures.
func TestALiveMap(t *testing.T) {
	if os.Getenv("ZAP_LIVE_MAPS") == "" {
		t.Skip("ZAP_LIVE_MAPS=1 draws a real map, through Apple's servers")
	}
	for _, dark := range []bool{false, true} {
		m, err := Snapshot(Req{Lat: -22.8949, Lon: -47.0476, Span: 800, W: 320, H: 180, Scale: 2, Dark: dark})
		if err != nil {
			t.Fatal(err)
		}
		if b := m.Bounds(); b.Dx() != 640 || b.Dy() != 360 {
			t.Fatalf("a %v map", b)
		}
		// not one colour: tiles came
		c0 := m.RGBAAt(0, 0)
		varied := false
		for y := 0; y < 360 && !varied; y += 7 {
			for x := 0; x < 640; x += 7 {
				if m.RGBAAt(x, y) != c0 {
					varied = true
					break
				}
			}
		}
		if !varied {
			t.Error("a blank map")
		}
		if dir := os.Getenv("ZAP_LIVE_MAPS_DIR"); dir != "" {
			name := "light.png"
			if dark {
				name = "dark.png"
			}
			f, _ := os.Create(filepath.Join(dir, name))
			png.Encode(f, m)
			f.Close()
		}
	}
}
