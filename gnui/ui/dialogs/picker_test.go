package dialogs

import (
	"math"
	"testing"

	"gonativeui/ui"

	"zapfast/abi"
	"zapfast/internal/geoloc"
	"zapfast/internal/places"
	"zapfast/state"
)

// fakeLocation makes the computer be at fix (st) and searches find found,
// and returns what restores the system's.
func fakeLocation(fix geoloc.Fix, st geoloc.Status, found []places.Place) func() {
	l, ld, sp := locate, located, searchPlaces
	locate = func(func()) {}
	located = func() (geoloc.Fix, geoloc.Status) { return fix, st }
	searchPlaces = func(_ string, _, _, _ float64, done func([]places.Place, error)) { done(found, nil) }
	return func() { locate, located, searchPlaces = l, ld, sp }
}

// The sheet opens where the computer is, says how sure the system is, and
// sends that spot.
func TestThePickerOpensWhereTheComputerIs(t *testing.T) {
	defer fakeLocation(geoloc.Fix{Lat: -22.9, Lon: -47.06, Accuracy: 12}, geoloc.Ready, nil)()
	r := newRig(t, baseEvents()...)
	r.open(state.Dialog{Kind: state.DialogSendLocation, Chat: r.ref("1@s.whatsapp.net")})
	r.Frames(3)
	if !r.has(ui.RoleLabel, "Your location") || !r.has(ui.RoleLabel, "Accurate to 12 m") {
		t.Fatal("not where the computer is")
	}
	r.click(ui.RoleButton, "Send")
	got := r.sent(abi.CommandTagSendLocation)
	if len(got) != 1 || got[0].SendLocation.Latitude != -22.9 || got[0].SendLocation.Longitude != -47.06 || got[0].SendLocation.HasName {
		t.Fatalf("sent %+v", got)
	}
}

// A place found by name is listed; chosen, it goes with its name and
// address.
func TestAPlaceFoundByNameGoesWithItsName(t *testing.T) {
	found := []places.Place{{Name: "Padaria Real", Address: "Rua X, 10, Centro, Campinas - SP", Lat: -22.89, Lon: -47.05}}
	defer fakeLocation(geoloc.Fix{}, geoloc.Denied, found)()
	r := newRig(t, baseEvents()...)
	r.open(state.Dialog{Kind: state.DialogSendLocation, Chat: r.ref("1@s.whatsapp.net")})
	r.typeInto("Search for a place or paste a map link", "padaria")
	r.Frames(40) // past the pause that starts a search
	r.click(ui.RoleButton, "Padaria Real")
	r.Frames(2)
	if !r.has(ui.RoleLabel, "Rua X, 10, Centro, Campinas - SP") {
		t.Fatal("the chosen place is not shown")
	}
	r.click(ui.RoleButton, "Send")
	got := r.sent(abi.CommandTagSendLocation)
	if len(got) != 1 {
		t.Fatalf("sent %v", r.f.SentTags())
	}
	if sl := got[0].SendLocation; string(sl.Name) != "Padaria Real" || string(sl.Address) != "Rua X, 10, Centro, Campinas - SP" || sl.Latitude != -22.89 {
		t.Errorf("sent %+v", sl)
	}
}

// A click on the map moves the pin by the metres the map shows a pixel.
func TestAClickMovesThePin(t *testing.T) {
	l := location{lat: 0, lon: 0, span: 1000, sel: selHere}
	l.movePin(100, -100, 1000) // 100 px right and up on a map 1000 m tall in 1000 px
	if d := l.lat - 100.0/111_320; math.Abs(d) > 1e-9 {
		t.Errorf("north %v", l.lat)
	}
	if d := l.lon - 100.0/111_320; math.Abs(d) > 1e-6 {
		t.Errorf("east %v", l.lon)
	}
	if l.sel != selPin {
		t.Error("a moved pin is not a dropped pin")
	}
}
