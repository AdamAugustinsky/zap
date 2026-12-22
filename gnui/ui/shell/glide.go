package shell

import (
	"gonativeui/theme"
	"gonativeui/ui"
	"gonativeui/widget/workspace"

	ztheme "zapfast/theme"
)

// The panes glide (the motion rules' 3: things come from where they live).
// Hiding the list (⌘B) sweeps its right edge toward the rail and fades it,
// and the conversation widens into its place; the side pane comes in from the
// window's edge and folds away the same way. The list moves the layout
// itself so the split dividers and tabs track it. A divider dragged,
// the window resized, a narrow window (which slides on its own) and Reduce
// Motion place them at once.

// paneGlide is where the list, the conversation and the side pane are
// drawn, by PaneID.
type paneGlide struct {
	last [4][4]float32 // where each was last shown
	wh   [2]float32    // the window's size the frame before
	on   bool          // this frame eases
	list listSlide
}

// listSlide moves the entire leading edge of the workspace on one clock.
// The list keeps its natural width while clipped. Neither the chat nor a
// split divider should ease a second time towards this moving edge.
type listSlide struct {
	expanded, moving, split bool
	at                      int64
	phase, rail, width, top float32
}

func ease(t float32) float32 {
	t = min(1, max(0, t))
	return t * t * (3 - 2*t)
}

// sidebar returns the rail's displayed width, the workspace origin (x, y)
// and the list's top edge. Running the same timeline backwards lets a second
// ⌘B reverse a transition without first jumping to either endpoint. low is
// the panes' top while the list is hidden: band, or 0 when the chat's title
// row shares the band (liftChat).
func (sh *Shell) sidebar(rail, top, band, low, gut float32) (float32, float32, float32, float32) {
	e, l, g := &sh.env, &sh.panes, &sh.glide
	s := &g.list
	expanded := !l.Hidden(paneList)
	split := e.Acct().SplitOn()
	compact := e.Pt(railPt)
	listTop := band
	if rail > compact {
		listTop = 0
	}
	target := float32(0)
	if expanded {
		target = 1
		s.rail, s.top = rail, top
		if !s.moving {
			s.width = e.Pt(max(minListPt, min(maxListPt, l.Fixed(paneList))))
		}
	} else if s.expanded && !s.moving {
		// An inspector may have constrained the list below its saved width.
		if last := g.last[paneList]; last[2] > last[0] {
			s.width = last[2] - last[0]
		}
	}
	now := e.C().Input().Time
	dur := e.K.Theme().Dur(ztheme.T.DurStandard)
	switch {
	// A new split needs its final room immediately so its divider can
	// be dragged from the first frame the second composer appears.
	case !g.on || dur <= 0 || s.width <= 0 || s.split != split:
		s.phase = target
	case expanded == s.expanded && s.phase != target:
		dt := float32(max(now-s.at, 0)) / (dur * 1e9)
		if expanded {
			s.phase = min(1, s.phase+dt)
		} else {
			s.phase = max(0, s.phase-dt)
		}
	}
	// Snap the ordinary pane easings to the layout through the final
	// frame so they never continue the last few pixels on a second clock.
	g.on = g.on && !s.moving && s.expanded == expanded && s.phase == target
	s.at, s.expanded, s.split = now, expanded, split
	s.moving = s.phase != target
	if !s.moving {
		return rail, rail, top, listTop
	}
	e.C().RequestFrame()
	// Clear the traffic lights before the full-height headers slide up.
	rail = theme.Snap(theme.Lerp(compact, s.rail, ease(s.phase/0.65)))
	lift := ease((s.phase - 0.45) / 0.55)
	top = theme.Snap(theme.Lerp(low, s.top, lift))
	if s.rail > compact {
		listTop = theme.Snap(band * (1 - lift))
	}
	// Slide the layout's full-sized list off the leading edge on entry.
	// On exit the workspace has already hidden it, so move the chat's
	// origin instead. Both directions place the divider at the same x.
	x := rail + theme.Snap((s.width+gut)*ease(s.phase))
	if expanded {
		// Keep the effective width on reversal, even when the inspector
		// constrained a wider preference. syncPanes restores the preference
		// each frame, and the list divider is inactive during the slide.
		l.SetFixed(paneList, s.width/e.K.Scale())
		x -= s.width + gut
	}
	return rail, x, top, listTop
}

var glideKey = ui.HashString(0, "zapfast/pane glide")

// glideFrame decides whether this frame eases: not while a divider is
// dragged, the window changes size, or a narrow window shows one pane.
func (sh *Shell) glideFrame(W, H float32, narrow, dragged bool) {
	g := &sh.glide
	g.on = sh.Slides && !narrow && !dragged && g.wh == [2]float32{W, H}
	g.wh = [2]float32{W, H}
}

// glided is where pane id is drawn this frame and how far it is shown
// (0..1): easing toward the layout's place, and, for the list and the side
// pane coming or going, that far from their edge (gut is the gutter).
func (sh *Shell) glided(id workspace.PaneID, gut float32) ([4]float32, float32) {
	g, l := &sh.glide, &sh.panes
	c, r := sh.env.C(), sh.env.K.Theme()
	on := l.Shown(id)
	if on {
		g.last[id] = l.Rect(id)
	}
	b := g.last[id]
	d := ztheme.T.DurStandard
	if !g.on {
		d = 0 // at once
	}
	t := theme.Glide(c, r, ui.KeyN(glideKey, uint64(id)), on, d)
	rate := float32(theme.Instant)
	if d > 0 {
		rate = r.Toward(d, on)
	}
	x0 := c.AnimateValue(ui.KeyN(glideKey, 10+uint64(id)), b[0], rate)
	x1 := c.AnimateValue(ui.KeyN(glideKey, 20+uint64(id)), b[2], rate)
	pr := [4]float32{theme.Snap(x0), b[1], theme.Snap(x1), b[3]}
	if id == paneSide && t < 1 {
		w := (pr[2] - pr[0] + gut) * (1 - t)
		pr[0], pr[2] = theme.Snap(pr[0]+w), theme.Snap(pr[2]+w)
	}
	return pr, t
}
