package settings

import (
	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// general is Settings → General: the language (once there is a choice),
// starting Sona, its window, what it does while music plays, and updates.
// Rows the platform can't back keep their place and say so.
func (s *settings) general() {
	s.section(6, func(caps services.Capabilities) {
		st := s.st
		s.stack(func() {
			s.languagePanel(st)
			s.group("general-startup", i18n.T("Starting Sona"), "", func() {
				s.startupRows(st, caps)
				s.startPageRow(st)
				s.greetingRow(st)
				s.useNameRow(st)
				s.linkHandlerRow(caps)
				s.setupRow()
			})
			s.group("general-window", i18n.T("Window"), "", func() {
				s.closeActionRow(st, caps)
				if caps.WindowControls.Native == "frame" {
					s.titleBarRow(st, caps)
				}
				s.windowSizeRow(st)
			})
			s.group("general-playing", i18n.T("While Music Plays"), "", func() { s.playingRows(st, caps) })
			s.group("general-releases", i18n.T("New Releases"), "", func() { s.releaseRows(st, caps) })
			s.updatesGroup(st)
		})
	})
}

// firstErr is the error of a query that has no data (a failed read), nil
// while both have theirs.
func firstErr(hasA bool, errA error, hasB bool, errB error) error {
	switch {
	case !hasA && errA != nil:
		return errA
	case !hasB && errB != nil:
		return errB
	}
	return nil
}

// saveDesktop saves a change of the desktop settings.
func (s *settings) saveDesktop(change func(*config.Desktop)) {
	s.save(func(st *config.Settings) { change(&st.Desktop) })
}

// lastPage is the "Open on" value standing for the page Sona was last on
// (a select needs a non-empty value; no route is spelled so).
const lastPage = "last-page"

// openOn is the page Sona opens on, as the shell resolves it: the saved
// start page if it is registered in this build, else the first registered
// one (App.startPath's fallback). Callers check d.ResumeLastRoute first:
// then the shell opens on the remembered route, no fixed page.
func (s *settings) openOn(d config.Desktop) (route, label string) {
	for _, p := range startPages() {
		if !s.hasRoute(p.Route) {
			continue
		}
		if route == "" || p.Route == d.StartPage {
			route, label = p.Route, p.Label
		}
		if p.Route == d.StartPage {
			break
		}
	}
	return route, label
}

// startPageRow is "Open on": the pages Sona can open on that exist in this
// build.
func (s *settings) startPageRow(st func() config.Settings) {
	items := []kit.SelectItem{kit.SelectOption(lastPage, i18n.T("The page you were last on"))}
	for _, p := range startPages() {
		if s.hasRoute(p.Route) {
			items = append(items, kit.SelectOption(p.Route, p.Label))
		}
	}
	current := func() string {
		d := st().Desktop
		if d.ResumeLastRoute {
			return lastPage
		}
		route, _ := s.openOn(d)
		return route
	}
	s.selectRow(rowOpts{
		ID: "start-page", Title: i18n.T("Open on"),
		Desc: i18n.T("The page Sona shows when it starts. Your queue is always kept."),
	}, current, items, false, func(v string) {
		if v == lastPage {
			s.saveDesktop(func(d *config.Desktop) { d.ResumeLastRoute = true })
			return
		}
		s.saveDesktop(func(d *config.Desktop) { d.StartPage, d.ResumeLastRoute, d.LastRoute = v, false, "" })
	})
}

// greetingRow turns the greeting that opens For You on or off.
func (s *settings) greetingRow(st func() config.Settings) {
	s.switchRow(rowOpts{
		ID: "home-greeting", Title: i18n.T("Greeting on For You"),
		Desc: i18n.T("Opens the page with good morning, good afternoon or good evening, by the time on this computer."),
	}, func() bool { return st().Home.Greeting }, false, func(on bool) {
		s.save(func(n *config.Settings) { n.Home.Greeting = on })
	})
}

// useNameRow adds the first name from the person's Apple Music profile to
// the greeting. It has nothing to act on while the greeting is off.
func (s *settings) useNameRow(st func() config.Settings) {
	s.switchRow(rowOpts{
		ID: "home-use-name", Title: i18n.T("Use my name"),
		Desc: i18n.T("Adds the first name on your Apple Music profile to the greeting, when you have one. It stays on this computer."),
	}, func() bool { return st().Home.UseName }, func() bool { return !st().Home.Greeting }, func(on bool) {
		s.save(func(n *config.Settings) { n.Home.UseName = on })
	})
}
