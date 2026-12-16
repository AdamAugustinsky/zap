package settings

import (
	"strconv"

	"zapfast/i18n"
	"zapfast/state"
	"zapfast/ui/screen"
)

// Cache the formatted labels and method values across steady frames.
type pillText struct {
	version                    string
	locale                     i18n.Locale
	label, available, progress string
	percent                    int
	download, restart, options func()
}

// Pill pairs the visible state with the one action it permits. The
// background worker can finish between layout and the pointer release.
func (u *Updates) Pill() screen.UpdatePill {
	u.mu.Lock()
	defer u.mu.Unlock()
	sn := u.snap
	if sn.Release.Version == "" || !sn.SupportKnown {
		return screen.UpdatePill{}
	}
	if sn.Checking {
		return screen.UpdatePill{Label: i18n.T("Checking for updates…")}
	}
	t := &u.pill
	if t.version != sn.Release.Version || t.locale != i18n.Current() {
		t.version, t.locale = sn.Release.Version, i18n.Current()
		t.label = i18n.Format(i18n.T("Update to {version}"), "{version}", t.version)
		t.available = i18n.Format(i18n.T("Zap {version} is available"), "{version}", t.version)
		t.download, t.restart, t.options = u.Download, u.Install, u.showUpdates
		t.percent = -1
	}
	if sn.Support != "" {
		return screen.UpdatePill{Label: i18n.T("Update options…"), Hint: t.available, Press: t.options}
	}
	switch sn.State {
	case Downloading:
		if sn.Total <= 0 {
			return screen.UpdatePill{Label: i18n.T("Downloading update…")}
		}
		if sn.Received >= sn.Total {
			return screen.UpdatePill{Label: i18n.T("Checking download…")}
		}
		if pct := int(sn.Received * 100 / sn.Total); pct != t.percent {
			t.percent = pct
			t.progress = i18n.T("Downloading") + " " + strconv.Itoa(pct) + "%"
		}
		return screen.UpdatePill{Label: t.progress}
	case DownloadReady:
		return screen.UpdatePill{Label: i18n.T("Restart to update"), Hint: sn.Line, Press: t.restart}
	case Installing:
		return screen.UpdatePill{Label: i18n.T("Preparing to restart…")}
	case DownloadFailed:
		return screen.UpdatePill{Label: i18n.T("Retry download"), Hint: sn.Error, Press: t.download}
	default:
		return screen.UpdatePill{Label: t.label, Hint: i18n.T("Download update"), Press: t.download}
	}
}

// showUpdates also works when Settings is already open on another category.
func (u *Updates) showUpdates() {
	s := u.attached()
	s.Req.ShowUpdates = true
	s.OpenWindow(state.WinSettings)
	u.poke()
}
