package composer

import (
	"os"

	"gonativeui/img"
	"gonativeui/rexui"

	"zapfast/format"
	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	ztheme "zapfast/theme"
	"zapfast/ui/screen"
)

// A file can live on a slow external volume. Never block typing or sending
// on metadata, and let a removed or replaced item's buffered reply expire.
func (s *Screen) inspectFile(st *state.Staged) {
	path, wake := string(st.Path), s.state.Wake
	done := make(chan int64, 1)
	st.Size, st.SizeLookup = -1, done
	go func() {
		n := int64(-1)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			n = info.Size()
		}
		done <- n
		wake()
	}()
}

// attachment builds the same two-line preview for drops, pastes and the
// file picker. The original name stays intact for VoiceOver and removal.
func (s *Screen) attachment(e *screen.Env, st *state.Staged) rexui.ComposerAttachment {
	if st.SizeLookup != nil {
		select {
		case st.Size = <-st.SizeLookup:
			st.SizeLookup = nil
		default:
		}
	}
	a := rexui.ComposerAttachment{ID: st.ID, Name: st.Name}
	f := e.C().Fmt()
	if st.Kind == state.StagedPicture {
		switch {
		case st.Failed:
			a.Detail = i18n.T("Retry")
		case !st.Ready:
			a.Detail = i18n.T("Loading…")
		default:
			a.Detail = f.Uint64(uint64(st.W)).Str(" × ").Uint64(uint64(st.H)).Str(" · ").Str(i18n.T("Crop")).String()
		}
	} else {
		ext := format.FileExtension(model.S(st.Path))
		a.Color = rexui.Of(ztheme.FileColor(ext))
		switch {
		case len(ext) > 0:
			format.FileType(f, ext)
		case st.Kind == state.StagedDocument:
			f.Str(i18n.T("Document"))
		default:
			f.Str(i18n.P("menu bar", "File"))
		}
		if st.Size >= 0 {
			format.FileSize(f.Str(" · "), uint64(st.Size))
		}
		if st.Kind == state.StagedDocument && isPictureFile(st.Path) {
			f.Str(" · ").Str(i18n.T("Document"))
		} else if croppable(st) {
			f.Str(" · ").Str(i18n.T("Crop"))
		}
		a.Detail = f.String()
	}
	if cache := e.K.Images(); cache != nil {
		key := s.previewKey(e, st.ID)
		if st.Kind == state.StagedPicture {
			if h, status, _ := cache.Get(key); status == img.Ready {
				a.Thumb = h
			}
		} else if isPictureFile(st.Path) {
			key.Hash ^= img.HashBytes(st.Path)
			if h, status := cache.Request(key, img.File(model.S(st.Path))); status == img.Ready {
				a.Thumb = h
			}
		}
	}
	return a
}

func (s *Screen) previewKey(e *screen.Env, id uint64) img.Key {
	side := int32(e.Pt(30))
	return img.Key{Hash: img.HashString(s.name) ^ id*0x9e3779b97f4a7c15 ^ s.acct.Serial, W: side, H: side, Flags: img.Cover}
}
