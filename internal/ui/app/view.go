package app

import (
	"strings"
	"time"

	mygoi18n "github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/keepfocus"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// lookKey is what the window's content is made again for: the look (theme,
// accent, mode, effects, motion, reloaded tokens) and the language shown,
// which the content reads as plain values when it is made.
type lookKey struct {
	look theme.Look
	lang uint64
}

// lookNow is the key, followed.
func (a *App) lookNow() lookKey { return lookKey{theme.CurrentLook(), a.lang.Get()} }

// shellState is what the main window's content reads while it lives: the
// facts the page, the layers and the bars follow together.
type shellState struct {
	// layerOpen: a module's layer is over the window; overlayOpen: a module's
	// overlay covers the page column.
	layerOpen, overlayOpen *ui.Memo[bool]
	// tint is the sidebar's opacity over the window's material now, 1 for a
	// solid sidebar. Followed.
	tint func() float32
	// room is the room the window buttons take at the start and at the end
	// of the window's top edge. Followed.
	room func() (lead, trail float32)
}

// view is AppShell: the sidebar and the top bar on the surface tone, the
// routed page on the ground with the modules' asides beside it and their
// overlays over it, the modules' bars across the bottom, and their layers
// over the whole window. Only the page area scrolls (each page owns its
// scroll container, which its virtualised lists need).
//
// It runs once for the window. What follows the window and the app as
// signals (the route, the open layers, the motion policy, the menu bar) is
// watched here and lasts as long as the window; what is made of plain values
// (colours, type, strings) is made again when the look or the language
// changes (lookKey).
func (a *App) view() {
	c := ui.Current()
	st := a.watchWindow(c)
	a.rememberRoute()
	a.keys.attach()
	a.initModules()
	a.remade(func() { a.content(c, st) })
}

// remade makes content, and makes it again when the look or the language
// changes: what it made goes first. The marked control that had the keyboard
// focus (keepfocus) has it again; the pages' scroll places are their
// states' (kit.PageFrame), which a page made again starts from. (ui.DynamicOn
// makes the new content before the old goes, and a module's state that its
// view sets as it is made and clears in an OnCleanup, as the player's
// focusIn, would be cleared by the old content's cleanup after the new one
// set it.)
func (a *App) remade(content func()) {
	c := ui.Current()
	live, first := ui.NewSignal(true), true
	ui.Watch(a.lookNow, func(lookKey, lookKey) {
		if first {
			first = false
			return
		}
		// The control with the focus asks for it again under its key
		// (keepfocus), once the content is made.
		keepfocus.Capture()
		live.Set(false)
		c.Post(func() {
			live.Set(true)
			c.Post(keepfocus.Release)
		})
	})
	ui.Show(live, content)
}

// content is the window's content: everything made of the look and the
// language.
func (a *App) content(c *ui.Context, st *shellState) {
	dir := a.direction()
	c.Root().Direction(dir)
	a.swipe.RightToLeft = dir == ui.RightToLeft

	// The window's keys come to the dispatcher by shortcut, and the "?" that
	// MyGo gives no Key on GTK and AppKit by the root's input it observes
	// (kit.ShiftSlash), wherever the focus is in it. Over the window's
	// material (macOS) the root is clear, so it shows behind the sidebar,
	// and the main column draws the ground instead.
	ground := theme.C("ground")
	c.Root().Style(s.Dynamic(func() s.Attr {
		if st.tint() < 1 {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))
	root := ui.Column().IgnoreInput(st.layerOpen).ObserveInput(a.keys.slash.Observe).Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(func() s.Color {
			if st.tint() < 1 {
				return s.Transparent
			}
			return ground
		}))
	a.swipe.Attach(root)
	// The first frame drawn opens the network.
	root.Draw(func(*ui.Painter, ui.Rect) { a.paintOnce.Do(a.painted) })
	root.Children(func() {
		ui.Row().Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			ui.Show(a.sidebar, func() {
				a.sidebarView(st)
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(theme.C("line")))
			})
			a.mainColumn(st)
		})
		for _, m := range a.mods {
			if m.Slots.Bottom != nil {
				m.Slots.Bottom()
			}
		}
	})
	for _, m := range a.mods {
		if m.Slots.Layer != nil {
			a.layer(m)
		}
	}
	kit.OverlayLayer()
}

