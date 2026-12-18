package discover

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// front is the front page's state (v0.2.0's FrontPage): which card leads,
// the user's pause and the rotation's timer. The signals are made with the
// page: a page made again after it went away starts over (the first card
// leads, rotation is not paused; v0.2.0's component state was lost on
// unmount).
type front struct {
	width kit.WidthTracker
	// at is the lead's place in the items.
	at *ui.Signal[int]
	// paused is the user's pause (the control's state), not the temporary
	// holds.
	paused *ui.Signal[bool]
	rot    rotation
	menus  *kit.ActionMenus
	// keyboard: a control of the hero has the focus from the keyboard.
	keyboard *ui.Signal[bool]
	// window is the queue's first card: the queue shows queueSize cards from
	// it, and moves only when the lead goes past them.
	window *ui.Signal[int]
	// count is how many cards there are.
	count int
	// focusLead: the keyboard showed a queued card in the lead, whose "Show
	// in lead" goes with it; the lead takes the focus as it is made.
	focusLead bool
	// ticks wakes the drawings of the rotation's progress when it changes.
	ticks *ui.Signal[int]
}

// start makes the state of a front page of count cards just made.
func (f *front) start(count int) {
	f.at, f.window = ui.NewSignal(0), ui.NewSignal(0)
	f.paused, f.keyboard = ui.NewSignal(false), ui.NewSignal(false)
	f.ticks = ui.NewSignal(0)
	f.rot, f.focusLead, f.count = rotation{}, false, count
}

// seeKeyboard notes whether control e has the keyboard focus, with its ring
// showing, and returns it. A click focuses the control it lands on too, and
// that focus stays where it is until the user goes somewhere else, so only
// the keyboard's counts as someone at the hero's controls.
func (f *front) seeKeyboard(e ui.Element) ui.Element {
	return e.OnFocus(func(on bool) { f.keyboard.Set(on && e.FocusVisible()) })
}

// choose makes card to the lead; the cards cross-fade. The queue stays where
// it is while the lead goes through it, and moves on to start at the lead
// only when the lead leaves it.
func (f *front) choose(to int) {
	f.at.Set(to)
	switch {
	case f.count <= queueSize:
		f.window.Set(0)
	case (to-f.window.Peek()+f.count)%f.count >= queueSize:
		f.window.Set(to)
	}
}

// repaintOn repaints e whenever the rotation's state or the lead changes: a
// drawing of its progress.
func (f *front) repaintOn(e ui.Element) {
	ui.Effect(func() {
		f.ticks.Get()
		f.at.Get()
		e.Repaint()
	})
}

// pageState is what the pager at the end of the lead's caption shows: how
// many cards there are, and whether the rotation is on offer (a control for
// it).
type pageState struct {
	count     int
	available bool
	label     string
}

// reserve is the room the lead's caption leaves at its end for the pager,
// which sits over it: the rotation control and, with more than one card,
// the count and the two buttons.
func (p pageState) reserve() float32 {
	var w float32
	if p.available {
		w += 36
	}
	if p.count > 1 {
		w += 120
	}
	return w
}

// rotKey is what the rotation's timer follows.
type rotKey struct {
	running bool
	at      int
}

