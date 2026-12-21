//go:build !darwin

package places

// Search reports ErrUnavailable: only macOS searches places here.
func Search(_ string, _, _, _ float64, done func([]Place, error)) { done(nil, ErrUnavailable) }