// layer builds a module's layer over the whole window. One with a LayerOpen
// is made while it is open, as a modal overlay: assistive technology sees it
// and what is above it alone (the page behind is inert to it), and the focus
// stays in it. The window's shortcuts wait outside a modal, so they are made
// again inside it, before the layer's own keys. One without (dialogs, the
// palette) is made at once in a wrapper that takes no input: an input-taking
// box over the page would swallow every pointer press.
func (a *App) layer(m module.Module) {
	if m.Slots.LayerOpen == nil {
		ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).IgnoreInput(true).Children(m.Slots.Layer)
		return
	}
	ui.Show(m.Slots.LayerOpen, func() {
		ui.Overlay(func() {
			ui.Column().Key("layer:"+m.ID).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).Modal().ObserveInput(a.keys.slash.Observe).Children(func() {
				a.keys.attach()
				m.Slots.Layer()
			})
		})
	})
}

// direction is the window's direction: right to left for a language written
// so (Arabic, Hebrew…, as the language shown, i18n.Locale, says), else left
// to right. Set on the root before anything is built, so every element, the
// layers and the popups inherit it.
// The answer is kept per language: parsing the tag on every build, for both
// windows, is work a build can skip.
func (a *App) direction() ui.Direction {
	if loc := i18n.Locale(); a.dirLocale != loc {
		a.dirLocale, a.dir = loc, ui.LeftToRight
		if mygoi18n.Direction(loc) == mygoi18n.RightToLeft {
			a.dir = ui.RightToLeft
		}
	}
	return a.dir
}

// painted is the first frame drawn: the network opens (SystemService
// logs "startup: first paint").
func (a *App) painted() {
	if a.firstPaint != nil {
		a.firstPaint()
	}
}

// mainColumn is the top bar over the page area, on the ground over the
// window's material.
func (a *App) mainColumn(st *shellState) {
	ground := theme.C("ground")
	col := ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill), s.Background(func() s.Color {
		if st.tint() < 1 {
			return ground
		}
		return s.Transparent
	}))
	col.Children(func() {
		a.topBar(st)
		theme.Hairline()
		a.statusBanner()
		ui.Row().Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			// An open overlay covers the page, which keeps its place (and
			// its scroll) while it is hidden.
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Background(ground)).Hidden(st.overlayOpen).Children(func() {
				a.page(st)
			})
			for _, m := range a.mods {
				if m.Slots.Aside != nil {
					m.Slots.Aside()
				}
			}
			for _, m := range a.mods {
				if o := m.Slots.Overlay; o != nil && o.Open != nil {
					ui.Show(o.Open, func() {
						ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(ground)).Children(o.Build)
					})
				}
			}
		})
	})
}

// page builds the route the router shows.
func (a *App) page(st *shellState) {
	c := ui.Current()
	a.router.View(func(r *ui.Route) {
		for _, rt := range a.routes {
			if !r.Match(rt.Pattern) {
				continue
			}
			if rt.Title != nil {
				r.Title(func() string { return rt.Title(r) })
			}
			a.whileShown(c, st, r, func() { rt.Build(r) })
			return
		}
		// A path no module registered (a saved or linked page that is not
		// ported): the start page, not an empty window.
		c.Post(func() {
			if a.router.Path() != a.start {
				a.router.Replace(a.start)
			}
		})
	})
}

// graceAfterOverlay is how long a page stays made after an overlay that
// hid it closes: the frame that shows the page again says so.
const graceAfterOverlay = 200 * time.Millisecond

