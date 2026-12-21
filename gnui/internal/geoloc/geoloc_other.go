//go:build !darwin

package geoloc

// Request reports Unavailable: only macOS has location services here.
func Request(wake func()) {
	set(Unavailable, nil)
	if wake != nil {
		wake()
	}
}
