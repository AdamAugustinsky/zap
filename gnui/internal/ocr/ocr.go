// Package ocr reads the text in pictures on this Mac with the system's
// text recognition (Vision's VNRecognizeTextRequest), which runs on the
// device: the picture never leaves the computer.
package ocr

import "errors"

// Line is a line of text and where it lies: X, Y, W, H are fractions of the
// picture's size, from its top left corner.
type Line struct {
	Text       string
	X, Y, W, H float32
}

// ErrUnavailable: no text recognition here (not macOS, Vision missing, or a
// test).
var ErrUnavailable = errors.New("ocr: text recognition is not available")

// Recognize is the text in the picture at path, line by line, top to
// bottom. It blocks for as long as the recognition takes (a fraction of a
// second for a photo): call it from a worker. Tests swap it.
var Recognize = recognize

// Text is the lines' text, a line each.
func Text(lines []Line) string {
	n := 0
	for _, l := range lines {
		n += len(l.Text) + 1
	}
	b := make([]byte, 0, n)
	for i, l := range lines {
		if i > 0 {
			b = append(b, '\n')
		}
		b = append(b, l.Text...)
	}
	return string(b)
}
