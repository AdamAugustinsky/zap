// Package geoloc is where this computer is, from the system's location
// services (CoreLocation on macOS): asked for when the person opens the
// location picker, never in the background, and only once they allow it.
package geoloc

import (
	"sync"
	"time"
)

// Status is how far a request has got.
type Status uint8

const (
	Idle        Status = iota // nothing asked yet
	Asking                    // the system asks the person, or looks for the spot
	Ready                     // Fix holds where the computer is
	Denied                    // the person (or a profile) refused location services to Zap
	Failed                    // the spot could not be found (no Wi-Fi nearby, offline)
	Unavailable               // no location services here (not macOS)
)

// Fix is a spot and how sure of it the system is.
type Fix struct {
	Lat, Lon float64
	Accuracy float64 // metres
	At       time.Time
}

var state struct {
	mu     sync.Mutex
	status Status
	fix    Fix
	wake   []func()
}

// Current is the newest answer: the spot once Ready.
func Current() (Fix, Status) {
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.fix, state.status
}

// set records an answer and wakes who asked.
func set(st Status, f *Fix) {
	state.mu.Lock()
	state.status = st
	if f != nil {
		state.fix = *f
	}
	wake := state.wake
	state.wake = nil
	state.mu.Unlock()
	for _, w := range wake {
		w()
	}
}