// whileShown makes a page's content while the page is the one shown, and
// not once it is hidden: MyGo's router keeps up to ten pages it left made,
// and their queries would stay read (never mounted again, refetched in the
// background, retried forever). The page is made as it first shows; it goes
// when a frame found its element out of sight, and is made again as the
// router shows it again (one frame later: whether it shows is what a frame
// says). An overlay that covers the page column keeps it, as the page keeps
// its place under it.
func (a *App) whileShown(c *ui.Context, st *shellState, r *ui.Route, build func()) {
	built := ui.NewSignal(true)
	grace := ui.NewSignal(false)
	seen := false
	in := r.Page().InView(ui.InViewOptions{})
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	ui.Watch(st.overlayOpen.Get, func(open, _ bool) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if open {
			grace.Set(true)
		} else if grace.Peek() {
			cancel = c.After(graceAfterOverlay, func() { cancel = nil; grace.Set(false) })
		}
	})
	ui.Watch(func() bool { return in.Get() || grace.Get() }, func(on, _ bool) {
		switch {
		case on:
			if seen && !built.Peek() {
				// Shown again: the control that had the focus has it again.
				keepfocus.Restore(r)
				c.Post(keepfocus.Release)
			}
			seen = true
			built.Set(true)
		case seen:
			built.Set(false)
		}
	})
	ui.OnCleanup(func() { keepfocus.Forget(r) })
	ui.Show(built, func() { keepfocus.Scope(r, build) })
}

// topBar is the top bar: history, the search a module provides, room
// to grab the window by, the notification centre's bell and the account
// menu modules provide.
func (a *App) topBar(st *shellState) {
	var search, account func()
	var notices func([]module.Activity)
	var acts []module.Activity
	for _, m := range a.mods {
		if search == nil && m.Slots.TopBarSearch != nil {
			search = m.Slots.TopBarSearch
		}
		if account == nil && m.Slots.TopBarAccount != nil {
			account = m.Slots.TopBarAccount
		}
		if notices == nil && m.Slots.TopBarNotices != nil {
			notices = m.Slots.TopBarNotices
		}
		if m.Slots.Activity != nil {
			acts = append(acts, *m.Slots.Activity)
		}
	}
	// A hidden title bar: the top bar is the window's, dragging it, and
	// keeps clear of the window buttons; the sidebar's header takes the
	// leading ones while the sidebar shows (macOS's, Linux's on the left).
	row := ui.Row().Style(
		s.Height(theme.Current().Metric["top-bar"]), s.Width(s.Fill), s.Background(theme.C("surface")),
		s.PaddingStart(func() float32 {
			lead, _ := st.room()
			if a.sidebar.Get() {
				return 12
			}
			return max(12, lead+8)
		}),
		s.PaddingEnd(func() float32 {
			_, trail := st.room()
			return max(16, trail+8)
		}),
		s.Gap(12), s.Align(s.Center))
	if a.drawnTitleBar {
		row.DragWindow()
	}
	row.Children(func() {
		ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
			// MyGo's labels are English only.
			ui.BackButton(a.router).Label(i18n.T("Back")).Tooltip(i18n.T("Back"))
			ui.ForwardButton(a.router).Label(i18n.T("Forward")).Tooltip(i18n.T("Forward"))
		})
		if search != nil {
			ui.Row().Style(s.MinWidth(240), s.Basis(520), s.Shrink(1), s.Grow(0)).Children(search)
		}
		ui.Box().Style(s.Grow(1), s.MinWidth(64), s.Height(1))
		if notices != nil || account != nil {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				if notices != nil {
					notices(acts)
				}
				if account != nil {
					account()
				}
			})
		}
	})
}

// sidebarView is the sidebar: the modules' links by section, their
// sections in the scrolling middle, their footers and footer links, on the
// surface tone at the tint's opacity over the window's material (1:
// solid).
func (a *App) sidebarView(st *shellState) {
	tk := theme.Current()
	surface := theme.C("surface")
	ui.Column().Style(
		s.Width(tk.Metric["sidebar"]), s.Height(s.Fill), s.Overflow(s.Clip), s.Padding(0, 12, 12),
		s.Background(func() s.Color { return surface.Alpha(st.tint()) }),
	).Label(i18n.T("Main")).Role(ui.RoleGroup).Children(func() {
		a.brand(st)
		ui.Column().Style(s.Gap(2), s.Margin(8, 0, 0, 0)).Children(func() {
			for _, n := range a.nav[module.NavPrimary] {
				a.navLink(n)
			}
		})
		ui.ScrollView().Style(s.Grow(1), s.Basis(0), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Padding(0, 0, 16)).Children(func() {
				if len(a.nav[module.NavLibrary]) > 0 {
					theme.Text(i18n.T("Library"), "meta").Style(s.TextColor(theme.C("ink-faint")), s.Padding(24, 10, 6))
					ui.Column().Style(s.Gap(2)).Children(func() {
						for _, n := range a.nav[module.NavLibrary] {
							a.navLink(n)
						}
					})
				}
				for _, m := range a.mods {
					if m.Slots.SidebarSection != nil {
						m.Slots.SidebarSection()
					}
				}
			})
		})
		ui.Column().Style(s.Gap(2)).Children(func() {
			for _, n := range a.nav[module.NavFooter] {
				a.navLink(n)
			}
		})
	})
}

