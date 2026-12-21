// Package places finds places by name with the system's search (MapKit's
// local search on macOS): the location picker's search field. The words
// typed and the map's region go to Apple's servers, as Maps sends them.
package places

import "errors"

// Place is a result: its name, its address in a line, and where it is.
type Place struct {
	Name, Address string
	Lat, Lon      float64
}

// ErrUnavailable is what Search reports where the system has no search
// (not macOS, MapKit missing, or a test).
var ErrUnavailable = errors.New("places: the system's place search is not available")

// MaxResults is how many places an answer holds at most.
const MaxResults = 15
