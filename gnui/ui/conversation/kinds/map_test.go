package kinds_test

import (
	"image"
	"image/color"
	"sync"
	"testing"

	"gonativeui/ui"
	"gonativeui/widget/widgettest"

	"zapfast/abi"
	"zapfast/internal/mapsnap"
	"zapfast/state"
	"zapfast/ui/conversation/kinds"
)

// fakeMaps draws grey maps and keeps what it was asked for.
type fakeMaps struct {
	mu   sync.Mutex
	reqs []mapsnap.Req
}

func (f *fakeMaps) draw(r mapsnap.Req) (*image.RGBA, error) {
	f.mu.Lock()
	f.reqs = append(f.reqs, r)
	f.mu.Unlock()
	m := image.NewRGBA(image.Rect(0, 0, int(float64(r.W)*r.Scale), int(float64(r.H)*r.Scale)))
	for i := range m.Pix {
		m.Pix[i] = 0x80
	}
	m.Set(0, 0, color.RGBA{0, 0, 0xFF, 0xFF})
	return m, nil
}

func (f *fakeMaps) asked() []mapsnap.Req {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]mapsnap.Req(nil), f.reqs...)
}

// A location card on screen asks the system's maps for its spot, once, at
// the card's size; with maps off it asks for nothing.
func TestALocationCardDrawsItsMap(t *testing.T) {
	f := &fakeMaps{}
	defer kinds.SetMapSnapshot(f.draw)()
	loc := msg("l", 10, false, abi.Content{Tag: abi.ContentTagLocation})
	loc.Content.Location = abi.ContentLocation{Latitude: -22.89491, Longitude: -47.04761}
	r := newRig(t, loc)
	r.Frames(6)
	got := f.asked()
	if len(got) != 1 {
		t.Fatalf("asked for %d maps", len(got))
	}
	if q := got[0]; q.Lat != -22.89491 || q.Lon != -47.04761 || q.W != 300 || q.H != 168 || q.Span <= 0 {
		t.Errorf("asked for %+v", q)
	}

	// a click on the map opens it over the window
	r.Play(widgettest.Click(ui.RoleButton, "Show the map"), widgettest.Idle(2))
	if mv := r.s.Panes.Map; !mv.Open() || string(mv.Msg.At(0)) != "l" {
		t.Errorf("the map over the window: %+v", mv)
	}

	g := &fakeMaps{}
	defer kinds.SetMapSnapshot(g.draw)()
	r = newRigWith(t, func(s *state.State) { s.Settings.ShowMaps = false }, loc)
	r.Frames(6)
	if n := len(g.asked()); n != 0 {
		t.Errorf("maps off asked for %d maps", n)
	}
}
