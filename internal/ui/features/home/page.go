package home

import (
	"context"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// homeStale is how long a read of Home is fresh (v0.2.0: staleTime 60 s).
const homeStale = time.Minute

// homePage is HomePage: the header and what the account's sign-in state and
// Home's query allow. Signed out, offline without a copy, or empty: the
// local shelves under a notice.
func (h *home) homePage(_ *ui.Route) {
	// The refresh mutation belongs to the page's mount, as useMutation's; so
	// does the artist tracker's shelf's place on the page (releasesShelf).
	h.refreshErr = ui.NewSignal[error](nil)
	h.releases = shelfUndecided
	h.page.Scroll(kit.Const(""), func(*kit.Pane, func() float32) {
		ui.Column().Key("home").Children(h.homeBody)
	})
}

// modeKind is which of Home's states the page is in.
type modeKind int

const (
	// modeLoading: Go is still restoring the sign-in, or Home is being read.
	modeLoading modeKind = iota
	// modeUnknown: signed out or not, Go has not said: only the header.
	modeUnknown
	modeSignedOut
	// modeOffline: no copy of Home and no way to fetch one.
	modeOffline
	modeFailed
	// modeEmpty: Apple's page holds no shelf at all.
	modeEmpty
	modeFull
)

// homeMode is what the page is made of: a change of it makes the page anew.
// lead says a full page has a lead band (Top Picks).
type homeMode struct {
	kind modeKind
	lead bool
}

// homeAuth is the sign-in state as the page reads it.
type homeAuth struct {
	state    string
	known    bool
	offline  bool
	signedIn bool
}

// homeView is what the page follows: the sign-in state, Home's query while
// an account is signed in, and the plan of Apple's shelves.
type homeView struct {
	auth *ui.Memo[homeAuth]
	res  *ui.Memo[store.Result[services.HomePage]]
	// sections are Apple's shelves; they are the same slice until the page is
	// renewed.
	sections *ui.Memo[[]services.Section]
	plan     *ui.Memo[homePlan]
	mode     *ui.Memo[homeMode]
	// renewed changes as Apple's page does: what holds its shelves is made
	// anew then.
	renewed *ui.Memo[sectionsKey]
}

// sectionsKey identifies a slice of shelves.
type sectionsKey struct {
	first *services.Section
	n     int
}

func sameSections(a, b []services.Section) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func (h *home) view() *homeView {
	d := &homeView{}
	d.auth = ui.NewMemo(func() homeAuth {
		st, known := h.authState()
		a := homeAuth{known: known}
		if known {
			a.state, a.offline = st.State, st.Offline
		}
		a.signedIn = account.HasAccount(a.state)
		return a
	})
	d.res = ui.NewMemoFunc(func() store.Result[services.HomePage] {
		if !d.auth.Get().signedIn {
			return store.Result[services.HomePage]{}
		}
		return store.Use(h.env.Queries, keyHome, h.disc.Home, store.Options{Stale: homeStale})
	}, nil)
	d.sections = ui.NewMemoFunc(func() []services.Section {
		if r := d.res.Get(); d.auth.Get().signedIn && r.HasData {
			return r.Data.Sections
		}
		return nil
	}, sameSections)
	d.plan = ui.NewMemoFunc(func() homePlan { return planHome(d.sections.Get()) }, nil)
	d.renewed = ui.NewMemo(func() sectionsKey {
		list := d.sections.Get()
		k := sectionsKey{n: len(list)}
		if len(list) > 0 {
			k.first = &list[0]
		}
		return k
	})
	d.mode = ui.NewMemo(func() homeMode {
		a, r := d.auth.Get(), d.res.Get()
		switch {
		case a.state == "restoring" || (a.signedIn && !r.HasData && r.Err == nil):
			// Restoring: Go is still reading the sign-in from the keyring, so
			// not signed out.
			return homeMode{kind: modeLoading}
		case !a.signedIn && !a.known:
			return homeMode{kind: modeUnknown}
		case !a.signedIn:
			return homeMode{kind: modeSignedOut}
		case r.Err != nil && a.offline:
			return homeMode{kind: modeOffline}
		case r.Err != nil:
			return homeMode{kind: modeFailed}
		}
		p := d.plan.Get()
		if p.lead == nil && len(p.open) == 0 && len(p.index) == 0 {
			return homeMode{kind: modeEmpty}
		}
		return homeMode{kind: modeFull, lead: p.lead != nil}
	})
	return d
}

func (h *home) homeBody() {
	d := h.view()
	ctx := h.env.ItemsCtx(nil) // once per page: the sections share it
	ui.DynamicOn(d.mode.Get, func(m homeMode) {
		switch m.kind {
		case modeLoading:
			h.pageHead(d)
			h.leadSkeleton()
		case modeUnknown:
			h.pageHead(d)
		case modeSignedOut:
			h.pageHead(d)
			h.signInLead()
			h.localShelves(false, ctx)
		case modeOffline:
			h.pageHead(d)
			h.offlineLead()
			h.newReleases()
			h.localShelves(true, ctx)
		case modeFailed:
			h.pageHead(d)
			kit.QueryError(h.env.Queries, i18n.T("Couldn't load your recommendations"), d.res.Get, keyHome)
			h.newReleases()
			h.localShelves(true, ctx)
		case modeEmpty:
			h.pageHead(d)
			h.refreshError()
			h.newReleases()
			h.localShelves(true, ctx)
		case modeFull:
			h.fullPage(m.lead, d, ctx)
		}
	})
}

// fullPage is Home with Apple's shelves: the lead band, the artist tracker's
// shelf, the shelves and the index. The header stays as Apple's page is
// renewed (the Refresh button keeps the focus); what Apple's page holds is
// made anew.
func (h *home) fullPage(lead bool, d *homeView, ctx kit.ItemsCtx) {
	h.leadBand(lead, d, func() {
		h.pageHead(d)
		h.refreshError()
		if lead {
			ui.DynamicOn(d.renewed.Get, func(sectionsKey) {
				if p := d.plan.Peek(); p.lead != nil {
					h.homeLead(*p.lead, ctx)
				}
			})
		}
	})
	ui.DynamicOn(d.renewed.Get, func(sectionsKey) {
		plan := d.plan.Peek()
		h.newReleases()
		for i := range plan.open {
			h.homeSection(plan.open[i], ctx)
		}
		if len(plan.index) > 0 {
			h.shelfIndex(plan.index, ctx)
		}
	})
}

// refreshError is the block that says the last refresh failed, above the
// page that stays.
func (h *home) refreshError() {
	failed := h.refreshErr
	ui.Show(func() bool { return failed.Get() != nil }, func() {
		kit.ErrorBlock(i18n.T("Couldn't refresh your recommendations"), failed.Peek(), kit.ErrorBlockOpts{OnRetry: h.refresh}).
			Style(s.Margin(0, 0, 32, 0))
	})
}

// subline is when Home was picked (or that it could not be renewed).
func (h *home) subline(d *homeView) string {
	r := d.res.Get()
	if !d.auth.Get().signedIn || !r.HasData || r.Data.FetchedAt <= 0 {
		return ""
	}
	fetched := i18n.RelativeTime(time.UnixMilli(r.Data.FetchedAt), h.now())
	if r.Data.Stale {
		return i18n.T("Couldn't refresh · from {fetched}", "fetched", fetched)
	}
	return i18n.T("Picked for you {fetched}", "fetched", fetched)
}

// pageHead is the page's masthead. With the greeting on (the default) it opens
// with the greeting at the display size, as the page's opening statement,
// and "For You", still the level-1 heading, is the title line under it: at
// the section size, with when Home was picked on its baseline and Refresh
// at the far end. With the greeting off the title is the page title at 24,
// as on every page.
func (h *home) pageHead(d *homeView) {
	greetingOn := ui.NewMemo(func() bool {
		cfg, _ := h.homeSettings()
		return cfg.Greeting
	})
	line := ui.NewMemo(func() string { return h.subline(d) })
	// Offline a refresh can only fail; Go renews Home when it reconnects.
	canRefresh := func() bool {
		a := d.auth.Get()
		return a.signedIn && !a.offline
	}
	ui.Column().Key("page-head").Style(s.Width(s.Fill), s.Margin(0, 0, 28, 0), s.NoShrink(true)).Children(func() {
		ui.Show(greetingOn.Get, func() { h.greeting(h.homeSettings) })
		ui.Row().Key("line").Style(s.Width(s.Fill), s.MinHeight(32), s.Align(s.Center), s.Gap(24), s.NoShrink(true)).Children(func() {
			ui.Row().Key("words").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Baseline), s.Gap(14)).Children(func() {
				ui.DynamicOn(greetingOn.Get, func(on bool) {
					titleStyle := "page"
					if on {
						titleStyle = "heading"
					}
					theme.Text(i18n.T("For You"), titleStyle).Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.NoShrink(true)).Role(ui.RoleHeading).Level(1)
				})
				ui.Show(func() bool { return line.Get() != "" }, func() {
					theme.Text(line, "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
				})
			})
			ui.Show(canRefresh, func() {
				ui.Row().Key("actions").Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(h.refreshButton)
			})
		})
	})
}