// frontPage is Discover's front page, set as the head of an issue: Apple's
// featured cards, one of them the lead in the hero card's shape, its title
// and line in a caption under it with the pager at the caption's end, and
// the next ones in the rotation as a queue of tiles beside it (under it in
// a narrow window). The lead moves on by itself unless the user pauses it
// or asks for reduced motion, and a row of segments under its picture, one
// a card, shows where it is and how long until the next.
func (d *discover) frontPage(items []services.Item, base kit.ItemsCtx) {
	c := ui.Current()
	count := len(items)
	if count == 0 {
		return
	}
	f := &d.front
	f.start(count)
	ctx := base // the page's own, with the lead's menu
	ctx.Menus, ctx.NoPopup = f.menus, false
	label := i18n.T("Featured")

	sec := ui.Column().Key("front").Style(s.Width(s.Fill), s.Margin(0, 0, 48, 0)).Role(ui.RoleGroup).Label(label)
	width := f.width.Track(sec)
	lay := ui.NewMemo(func() frontLayout { return layoutFor(width(), d.newPg.pg.Height()) })

	// The rotation: one deadline, a timer; only the progress moves in
	// between, in frames that paint it without building the view.
	available := !theme.ReducedMotion() && count > 1
	// Hovering holds, and so does the focus the keyboard put in the hero. The
	// focus a click left there (the pause control, the pager) does not: the
	// pointer has gone, and nothing would ever end the hold.
	hover := ui.NewSignal(false)
	sec.OnHover(func(in bool) { hover.Set(in) })
	inView := sec.InView(ui.InViewOptions{})
	running := ui.NewMemo(func() bool {
		return available && width() > 0 && !f.paused.Get() && !hover.Get() && !f.keyboard.Get() && d.seen(inView.Get())
	})
	// The timer asks again at each deadline, so what the memo cannot follow
	// (the window's visibility) is read fresh then.
	runningNow := func() bool {
		return running.Peek() && d.seen(inView.Peek())
	}
	var cancel func()
	var tick func()
	tick = func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		at := f.at.Peek()
		advance, wait := f.rot.step(c.Now(), runningNow(), at, d.occupied)
		if advance {
			f.choose((at + 1) % count) // the new lead restarts the interval
			return
		}
		f.ticks.Set(f.ticks.Peek() + 1)
		if wait > 0 {
			cancel = c.After(wait, tick)
		}
	}
	ui.Watch(func() rotKey { return rotKey{running.Get(), f.at.Get()} }, func(rotKey, rotKey) { tick() })
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	pg := pageState{count: count, available: available, label: label}

	// The next lead's picture is fetched and decoded while this one is
	// read, so it fades in as a picture rather than as an empty box: the
	// loader is asked for it where it will show, and nothing is drawn.
	if available {
		type ahead struct {
			at  int
			lay frontLayout
		}
		ui.Watch(func() ahead { return ahead{f.at.Get(), lay.Get()} }, func(a, _ ahead) {
			if a.lay.lead <= 0 {
				return
			}
			if src, contain := leadArt(items[(a.at+1)%count]); src != "" {
				kit.PrefetchArtwork(ctx.Art, src, a.lay.lead, kit.ArtOpts{Aspect: a.lay.artAspect(), Contain: contain})
			}
		})
	}

	sec.Children(func() {
		ui.Show(func() bool { return width() > 0 }, func() { // the first frame measures; the next one lays it out
			ui.DynamicOn(lay.Get, func(l frontLayout) {
				if l.beside {
					ui.Row().Key("spread").Style(s.Gap(queueGap), s.Align(s.Start)).Children(func() {
						d.lead(items, l, ctx, pg)
						d.queue(items, l, ctx)
					})
				} else {
					d.lead(items, l, ctx, pg)
					d.queue(items, l, ctx)
				}
				f.menus.Popup()
			})
		})
	})
}

// lead is the lead's box: the card, and the pager over it.
func (d *discover) lead(items []services.Item, lay frontLayout, ctx kit.ItemsCtx, pg pageState) {
	f := &d.front
	ui.Box().Key("lead").Style(s.Width(lay.lead), s.NoShrink(true)).Children(func() {
		ui.DynamicOn(f.at.Get, func(at int) {
			// The cross-fade: the new lead comes in as the old one goes
			// out. MyGo leaves the old card as an inert copy, off the
			// accessibility tree, and takes it away when the fade ends.
			in := ui.Column().Key("in:" + leadKey(items[at], at)).Style(s.Width(lay.lead))
			if !theme.ReducedMotion() {
				in.Style(crossFade(s.X(leadSlide), s.X(-leadSlide)))
			}
			in.Children(func() { d.leadCard(items[at], lay, ctx, pg) })
		})
		// The pager stays while the lead changes under it, so the chevron
		// the keyboard pressed keeps the focus.
		if pg.reserve() > 0 {
			d.pager(pg, lay.art+progressGap+progressHeight+leadCaptionGap+10)
		}
	})
}

