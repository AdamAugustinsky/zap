package main

import (
	"strconv"
	"zapfast/logic"
	"zapfast/sys"
	"zapfast/theme"
	"zapfast/ui/accounts"
	"zapfast/ui/aipage"
	"zapfast/ui/calls"
	"zapfast/ui/chatlist"
	"zapfast/ui/chatview"
	"zapfast/ui/composer"
	"zapfast/ui/conversation"
	"zapfast/ui/cropper"
	"zapfast/ui/dialogs"
	"zapfast/ui/info"
	"zapfast/ui/lock"
	"zapfast/ui/login"
	"zapfast/ui/mapview"
	"zapfast/ui/msginfo"
	"zapfast/ui/peek"
	"zapfast/ui/picker"
	"zapfast/ui/screen"
	"zapfast/ui/settings"
	"zapfast/ui/spotlight"
	"zapfast/ui/stickermaker"
	"zapfast/ui/viewer"
)

// screens wires every screen package into its slot: the one place the app
// names them (ui/CONTRACT.md). A screen's owner changes only its own line
// here, if its entry point changes at all. The demo keeps the themes out of
// the app's data folder.
func screens(demo bool) *screen.Set {
	var th *theme.Theme
	if demo {
		th = theme.NewIn("", false)
	} else {
		th = theme.New()
	}
	ls := lock.New()
	wireLock(ls)
	st := settings.New()
	settings.LoginItem = sys.LoginItem
	return &screen.Set{
		Login:    login.New(),
		Lock:     ls,
		Accounts: accounts.New(),

		ChatList:     chatlist.New(),
		AIPage:       &aipage.Page{},
		Conversation: conversation.New(),
		Search:       conversation.NewSearch(),
		Composer:     composer.New(),
		Info:         info.New(),
		MessageInfo:  msginfo.New(),
		CallsPage:    calls.NewPage(),
		CallsContent: calls.NewContent(),
		CallBar:      calls.NewBar(),

		Picker:     picker.New(),
		Dialogs:    dialogs.New(),
		Spotlight:  spotlight.New(),
		Peek:       peek.New(),
		PeekWindow: peek.NewWindow(),
		// the split view's other panes: the same screens, their own
		MorePanes:    morePanes(5),
		PipWindow:    chatview.NewPip(),
		Cropper:      cropper.New(),
		StickerMaker: stickermaker.New(),

		Settings: st,
		Viewer:   viewer.New(),
		// the viewer over the main window, as it opens unless asked apart
		ViewerInline: viewer.NewInline(),
		MapView:      mapview.New(),
		Call:         calls.NewWindow(),

		Theme:  th,
		System: newSys(ls),
		Logic:  logic.New(),

		Updates: st.Updates(),
		Tickers: []screen.Ticker{&avTicker{}, st.Updates()}, // the updater: selfupdate.Started after the first frames
	}
}

// morePanes are n split view panes' screens beside the first.
func morePanes(n int) []screen.PaneScreens {
	p := make([]screen.PaneScreens, n)
	for i := range p {
		name := " " + strconv.Itoa(i+2)
		p[i] = screen.PaneScreens{Conversation: conversation.NewPane(name), Composer: composer.NewPane(name)}
	}
	return p
}
