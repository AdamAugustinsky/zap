package mapview

import (
	"testing"

	"gonativeui/app"
	"gonativeui/ui"
	"gonativeui/widget/widgettest"

	"zapfast/abi"
	"zapfast/core/fake"
	"zapfast/state"
	"zapfast/ui/screen"
)

const chatID = "5511999990001@s.whatsapp.net"

// host builds the map over a window, pumping the core first, as the main
// window does.
type host struct {
	s  *Screen
	st *state.State
}

func (h *host) Init(e *screen.Env) error { return h.s.Init(e) }
func (h *host) Config(*state.State) app.WindowConfig {
	return app.WindowConfig{Title: "Zap", Width: 900, Height: 640}
}
func (h *host) Build(e *screen.Env) { h.st.Pump(0); h.s.Build(e) }

func ev(tag abi.EventTag, set func(e *abi.Event)) *abi.Event {
	e := new(abi.Event)
	e.Tag = tag
	set(e)
	return e
}

// open shows the map of a location message over a window.
func open(t *testing.T, content abi.Content) (*widgettest.Rig, *state.State, *Screen) {
	t.Helper()
	st := state.New()
	f := fake.New(nil)
	a := st.AddAccount("1", nil, f)
	m := abi.Message{ID: []byte("loc"), Chat: []byte(chatID), Timestamp: 10, Content: content}
	f.Emit(ev(abi.EventTagLink, func(e *abi.Event) { e.Link.Status.Tag = abi.LinkStatusTagConnected }),
		ev(abi.EventTagChats, func(e *abi.Event) {
			e.Chats = abi.EventChats{Batch: 1, Last: true, Chats: []abi.Chat{{ID: []byte(chatID), Name: []byte("Ada"), LastActivity: 10}}}
		}),
		ev(abi.EventTagMessages, func(e *abi.Event) {
			e.Messages = abi.EventMessages{Chat: []byte(chatID), Batch: 1, Last: true, Messages: []abi.Message{m}}
		}))
	st.Pump(0)
	ref := a.Model.Chats.Find([]byte(chatID))
	a.OpenChat(ref)
	st.Pump(0)
	st.OpenMap(ref, []byte("loc"))
	s := New()
	h := &host{s: s, st: st}
	r := widgettest.Open(t, h.Config(st), 900, 640, 1, screen.NewWindow(st, state.WinViewer, h, nil, nil))
	r.Offscreen().UI.SetSystemAppearance(ui.Appearance{Known: true})
	r.Frames(4)
	return r, st, s
}

// A location's map shows over the window with its place's name, zooms by
// halves within its bounds, and Escape fades it out and closes it.
func TestTheMapOverTheWindow(t *testing.T) {
	r, st, s := open(t, abi.Content{Tag: abi.ContentTagLocation, Location: abi.ContentLocation{Latitude: -22.9, Longitude: -47.06, Name: []byte("Cambuí"), HasName: true}})
	if _, ok := r.Find(ui.RoleDialog, "Map"); !ok {
		t.Fatal("no map over the window")
	}
	if _, ok := r.Find(ui.RoleLabel, "Cambuí"); !ok {
		t.Error("the place's name is not its title")
	}
	// a test draws no maps: it says so, and Maps may still have it
	if _, ok := r.Find(ui.RoleLabel, "Could not load the map"); !ok {
		t.Error("no word of the map that could not be drawn")
	}
	if _, ok := r.Find(ui.RoleLink, "Open in Maps"); !ok {
		t.Error("no way to Maps without a map")
	}
	r.Click(ui.RoleButton, "Zoom in")
	r.Frames(1)
	if s.span != spanStart/2 {
		t.Errorf("zoomed in: %v", s.span)
	}
	for range 10 {
		r.Click(ui.RoleButton, "Zoom in")
	}
	if s.span != spanMin {
		t.Errorf("zoomed in past its bound: %v", s.span)
	}
	r.Key(ui.KeyEscape, 0)
	r.Frames(60)
	if st.Panes.Map.Open() {
		t.Error("Escape did not close it")
	}
}

// A message that is not a location, or one that went, closes the map.
func TestTheMapClosesWithoutItsSpot(t *testing.T) {
	_, st, _ := open(t, abi.Content{Tag: abi.ContentTagText, Text: abi.ContentText{Text: []byte("hi")}})
	if st.Panes.Map.Open() {
		t.Error("a text's map stays open")
	}
}