// crossFade is the attributes of an element that fades in from enter and out
// to exit over leadFade.
func crossFade(enter, exit s.Attr) s.Attr {
	return s.Of(
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: leadFade, Ease: ui.EaseInOut}, Opacity: true, Pose: true}),
		s.Enter(s.Opacity(0), enter), s.Exit(s.Opacity(0), exit),
	)
}

// seen reports whether the user is looking at the hero: the window is shown
// (the shell tells the motion policy when it hides or minimises) and has the
// keyboard focus (Env.Window: another app or the mini player in front means
// nobody is reading the lead), and the hero is on screen. Followed.
func (d *discover) seen(onScreen bool) bool {
	if m := d.env.Motion; m != nil && !m.Visible() {
		return false
	}
	if !d.env.Window.Focused() {
		return false
	}
	return onScreen
}

// occupied is what only the timer can say: a menu is open (any, the sidebar's
// and the account's too), or the page is
// covered (under Now Playing, lyrics or a modal dialog). The lead waits a
// whole interval more.
func (d *discover) occupied() bool {
	if d.front.menus.IsOpen() || d.newPg.menus.IsOpen() || kit.MenusOpen() || kit.ConfirmPending() {
		return true
	}
	return d.env.Motion.Covered()
}

// leadKey is a card's key: its own card, so a card that changes place keeps
// its state.
func leadKey(it services.Item, index int) string {
	return strconv.Itoa(index) + ":" + it.Kind + ":" + it.ID
}

// leadArt is the lead's picture: the wide banner cropped to the card, else the
// cover whole on the item's colour (contain).
func leadArt(it services.Item) (src string, contain bool) {
	banner := it.Wide.Large
	if banner == "" {
		banner = it.Wide.Medium
	}
	if banner != "" {
		return banner, false
	}
	src = it.Art.Large
	if src == "" {
		src = it.Art.Medium
	}
	return src, true
}

// opener is what opening a card does: go to its page when that route exists,
// or, for an item with no page, what that item does (a station plays, a web
// page opens in the browser). nil: the card leads nowhere (its page is not
// ported). link says it opens a page of Sona's.
func (d *discover) opener(it services.Item, ctx kit.ItemsCtx) (open func(), link bool) {
	path := kit.ItemLink(it)
	switch {
	case path == "":
		if !kit.PlaysWhenOpened(it, ctx.Players) && (it.URL == "" || ctx.OpenURL == nil) {
			return nil, false
		}
		return func() { kit.OpenWithoutPage(it, ctx) }, false
	case d.env.Routed(path):
		return func() { d.env.Nav.Push(path) }, true
	}
	return nil, false
}

// hoverOf makes a reader of whether the pointer is on e, and of whether the
// focus is within it (hot).
func hoverOf(e ui.Element) (hovered, hot func() bool) {
	on := ui.NewSignal(false)
	e.OnHover(func(in bool) { on.Set(in) })
	return on.Get, func() bool { return on.Get() || e.FocusWithin() }
}

