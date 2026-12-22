package settings

import (
	"os/exec"
	"runtime"

	"gonativeui/app/shell"
	"gonativeui/platform"

	"zapfast/state"
)

// Only the app's own pane may use this scheme. Links from chats and update
// feeds still go through their usual restrictions.
var openNotificationSettings = func() error {
	const pane = "x-apple.systempreferences:com.apple.Notifications-Settings.extension?id="
	return shell.OpenURLWith(pane+platform.BundleID(), shell.URLOptions{Schemes: []string{"x-apple.systempreferences"}})
}

// previewSound plays a notification sound (the Play button, SE-032). The
// Pidgin sounds are not shipped (GPL-2.0): Receive and Alert play macOS's own.
// TODO(sys): package sys plays the notification sounds; share its player.
func previewSound(sc state.SoundChoice) {
	if runtime.GOOS != "darwin" {
		return
	}
	file := ""
	switch sc.Sound {
	case state.SoundReceive:
		file = "/System/Library/Sounds/Glass.aiff"
	case state.SoundAlert:
		file = "/System/Library/Sounds/Ping.aiff"
	case state.SoundCustom:
		file = string(sc.Path)
	}
	if file == "" {
		return
	}
	go func() { _ = exec.Command("/usr/bin/afplay", file).Run() }()
}