// now is the clock the freshness line is read against.
func (h *home) now() time.Time {
	if h.env.Players != nil && h.env.Players.Now != nil {
		return h.env.Players.Now()
	}
	return time.Now()
}

// refresh asks Go for a new Home (RefreshHome); the page it returns replaces
// the cached one.
func (h *home) refresh() {
	if h.refreshing.Peek() {
		return
	}
	h.refreshing.Set(true)
	h.refreshErr.Set(nil)
	disc := h.disc
	go func() {
		page, err := disc.RefreshHome(context.Background())
		h.env.Post(func() {
			h.refreshing.Set(false)
			if err != nil {
				h.refreshErr.Set(err)
				return
			}
			store.Set(h.env.Queries, keyHome, page)
		})
	}()
}

// refreshButton is the header's ghost Refresh button: disabled while it
// runs, with the icon spinning (not under reduced motion) and the label
// "Refreshing…".
func (h *home) refreshButton() {
	c := ui.Current()
	tk := theme.Current()
	refreshing := h.refreshing
	label := func() string {
		if refreshing.Get() {
			return i18n.T("Refreshing…")
		}
		return i18n.T("Refresh")
	}
	// A disabled button would lose the focus, which the button keeps while it
	// runs: it is only disabled for assistive technology, painted at 50% as MyGo
	// paints a disabled element, and takes no hover.
	b := ui.ButtonBase().Key("refresh").Style(
		s.Height(32), s.Padding(0, 10, 0, 10), s.Gap(6), s.Align(s.Center), s.Justify(s.Center), s.Radius(tk.Radius["md"]),
		s.Background(s.Transparent), s.TextColor(theme.C("ink")),
		s.Hover(s.Background(theme.C("accent-soft"))), s.When(refreshing, s.Opacity(0.5), s.Hover(s.Background(s.Transparent))),
		theme.FadeStyle("feedback"),
	).Label(label).AccessDisabled(refreshing)
	b.Children(func() {
		kit.SpinIcon(theme.Icon("rotate-cw"), 16, theme.C("ink"), refreshing)
		theme.Text(label, "label").Style(s.SingleLine(true))
	})
	b.OnClick(func() {
		if refreshing.Peek() {
			return
		}
		h.refresh()
		// The button keeps the focus while it is disabled and its name
		// changes: say so once, for what the name change may not carry.
		c.Announce(i18n.T("Refreshing…"))
	})
}