// leadCard is the lead: the picture (the wide banner cropped to the card, else
// the cover contained on its colour), under it the rotation's progress, then
// the caption: the title opening the item's page, Apple's line and the
// byline, with the pager at its end. A play button shows on hover or focus
// and the item's menu sits beside the pager.
//
// The card is one opener; the play button, the more button and the pager are
// elements of their own over it (a button or a link is one piece for
// assistive technology, so inside it they would not be on its tree).
func (d *discover) leadCard(it services.Item, lay frontLayout, ctx kit.ItemsCtx, pg pageState) {
	tk := theme.Current()
	f := &d.front
	name := it.Name
	open, link := d.opener(it, ctx)
	// A station with no page plays when the card is pressed and pauses while
	// it plays: the card is that one button and there is no second disc.
	direct := kit.PlaysWhenOpened(it, ctx.Players)
	target, hasTarget := kit.ActionItemOf(it, ctx.Players)
	menu := kit.ActionTarget{Item: target, Name: name, Key: "lead"}
	hasMenu := hasTarget && ctx.Menus.HasMenu(target)
	artH := lay.art
	pager := pg.reserve()
	captionTop := artH + progressGap + progressHeight + leadCaptionGap // the caption's first line

	wrap := ui.Column().Key("wrap").Style(s.Align(s.Start), s.Width(lay.lead))
	hovered, hot := hoverOf(wrap)
	wrap.Children(func() {
		var card ui.Element
		if open != nil {
			card = ui.ButtonBase().Key("card").Style(s.Direction(s.Vertical), s.Align(s.Start), s.Radius(tk.Radius["sm"])).Label(name)
			if link {
				card.Role(ui.RoleLink)
			} else if direct {
				card.Role(ui.RoleButton).Label(func() string { return kit.StationLabel(it, ctx) })
			}
			// Inside the opener, Apple's line and the byline are its description.
			if desc := leadDescription(it); desc != "" {
				card.Description(desc)
			}
		} else {
			card = ui.Column().Key("card").Style(s.Align(s.Start)).Label(name)
		}
		card.Style(s.Width(lay.lead))
		if f.focusLead {
			f.focusLead = false
			card.AutoFocus()
		}
		f.seeKeyboard(card)
		card.Children(func() {
			art := ui.Box().Key("art").Style(s.Width(lay.lead), s.Height(artH), s.Radius(tk.Radius["sm"]), s.Overflow(s.ClipY), s.Background(theme.C("hover")))
			if colour, ok := kit.ParseHex(it.Color); ok {
				art.Style(s.Background(colour))
			}
			art.Children(func() {
				if src, contain := leadArt(it); src != "" {
					// The item's colour shows where the picture does not, and
					// stays when it fails to load.
					kit.Artwork(ctx.Art, src, lay.lead, kit.ArtOpts{
						Aspect: lay.artAspect(), Edge: true, Contain: contain, Fallback: func() {},
					})
				}
			})
			if pg.count > 1 {
				d.progress(lay.lead)
			}
			// Headline, Apple's one line about the card, then the byline
			// (badge · artist or curator). The line's row is kept when a card
			// has none, so the queue beside it does not jump as the lead
			// rotates.
			gap := float32(leadCaptionGap)
			if pg.count <= 1 {
				gap += progressGap + progressHeight // where the progress would be
			}
			ui.Row().Key("caption").Style(s.Width(lay.lead), s.Margin(gap, 0, 0, 0)).Children(func() {
				ui.Column().Key("text").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
					title := func() {
						t := theme.Text(name, "title").Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.TextAlign(s.Start))
						if open != nil {
							t.Style(s.Underline(hovered))
						}
						if direct {
							kit.StationCue(func() bool { return kit.StationPlaying(it, ctx) }, hot)
						}
					}
					if direct {
						ui.Row().Key("name").Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(title)
					} else {
						title()
					}
					line := theme.Text(it.Description, "body").Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.Height(leadLine), s.Margin(2, 0, 0, 0), s.TextAlign(s.Start))
					if it.Description != "" {
						line.Tooltip(it.Description) // clipped: the whole line
					}
					theme.Text(kit.ItemSubtitle(it), "secondary").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.Height(18), s.TextAlign(s.Start))
				})
				room := pager
				if hasMenu {
					room += moreReserve
				}
				ui.Box().Key("pager-room").Style(s.Width(room), s.Height(1), s.NoShrink(true)).IgnoreInput(true) // where the more button and the pager sit
			})
		})
		if ctx.Players.CanPlay(it) && !direct {
			var opener ui.Element
			play := f.seeKeyboard(kit.PlayButton(i18n.T("Play {name}", "name", name), 48)).Key("play").Style(s.Position(s.Absolute), s.Left(16), s.Top(artH-16-48)).Ref(&opener)
			kit.Fade(play, func() bool { return hot() || play.Focused() })
			play.OnClick(func() {
				ctx.Players.PlayItemFrom(it, opener)
			})
		}
		if hasMenu {
			f.seeKeyboard(ctx.Menus.Trigger(card, menu, kit.TriggerOpts{Visible: hot})).Style(s.Position(s.Absolute), s.Right(pager), s.Top(captionTop+12))
		}
		if open != nil {
			kit.ClickOnce(card, open)
		}
	})
}