// titleBarRoom is the room the window buttons take at the start and at the
// end of the window's top edge, as a followed reader: the title bar's
// physical left and right, swapped in a right-to-left window.
func (a *App) titleBarRoom(c *ui.Context) func() (lead, trail float32) {
	bar := c.TitleBar()
	return func() (lead, trail float32) {
		b := bar.Get()
		if a.direction() == ui.RightToLeft {
			return b.Right, b.Left
		}
		return b.Left, b.Right
	}
}

// brand is the sidebar's header: the mark (a record label seen from above,
// amber with a spindle hole) and the wordmark.
func (a *App) brand(st *shellState) {
	row := ui.Row().Style(
		s.Height(theme.Current().Metric["top-bar"]),
		s.PaddingStart(func() float32 {
			lead, _ := st.room()
			return max(10, lead-4)
		}),
		s.PaddingEnd(10), s.Gap(8), s.Align(s.Center))
	if a.drawnTitleBar {
		row.DragWindow()
	}
	row.Children(func() {
		ui.Row().Style(s.Width(20), s.Height(20), s.Radius(10), s.Background(theme.C("amber")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Width(4), s.Height(4), s.Radius(2), s.Background(theme.C("surface")))
		})
		theme.Text(i18n.T("Sona"), "heading").Style(s.FontWeight(700), s.LetterSpacing(-0.4), s.TextColor(theme.C("ink")))
	})
}

// navLink is one sidebar link: active on its page (and below it unless
// Exact), with the icon at 16 and the label.
func (a *App) navLink(n module.NavItem) {
	label := n.Label()
	tk := theme.Current()
	active, hover, ink, muted := theme.C("active"), theme.C("hover"), theme.C("ink"), theme.C("ink-muted")
	on := ui.NewMemo(func() bool { return navActive(a.router.Path(), n) })
	hot := ui.NewSignal(false)
	lit := ui.NewMemo(func() bool { return on.Get() || hot.Get() })
	row := ui.ButtonBase().Key("nav:"+n.To).Role(ui.RoleLink).Label(label).Style(
		s.Height(tk.Metric["nav-row"]), s.Padding(0, 10, 0, 10), s.Gap(10), s.Justify(s.Start), s.Align(s.Center),
		s.Radius(tk.Radius["md"]), s.Cursor(s.CursorPointer),
		s.Background(func() s.Color {
			switch {
			case on.Get():
				return active
			case hot.Get():
				return hover
			}
			return s.Transparent
		}))
	keepfocus.Mark(row, "shell.nav:"+n.To)
	row.OnHover(func(in bool) { hot.Set(in) })
	row.OnClick(func() { a.router.Push(n.To) })
	ui.Watch(on.Get, func(on, _ bool) {
		if on {
			row.Current(ui.CurrentPage)
		} else {
			row.Current(ui.CurrentNone)
		}
	})
	row.Children(func() {
		if n.Icon != "" {
			ui.DynamicOn(lit.Get, func(lit bool) {
				fg := muted
				if lit {
					fg = ink
				}
				theme.Glyph(n.Icon, tk.Metric["nav-icon"], theme.GlyphOpts{Color: fg})
			})
		}
		theme.Text(label, "body").Style(s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.Dynamic(func() s.Attr {
			switch {
			case on.Get():
				return s.Of(s.TextColor(ink), s.FontWeight(500))
			case hot.Get():
				return s.TextColor(ink)
			}
			return s.TextColor(muted)
		}))
	})
}

// navActive is TanStack's active link: the page itself, or below it
// (a whole path segment) unless the item is Exact.
func navActive(path string, n module.NavItem) bool {
	if path == n.To {
		return true
	}
	return !n.Exact && n.To != "/" && strings.HasPrefix(path, strings.TrimSuffix(n.To, "/")+"/")
}
