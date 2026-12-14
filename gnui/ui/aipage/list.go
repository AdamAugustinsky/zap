package aipage

import (
	"bytes"
	"slices"
	"time"

	"gonativeui/rexui"
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget"
	"gonativeui/widget/base"

	"zapfast/format"
	"zapfast/i18n"
	"zapfast/model"
	"zapfast/state"
	"zapfast/ui/aiaccess"
	"zapfast/ui/screen"
)

type chooser struct {
	search    ui.TextBuffer
	filter    int
	key       listKey
	expires   int64
	ids, next []uint64
	list      base.VListState
	bar       base.ScrollState
	selected  model.ChatRef
}

type listKey struct {
	state                             uint64
	chats, order, contacts, me, query uint32
	locale                            i18n.Locale
	filter                            int
}

func (p *Page) list(e *screen.Env, r screen.Rect, a *state.Account) {
	body, tb := pane(e, r, 0, "ai access", i18n.T("AI access"))
	tb.Title()
	tb.End()
	k, c, l := e.K.Kit, e.C(), &p.chooser
	e.Begin(body, "ai list")
	defer e.End()
	k.NextPadding(8, 4, 8, 0)
	k.NextGap(8)
	k.BeginContainer(ui.AxisY, ui.CrossStart, "column", ui.Px(body.W), ui.Px(body.H), ui.Clip)
	defer k.EndContainer()
	on := i18n.T("Off")
	if e.S.Settings.AIAccess {
		on = i18n.T("On")
	}
	c.NextSemValueBytes(base.StrBytes(on))
	row := rexui.BeginListRow(k, i18n.T("AI settings"), rexui.ListRowOpts{Height: 40, Radius: 8, Selected: e.S.AIChat == 0, Focusable: true})
	k.Icon(p.gear, k.Theme().Colors[theme.Label])
	k.NextWidth(ui.Pct(1))
	rexui.Label(k, i18n.T("AI settings"), rexui.LabelOpts{Style: rexui.TextSemibold})
	rexui.Label(k, on, rexui.LabelOpts{Color: row.Text2()})
	if rexui.EndListRow(k, &row).Clicked {
		e.S.OpenAI(a, 0)
	}

	label := i18n.T("Search chats") + "###ai search"
	if e.S.Req.FocusSearch {
		e.S.Req.FocusSearch = false
		c.SetFocus(base.FieldKey(c.ParentKey(), label))
		c.SetFocusVisible(true)
	}
	k.NextWidth(ui.Pct(1))
	search := rexui.SearchField(k, label, &l.search, i18n.T("Search chats"), rexui.FieldOpts{Size: theme.SizeLarge})
	rexui.SegmentedControl(k, i18n.T("Chats"), &l.filter, []string{i18n.T("All"), i18n.T("With access")}, rexui.SegmentedOpts{Size: theme.SizeSmall})
	l.sync(e, a)
	if search.Submitted && len(l.ids) > 0 {
		e.S.OpenAI(a, model.ChatRef(l.ids[0]))
		c.SetFocus(0)
	}
	k.BeginContainer(ui.AxisY, ui.CrossStart, "rows", ui.Pct(1), widget.Fill, 0)
	defer k.EndContainer()
	if len(l.ids) == 0 {
		title := i18n.T("No chats yet")
		if len(l.search.Bytes()) != 0 {
			title = i18n.T("No results")
		} else if l.filter != 0 {
			title = i18n.T("No chats with AI access")
		}
		rexui.EmptyState(k, title, rexui.EmptyStateOpts{})
		return
	}
	if l.selected != e.S.AIChat {
		l.selected = e.S.AIChat
		if l.selected != 0 {
			l.list.ScrollToID(uint64(l.selected), base.AlignNearest)
		}
	}
	v := base.BeginVList(c, "ai chats", &l.list, base.VListOpts{Estimate: e.Pt(52), Line: 40, BarRoom: k.VListBarRoom("ai chats", &l.bar)})
	for i := v.First; i < v.Last; i++ {
		ref := model.ChatRef(v.Item(i))
		// The virtual list may still be finishing a long reorder.
		if a.AITarget(ref) {
			p.chatRow(e, a, a.Model.Chats.At(ref))
		}
	}
	base.EndVList(&v)
	c.Push(v.Outer)
	sv := base.ScrollView{Outer: v.Outer, Inner: v.Body, State: &l.bar, Axes: base.ScrollVertical}
	rexui.ScrollBars(k, &sv)
	c.Pop()
}