// leadDescription is what the lead's opener is described by for assistive
// technology: Apple's line about the card, then its byline.
func leadDescription(it services.Item) string {
	var parts []string
	for _, part := range []string{it.Description, kit.ItemSubtitle(it)} {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, ". ")
}

// progress is the rotation's progress under the lead's picture: a segment a
// card, the ones before the lead filled, the ones after it a track. The
// lead's own fills as its interval runs, in frames that only paint it (no
// build, no layout); while the rotation holds or is paused it is a muted
// mark, filled whole, of where the lead is, and so is it under reduced
// motion, where nothing rotates. It is drawn, not read: the pager's count
// says the same to assistive technology.
func (d *discover) progress(w float32) {
	f := &d.front
	rot := &f.rot
	track, mark, ink := theme.C("line"), theme.C("ink-muted"), theme.C("ink")
	count := f.count
	box := ui.Box().Key("progress").Style(s.Width(w), s.Height(progressHeight), s.Margin(progressGap, 0, 0, 0)).IgnoreInput(true)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		at := f.at.Peek()
		seg := (r.W - float32(count-1)*segmentGap) / float32(count)
		radius := r.H / 2
		for i := range count {
			box := ui.Rect{X: r.X + float32(i)*(seg+segmentGap), Y: r.Y, W: seg, H: r.H}
			switch {
			case i < at:
				p.Fill(box, ink, radius)
			case i > at:
				p.Fill(box, track, radius)
			case !rot.armed:
				p.Fill(box, mark, radius)
			default:
				p.Fill(box, track, radius)
				if done := rot.progress(p.Now()); done > 0 {
					box.W = max(seg*done, r.H)
					p.Fill(box, ink, radius)
				}
				p.RepaintAfter(progressStep(seg, p.Scale()))
			}
		}
	})
	f.repaintOn(box)
}

// pager is the control group at the lead caption's end, over the room the
// caption left for it: the rotation's pause control and, with more than one
// card, the buttons that bring the one before or after into the lead, with
// "N of M" between them. They wrap round rather than disabling a button, so
// focus never drops from them to the page. top is where it sits in the
// lead's box.
func (d *discover) pager(pg pageState, top float32) {
	c := ui.Current()
	f := &d.front
	ui.Row().Key("pager").Style(s.Height(28), s.NoShrink(true), s.Position(s.Absolute), s.Right(0), s.Top(top), s.Gap(4), s.Align(s.Center)).Children(func() {
		if pg.available {
			b := kit.Button("", kit.ButtonOpts{
				Variant: kit.Ghost, Size: kit.SizeSM, Filled: true,
				Icon: func() string {
					if f.paused.Get() {
						return "play"
					}
					return "pause"
				},
				A11yLabel: func() string {
					if f.paused.Get() {
						return i18n.T("Play featured rotation")
					}
					return i18n.T("Pause featured rotation")
				},
			}).Key("rotation")
			f.seeKeyboard(b).Style(s.Width(28), s.Height(28), s.Margin(0, 8, 0, 0))
			b.OnClick(func() {
				if f.paused.Peek() {
					c.Announce(i18n.T("Rotation playing"))
				} else {
					c.Announce(i18n.T("Rotation paused"))
				}
				f.paused.Set(!f.paused.Peek())
			})
		}
		if pg.count <= 1 {
			return
		}
		turn := func(by int) {
			to := (f.at.Peek() + by + pg.count) % pg.count
			f.choose(to)
			c.Announce(i18n.T("{current} of {pages}", "current", to+1, "pages", pg.count))
		}
		prev := kit.Button("", kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Icon: "chevron-left", A11yLabel: i18n.T("Previous in {label}", "label", pg.label)}).Key("previous")
		f.seeKeyboard(prev).Style(s.Width(28), s.Height(28)).OnClick(func() { turn(-1) })
		theme.FiguresOf(func() string {
			return i18n.T("{current} of {pages}", "current", f.at.Get()+1, "pages", pg.count)
		}, "meta").Style(s.TextColor(theme.C("ink-muted")), s.Margin(0, 4, 0, 4))
		next := kit.Button("", kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Icon: "chevron-right", A11yLabel: i18n.T("Next in {label}", "label", pg.label)}).Key("next")
		f.seeKeyboard(next).Style(s.Width(28), s.Height(28)).OnClick(func() { turn(1) })
	})
}

