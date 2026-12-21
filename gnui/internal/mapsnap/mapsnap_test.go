package mapsnap

import (
	"math"
	"testing"
)

func TestTheRegionFitsThePicture(t *testing.T) {
	r := Req{Lat: -22.9, Lon: -47.06, Span: 1000, W: 300, H: 150, Scale: 2}
	lat, lon := r.span()
	if math.Abs(lat-1000.0/111_320) > 1e-9 {
		t.Errorf("lat span %v", lat)
	}
	// twice as wide as tall, and a degree of longitude is shorter there
	if want := lat * 2 / math.Cos(-22.9*math.Pi/180); math.Abs(lon-want) > 1e-9 {
		t.Errorf("lon span %v, want %v", lon, want)
	}
	for _, bad := range []Req{{Lat: 91, Span: 1, W: 1, H: 1, Scale: 1}, {Lon: 181, Span: 1, W: 1, H: 1, Scale: 1}, {Span: 0, W: 1, H: 1, Scale: 1},
		{Span: 1, W: 0, H: 1, Scale: 1}, {Span: 1, W: 4096, H: 1, Scale: 1}, {Lat: math.NaN(), Span: 1, W: 1, H: 1, Scale: 1}} {
		if bad.Valid() {
			t.Errorf("%+v is valid", bad)
		}
	}
	if !r.Valid() {
		t.Error("a plain map is not valid")
	}
}