// Filter on chat identities only. Include archived chats and saved grants
// while the main switch is off, so they can still be withdrawn.
func (l *chooser) sync(e *screen.Env, a *state.Account) {
	m := a.Model
	key := listKey{chats: m.Chats.Gen(), order: m.Chats.OrderGen(), contacts: m.Contacts.Gen(), me: m.Me.Gen(), query: l.search.Rev(), locale: i18n.Current(), filter: l.filter}
	if l.filter != 0 {
		key.state = e.S.Gen()
	}
	if key != l.key || l.expires != 0 && l.expires <= e.S.Now().Unix() {
		reset := key.filter != l.key.filter || key.query != l.key.query
		l.key, l.expires = key, 0
		q := bytes.TrimSpace(l.search.Bytes())
		needle := format.FoldKey(string(q))
		l.next = l.next[:0]
		for _, ref := range m.Chats.Order() {
			if !a.AITarget(ref) {
				continue
			}
			ch := m.Chats.At(ref)
			if l.filter != 0 {
				g, ok := a.AIGrant(ch.ID())
				if !ok {
					continue
				}
				if g.Expires != 0 && (l.expires == 0 || g.Expires < l.expires) {
					l.expires = g.Expires
				}
			}
			if len(q) > 0 && !format.ContainsFold(m.ChatName(ch), needle) && !format.ContainsFold(m.GroupSearchNames(ch), needle) && !bytes.Contains(model.Phone(ch.ID()), q) {
				continue
			}
			l.next = append(l.next, uint64(ref))
		}
		if !slices.Equal(l.ids, l.next) {
			l.ids, l.next = l.next, l.ids
			l.list.Reset(l.ids)
		}
		if reset && len(l.ids) > 0 {
			l.list.ScrollToID(l.ids[0], base.AlignStart)
		}
	}
	if l.expires != 0 {
		e.C().WakeIn(int64(time.Unix(l.expires, 0).Sub(e.S.Now())))
	}
}

func (p *Page) chatRow(e *screen.Env, a *state.Account, ch model.Chat) {
	k, c := e.K.Kit, e.C()
	name := a.Model.ChatName(ch)
	mode, status := aiaccess.Status(e, a, ch)
	c.NextSemValueBytes(base.StrBytes(status))
	// The virtual list already keys its items by chat. A name containing
	// the widget label separator still needs to be announced in full.
	row := rexui.BeginListRow(k, "permission", rexui.ListRowOpts{
		Selected: e.S.AIChat == ch.Ref(), Height: 52, Radius: 8, Focusable: true,
		OwnPad: true, Pad: [4]float32{8, 0, 8, 0}, Gap: 8,
	})
	c.SetSemNameBytes(row.ID, name)
	avatar(e, a, ch, 32)
	k.NextGap(0)
	k.BeginContainer(ui.AxisY, ui.CrossStart, "title", ui.Pct(1), ui.Children(1), 0)
	k.NextWidth(ui.Pct(1))
	rexui.LabelBytes(k, name, rexui.LabelOpts{Style: rexui.TextSemibold})
	k.NextWidth(ui.Pct(1))
	rexui.Label(k, status, rexui.LabelOpts{Style: rexui.TextCaption, Color: row.Text2()})
	k.EndContainer()
	if mode != aiaccess.Off {
		p.badge.Draw(k, mode, mode.Label(c))
	}
	if rexui.EndListRow(k, &row).Clicked {
		e.S.OpenAI(a, ch.Ref())
	}
}