// queue is a still window of the featured cards, up to queueSize of them in
// Apple's order, as tiles: beside the lead in two rows of two, or in a row
// under it. The lead goes through it, its tile marked; only when the lead
// leaves it does the window move on, to start at the lead, its tiles
// fading in as the old ones fade out where they were.
func (d *discover) queue(items []services.Item, lay frontLayout, ctx kit.ItemsCtx) {
	count := len(items)
	if count < 2 {
		return
	}
	f := &d.front
	gapX, gapY, top := float32(tileGapX), float32(tileGapY), float32(0)
	if !lay.beside {
		gapX, top = queueNarrowGap, 24
	}
	// The window's own key: a new window is a new grid, which fades in
	// over the old one's copy.
	ui.DynamicOn(f.window.Get, func(window int) {
		grid := ui.Box().Key("queue:"+strconv.Itoa(window)).Style(s.Columns(s.Repeat(lay.columns, s.Fr(1))), s.GapX(gapX), s.GapY(gapY), s.Margin(top, 0, 0, 0), s.NoShrink(true)).
			Role(ui.RoleList).Label(i18n.T("Featured"))
		if !theme.ReducedMotion() {
			grid.Style(crossFade(s.X(0), s.X(0)))
		}
		grid.Children(func() {
			for k := range min(queueSize, count) {
				index := (window + k) % count
				d.queueTile(items[index], index, lay, ctx)
			}
		})
	})
}

