// Package mapsnap draws a map around a spot with the system's maps: MapKit's
// snapshotter on macOS. The tiles come from Apple's servers, so a caller asks
// only for a map that is to show (a location card on screen), never ahead.
package mapsnap

import (
	"errors"
	"math"
)

// ErrUnavailable is what Snapshot reports where the system has no maps
// (not macOS, or MapKit missing).
var ErrUnavailable = errors.New("mapsnap: the system's maps are not available")

// Req is a map to draw: centred on Lat, Lon, Span metres from top to
// bottom, W×H points at Scale pixels a point, dark or light.
type Req struct {
	Lat, Lon float64
	Span     float64
	W, H     int
	Scale    float64
	Dark     bool
}

// span is the region's height and width in degrees: Span metres tall, as
// wide as the picture's shape asks.
func (r Req) span() (lat, lon float64) {
	const metresPerDegree = 111_320
	lat = r.Span / metresPerDegree
	lon = lat * float64(r.W) / float64(max(r.H, 1)) / max(math.Cos(r.Lat*math.Pi/180), 0.01)
	return min(lat, 180), min(lon, 360)
}

// Valid reports whether r names a spot on the earth and a picture to draw.
func (r Req) Valid() bool {
	return r.Lat >= -90 && r.Lat <= 90 && r.Lon >= -180 && r.Lon <= 180 && !math.IsNaN(r.Lat) && !math.IsNaN(r.Lon) &&
		r.Span > 0 && r.W > 0 && r.H > 0 && r.W <= 2048 && r.H <= 2048 && r.Scale >= 1 && r.Scale <= 3
}
