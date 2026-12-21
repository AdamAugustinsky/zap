//go:build !darwin

package mapsnap

import "image"

// Snapshot reports ErrUnavailable: only macOS draws maps here.
func Snapshot(Req) (*image.RGBA, error) { return nil, ErrUnavailable }