// queueTile is a card of the queue: its picture in the hero card's shape
// over its title and byline. It opens its card as the lead does; a play
// button, a "Show in lead" button and the menu show on hover and focus.
// While the card leads, its tile stays where it is, on the active tone (the
// mark of what is selected, never amber), with the lead's progress as a line
// under it, and has no "Show in lead".
//
// The tile is a list item holding the opener and, over it, its buttons:
// controls inside a button are not on the tree assistive technology reads.
func (d *discover) queueTile(it services.Item, index int, lay frontLayout, ctx kit.ItemsCtx) {
	tk := theme.Current()
	f := &d.front
	name := it.Name
	open, link := d.opener(it, ctx)
	// A station with no page plays when the tile is pressed and pauses while
	// it plays: the tile is that one button and there is no second disc.
	direct := kit.PlaysWhenOpened(it, ctx.Players)
	target, hasTarget := kit.ActionItemOf(it, ctx.Players)
	menu := kit.ActionTarget{Item: target, Name: name, Key: "tile:" + strconv.Itoa(index)}
	hasMenu := hasTarget && ctx.Menus.HasMenu(target)
	w, artH := lay.tile, lay.tileArt
	h := artH + tileCaption
	current := func() bool { return f.at.Get() == index }

	item := ui.Column().Key(leadKey(it, index)).Style(s.Width(w)).Role(ui.RoleListItem)
	hovered, hot := hoverOf(item)
	item.Children(func() {
		// The mark of the lead's tile, reaching tileMark past it all round,
		// under the rest; it fades as the lead moves from tile to tile.
		mark := ui.Box().Key("mark").Style(s.Position(s.Absolute), s.Left(-tileMark), s.Top(-tileMark), s.Width(w+2*tileMark), s.Height(h+2*tileMark),
			s.Radius(tk.Radius["md"]), s.ZIndex(-1),
			s.Background(func() s.Color {
				if current() {
					return theme.C("active")
				}
				return s.Transparent
			})).IgnoreInput(true)
		if !theme.ReducedMotion() {
			mark.Style(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: leadFade, Ease: ui.EaseInOut}, Colors: true}))
		}
		var card ui.Element
		if open != nil {
			card = ui.ButtonBase().Key("card").Style(s.Direction(s.Vertical), s.Align(s.Start), s.Radius(tk.Radius["sm"])).Label(name)
			if link {
				card.Role(ui.RoleLink)
			} else if direct {
				card.Role(ui.RoleButton).Label(func() string { return kit.StationLabel(it, ctx) })
			}
			if sub := kit.ItemSubtitle(it); sub != "" {
				card.Description(sub)
			}
		} else {
			card = ui.Column().Key("card").Style(s.Align(s.Start)).Label(name)
		}
		card.Style(s.Width(w))
		ui.Effect(func() {
			if current() {
				card.Current(ui.CurrentItem)
			} else {
				card.Current(ui.CurrentNone)
			}
		})
		f.seeKeyboard(card)
		card.Children(func() {
			art := ui.Box().Key("art").Style(s.Width(w), s.Height(artH), s.Radius(tk.Radius["sm"]), s.Overflow(s.ClipY), s.Background(theme.C("hover")))
			if colour, ok := kit.ParseHex(it.Color); ok {
				art.Style(s.Background(colour))
			}
			art.Children(func() {
				if src, contain := leadArt(it); src != "" {
					kit.Artwork(ctx.Art, src, w, kit.ArtOpts{Aspect: w / artH, Edge: true, Contain: contain, Fallback: func() {}})
				}
			})
			ui.Row().Key("title").Style(s.Width(w), s.Height(20), s.Margin(8, 0, 0, 0), s.Gap(4), s.Align(s.Center)).Children(func() {
				t := theme.Text(name, "label").Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.Grow(1), s.MinWidth(0), s.TextAlign(s.Start))
				if open != nil {
					t.Style(s.Underline(hovered))
				}
				if direct {
					kit.StationCue(func() bool { return kit.StationPlaying(it, ctx) }, hot)
				}
				if hasMenu {
					ui.Box().Key("more-room").Style(s.Width(24), s.Height(1), s.NoShrink(true)).IgnoreInput(true) // where the more button sits
				}
			})
			theme.Text(kit.ItemSubtitle(it), "secondary").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.Width(w), s.Height(18), s.TextAlign(s.Start))
		})
		if ctx.Players.CanPlay(it) && !direct {
			var opener ui.Element
			play := f.seeKeyboard(kit.PlayButton(i18n.T("Play {name}", "name", name), 32)).Key("play").Style(s.Position(s.Absolute), s.Left(8), s.Top(artH-8-32)).Ref(&opener)
			kit.Fade(play, func() bool { return hot() || play.Focused() })
			play.OnClick(func() {
				ctx.Players.PlayItemFrom(it, opener)
			})
		}
		ui.Show(current, func() { d.tileProgress(w, h+tileMark/2) }, func() {
			show := kit.Button(i18n.T("Show in lead"), kit.ButtonOpts{Size: kit.SizeSM, Icon: "maximize-2", A11yLabel: i18n.T("Show in lead: {name}", "name", name)}).Key("show")
			f.seeKeyboard(show).Style(s.Position(s.Absolute), s.Right(8), s.Top(8))
			kit.Fade(show, func() bool { return hot() || show.Focused() })
			show.OnClick(func() {
				// The tile becomes the lead's and its button goes: the
				// keyboard's focus goes on to the lead rather than to
				// nowhere.
				f.focusLead = show.FocusVisible()
				f.choose(index)
			})
		})
		if hasMenu {
			f.seeKeyboard(ctx.Menus.Trigger(card, menu, kit.TriggerOpts{Visible: hot})).Style(s.Position(s.Absolute), s.Right(0), s.Top(artH+6))
		}
		if open != nil {
			kit.ClickOnce(card, open)
		}
	})
}

