//go:build !gnui_release

package wa

// Idle reports whether the engine has nothing queued, running or still
// working: the measurements' barrier (cmd/zapfast/synthetic.go).
func (e *Engine) Idle() bool { return e.idle() }
