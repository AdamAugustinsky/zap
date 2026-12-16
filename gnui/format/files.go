package format

import (
	"gonativeui/ui"
	"path/filepath"
	"strings"
)

// FileExtension accepts a short ASCII suffix for the type label.
func FileExtension(name string) string {
	ext := strings.TrimPrefix(filepath.Ext(name), ".")
	if len(ext) > 8 {
		return ""
	}
	for i := range len(ext) {
		c := ext[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return ""
		}
	}
	return ext
}

// FileType appends the type in capitals without allocating per frame.
func FileType(f *ui.Fmt, extension string) *ui.Fmt {
	for i := range len(extension) {
		c := extension[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		f.Byte(c)
	}
	return f
}

// FileSize appends a byte count in the same units as conversation media.
func FileSize(f *ui.Fmt, n uint64) *ui.Fmt {
	units := [...]string{"B", "KB", "MB", "GB"}
	v, u := float64(n), 0
	for v >= 1000 && u < len(units)-1 {
		v /= 1024
		u++
	}
	if u == 0 {
		return f.Uint64(n).Str(" B")
	}
	return f.Float(v, 1).Byte(' ').Str(units[u])
}