// tileProgress is the lead's progress as a line across the bottom of its
// tile, top from the tile's top: the lead's segment of the progress under
// the lead, drawn again where the eye is when it is on the queue.
func (d *discover) tileProgress(w, top float32) {
	f := &d.front
	rot := &f.rot
	track, mark, ink := theme.C("line"), theme.C("ink-muted"), theme.C("ink")
	box := ui.Box().Key("progress").Style(s.Position(s.Absolute), s.Left(0), s.Top(top), s.Width(w), s.Height(2)).IgnoreInput(true)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if !rot.armed {
			p.Fill(r, mark, r.H/2)
			return
		}
		p.Fill(r, track, r.H/2)
		if done := rot.progress(p.Now()); done > 0 {
			r.W = max(r.W*done, r.H)
			p.Fill(r, ink, r.H/2)
		}
		p.RepaintAfter(progressStep(w, p.Scale()))
	})
	f.repaintOn(box)
}

// progressStep is how long the fill of a w DIP wide progress line takes to
// move by a device pixel: the next paint is asked for then, in a frame that
// only paints (Painter.After), so a 150 DIP segment repaints about 21 times
// a second and nothing waits on a frame that would draw the same picture.
// At least a 60 Hz frame apart.
func progressStep(w, scale float32) time.Duration {
	px := max(w*scale, 1)
	return max(time.Duration(float64(rotateEvery)/float64(px)), time.Second/60)
}

// frontSkeleton is the front page's frame while it loads: the lead, its
// progress and caption and the queue's tiles as flat bars at their real
// sizes.
func (d *discover) frontSkeleton(m *kit.WidthTracker) {
	tk := theme.Current()
	root := ui.Column().Key("front-skeleton").Style(s.Width(s.Fill), s.Margin(0, 0, 48, 0)).Role(ui.RoleNone)
	width := m.Track(root)
	lay := ui.NewMemo(func() frontLayout { return layoutFor(width(), d.newPg.pg.Height()) })
	root.Children(func() {
		ui.Show(func() bool { return width() > 0 }, func() {
			ui.DynamicOn(lay.Get, func(l frontLayout) {
				lead := func() {
					ui.Column().Key("lead").Style(s.Width(l.lead), s.NoShrink(true)).Children(func() {
						ui.Box().Style(s.Width(l.lead), s.Height(l.art), s.Radius(tk.Radius["sm"]), s.Background(theme.C("hover")))
						ui.Box().Style(s.Width(l.lead), s.Height(progressHeight), s.Margin(progressGap, 0, 0, 0), s.Radius(progressHeight/2), s.Background(theme.C("hover")))
						ui.Row().Style(s.Height(30), s.Margin(leadCaptionGap, 0, 0, 0), s.Align(s.Center)).Children(func() { kit.Bar(l.lead/3, 20) })
						ui.Row().Style(s.Height(leadLine), s.Margin(2, 0, 0, 0), s.Align(s.Center)).Children(func() { kit.Bar(l.lead/2, 14) })
						ui.Row().Style(s.Height(18), s.Align(s.Center)).Children(func() { kit.Bar(l.lead/4, 12) })
					})
				}
				tiles := func() {
					gapX, top := float32(tileGapX), float32(0)
					if !l.beside {
						gapX, top = queueNarrowGap, 24
					}
					ui.Box().Key("queue").Style(s.Columns(s.Repeat(l.columns, s.Fr(1))), s.GapX(gapX), s.GapY(tileGapY), s.Margin(top, 0, 0, 0), s.NoShrink(true)).Children(func() {
						for k := range queueSize {
							ui.Column().Key(k).Style(s.Width(l.tile)).Children(func() {
								kit.Bar(l.tile, l.tileArt)
								ui.Row().Style(s.Height(20), s.Margin(8, 0, 0, 0), s.Align(s.Center)).Children(func() { kit.Bar(l.tile*3/4, 14) })
								ui.Row().Style(s.Height(18), s.Align(s.Center)).Children(func() { kit.Bar(l.tile/2, 12) })
							})
						}
					})
				}
				if l.beside {
					ui.Row().Key("spread").Style(s.Gap(queueGap), s.Align(s.Start)).Children(func() {
						lead()
						tiles()
					})
				} else {
					lead()
					tiles()
				}
			})
		})
	})
}
