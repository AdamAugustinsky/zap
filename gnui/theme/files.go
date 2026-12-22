package theme

import (
	gtheme "gonativeui/theme"
)

// FileColor is shared by outgoing previews and received documents. Extension
// is the filename suffix without its leading dot.
func FileColor(extension string) gtheme.Role {
	var buf [8]byte
	if len(extension) > len(buf) {
		return gtheme.Blue
	}
	for i := range len(extension) {
		c := extension[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		buf[i] = c
	}
	switch string(buf[:len(extension)]) {
	case "pdf":
		return gtheme.Red
	case "csv", "xls", "xlsx", "numbers", "ods":
		return gtheme.Green
	case "zip", "gz", "tgz", "7z", "rar", "tar", "bz2", "ppt", "pptx", "key":
		return gtheme.Orange
	case "mp3", "m4a", "wav", "ogg", "opus", "flac", "aac":
		return gtheme.Purple
	}
	return gtheme.Blue
}
