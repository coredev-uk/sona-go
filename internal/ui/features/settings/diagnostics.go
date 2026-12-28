package settings

import (
	"context"
	"reflect"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Query keys: the checks (staleTime 0: they run on every open) and the
// motion artwork status, refetched every 5 s while the page is open.
var (
	keyDiagnostics = store.Key{"diagnostics"}
	keyMotion      = store.Key{"diagnostics", "motion"}
)

const motionRefetch = 5 * time.Second

// What the section asks of the services. Tests replace them (diagSeams).
type (
	diagAPI interface {
		Diagnostics(ctx context.Context) (services.Diagnostics, error)
		DiagnosticsBundle(ctx context.Context) (services.DiagBundle, error)
		OpenLogFolder() error
	}
	motionAPI interface {
		Status() services.MotionStatus
		Report(services.MotionReport)
	}
	inspectorAPI interface{ OpenDeveloperTools() error }
)

// diagSeamState is the section's replaceable collaborators; a nil field is the
// real one.
type diagSeamState struct {
	sys    diagAPI
	mot    motionAPI
	desk   inspectorAPI
	prev   previousAPI
	native func() (services.MotionReport, bool)
}

func (s *settings) diagSeams() *diagSeamsView {
	return &diagSeamsView{stateOf[diagSeamState](s, "seam:diagnostics")}
}

// diagSeamsView resolves the diagSeamState to the real services where unset.
type diagSeamsView struct{ *diagSeamState }

func (v *diagSeamsView) system(s *settings) diagAPI {
	if v.sys != nil {
		return v.sys
	}
	return services.Service[services.SystemService](s.env.Core)
}

func (v *diagSeamsView) motion(s *settings) motionAPI {
	if v.mot != nil {
		return v.mot
	}
	return services.Service[services.MotionService](s.env.Core)
}

// previous is UpdatesService as the previous-version row uses it; nil where
// the section has none (a test's, or no updates service).
func (v *diagSeamsView) previous(s *settings) previousAPI {
	switch {
	case v.prev != nil:
		return v.prev
	case s.updates != nil:
		return s.updates
	}
	return nil
}

func (v *diagSeamsView) desktop(s *settings) inspectorAPI {
	if v.desk != nil {
		return v.desk
	}
	return services.Service[services.DesktopService](s.env.Core)
}

// nativeMotion is the native motion policy's report (env.Motion); false
// without one: motion artwork was not probed.
func (v *diagSeamsView) nativeMotion(s *settings) (services.MotionReport, bool) {
	if v.native != nil {
		return v.native()
	}
	// No motion group until the codec probe has answered: Report's blank
	// codec fields would read as "nothing decodes".
	if s.env.Motion == nil || !s.env.Motion.Probed() {
		return services.MotionReport{}, false
	}
	return s.env.Motion.Report(), true
}

// motionData is the motion artwork group's input: the native policy's report
// (probed false without one) and Go's status once it answered.
type motionData struct {
	report services.MotionReport
	probed bool
	status *services.MotionStatus
}

// diagnostics is Settings → Diagnostics (Diagnostics.tsx DiagnosticsSection).
func (s *settings) diagnostics() {
	c := ui.Current()
	v := s.diagSeams()
	api := v.system(s)
	q := ui.NewMemoFunc(func() store.Result[services.Diagnostics] {
		return store.Use(s.env.Queries, keyDiagnostics, func(ctx context.Context) (services.Diagnostics, error) {
			return api.Diagnostics(ctx)
		})
	}, nil)
	// tick moves every motionRefetch while the page is open: downloads
	// happen meanwhile (another window's covers), and the codec probe may
	// have answered.
	tick := ui.NewSignal(0)
	motion := ui.NewMemoFunc(func() motionData {
		tick.Get()
		report, probed := v.nativeMotion(s)
		if !probed {
			return motionData{}
		}
		mot := v.motion(s)
		m := store.Use(s.env.Queries, keyMotion, func(context.Context) (services.MotionStatus, error) {
			return mot.Status(), nil
		})
		d := motionData{report: report, probed: true}
		if m.HasData {
			status := m.Data
			d.status = &status
		}
		return d
	}, nil)
	var cancel func()
	var again func()
	again = func() {
		if motion.Peek().probed {
			s.env.Queries.Invalidate(keyMotion)
		}
		tick.Set(tick.Peek() + 1)
		cancel = c.After(motionRefetch, again)
	}
	cancel = c.After(motionRefetch, again)
	ui.OnCleanup(func() { cancel() })

	groups := ui.NewMemoFunc(func() []diagGroup {
		r := q.Get()
		if !r.HasData {
			return nil
		}
		var live *services.CDMStatus
		if cr := s.cdmStatus(); cr.HasData {
			d := cr.Data
			live = &d
		}
		gs := diagnosticsGroups(r.Data, live, s.now())
		if m := motion.Get(); m.probed {
			gs = append(gs[:1], append([]diagGroup{motionGroup(m.report, m.status, s.now())}, gs[1:]...)...)
		}
		return gs
	}, func(a, b []diagGroup) bool { return reflect.DeepEqual(a, b) })
	problems := ui.NewMemo(func() int { p, _ := tally(groups.Get()); return p })
	warnings := ui.NewMemo(func() int { _, w := tally(groups.Get()); return w })

	ui.Column().Key("diag").Style(style.Width(style.Fill)).Children(func() {
		s.diagHeader(q, problems, warnings)
		ui.Show(func() bool { return q.Get().Err != nil }, func() {
			kit.QueryError(s.env.Queries, i18n.T("Couldn't run the checks"), q.Get, keyDiagnostics)
		})
		ui.Show(func() bool { r := q.Get(); return !r.HasData && r.Err == nil }, s.diagLoading)
		ui.Column().Key("groups").Style(style.Width(style.Fill), style.Gap(40)).Children(func() {
			ui.For(groups, func(g diagGroup) string { return g.id }, s.diagGroup)
			s.previousVersion()
			ui.Show(func() bool { return s.caps().HasData }, func() {
				s.developerTools(ui.Untrack(func() bool { return s.caps().Data.DeveloperTools }))
			})
		})
	})
}

// diagHeader is the verdict, a status read as it changes, and the three
// buttons. Wide, the verdict is the section's first margin note and the
// buttons its first row; narrow, one wrapping row.
func (s *settings) diagHeader(q *ui.Memo[store.Result[services.Diagnostics]], problems, warnings *ui.Memo[int]) {
	settled := func() bool { r := q.Get(); return r.HasData && !r.Fetching }
	verdict := func() {
		ui.Row().Key("verdict").Style(style.Grow(1), style.MinHeight(32), style.Align(style.Start), style.Gap(10)).Children(func() {
			ui.Show(func() bool { return settled() && problems.Get() > 0 }, func() { statusIcon(statusError).Style(style.Margin(2, 0, 0, 0)) })
			ui.Show(func() bool { return settled() && problems.Get() == 0 }, func() { statusIcon(statusOK).Style(style.Margin(2, 0, 0, 0)) })
			// The status is the words, read as they change: not the icon's
			// "OK" beside them.
			ui.Column().Key("text").Style(style.Shrink(1), style.MinWidth(0)).Role(ui.RoleStatus).Children(func() {
				headline := func() string {
					r := q.Get()
					switch {
					case r.Fetching:
						return i18n.T("Checking the playback host, database and keyring…")
					case r.HasData && problems.Get() > 0:
						return i18n.T("{problems, plural, one {# problem found} other {# problems found}}", "problems", problems.Get())
					case r.HasData:
						return i18n.T("Everything Sona needs is working")
					}
					return ""
				}
				ui.Show(func() bool { return headline() != "" }, func() {
					theme.Text(headline, "heading").Style(style.TextColor(theme.C("ink")))
				})
				ui.Show(func() bool { return settled() && warnings.Get() > 0 }, func() {
					theme.Text(func() string {
						return i18n.T("{warnings, plural, one {# warning to look at below} other {# warnings to look at below}}", "warnings", warnings.Get())
					}, "secondary").Style(style.TextColor(theme.C("ink-muted")))
				})
			})
		})
	}
	buttons := func() {
		ui.Row().Key("buttons").Style(style.Wrap(true), style.Gap(8)).Children(func() {
			kit.Button(i18n.T("Check again"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "rotate-cw", Disabled: func() bool { return q.Get().Fetching }}).OnClick(func() {
				s.env.Queries.Invalidate(keyDiagnostics)
			})
			pending := s.bundleStateOf().pending
			label := func() string {
				if pending.Get() {
					return i18n.T("Collecting…")
				}
				return i18n.T("Copy diagnostics")
			}
			copyBtn := kit.Button(label, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "copy", Disabled: pending}).OnClick(s.copyBundle)
			s.seen["diagnostics-copy"] = true
			logs := kit.Button(i18n.T("Open log folder"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "folder-open"}).OnClick(s.openLogFolder)
			s.seen["diagnostics-logs"] = true
			s.land("diagnostics-copy", copyBtn, copyBtn, nil)
			s.land("diagnostics-logs", logs, logs, nil)
		})
	}
	if s.wide {
		ui.Column().Key("wide").Style(style.Width(style.Fill), style.Margin(0, 0, 40, 0)).Children(func() {
			s.marginal(rowPadY, verdict, func() {
				s.line()
				ui.Row().Key("actions").Style(style.Width(style.Fill), style.Padding(rowPadY, 0)).Children(buttons)
			})
		})
		return
	}
	ui.Box().Key("line").Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(theme.C("line")))
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.GapX(24), style.GapY(12), style.Padding(16, 0, 0, 0), style.Margin(0, 0, 32, 0)).Children(func() {
		verdict()
		buttons()
	})
}

// statusIcon is a row's verdict icon: OK, Warning or Problem for assistive
// technology; nothing visible for none (a 16 DIP gap keeps the values aligned).
func statusIcon(st diagStatus) ui.Element {
	var name, label string
	var color style.Color
	switch st {
	case statusOK:
		name, label, color = "circle-check", i18n.T("OK"), theme.C("positive")
	case statusWarning:
		name, label, color = "triangle-alert", i18n.T("Warning"), theme.C("ink")
	case statusError:
		name, label, color = "circle-alert", i18n.T("Problem"), theme.C("danger")
	default:
		return ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true))
	}
	return ui.Icon(theme.Icon(name)).Style(style.FontSize(16), style.TextColor(color), style.NoShrink(true)).Role(ui.RoleImage).Label(label)
}

// diagGroup is an h3 and its label/value rows.
func (s *settings) diagGroup(g diagGroup) {
	// grid-cols-[200px_…] max-[960px]:grid-cols-[160px_…]
	labelWidth := float32(200)
	if s.narrow {
		labelWidth = 160
	}
	ui.Column().Key("g:" + g.id).Style(style.Width(style.Fill)).Role(ui.RoleGroup).Label(g.title).Children(func() {
		s.marginal(10, func() {
			theme.Text(g.title, "heading").Style(style.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(3)
		}, func() {
			// The values (versions, paths, ids) and the notes under a warning
			// are one selection per group; the labels stay out of it
			// (docs/design.md, "Selectable text"). Copy diagnostics still
			// copies the lot.
			ui.Column().Key("values").Style(style.Width(style.Fill)).Selectable().Children(func() { s.diagRows(g, labelWidth) })
		})
	})
}

// diagRows are a group's label/value rows, each under a rule.
func (s *settings) diagRows(g diagGroup, labelWidth float32) {
	for i, r := range g.rows {
		ui.Box().Key("line"+strconv.Itoa(i)).Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(theme.C("line")))
		ui.Row().Key("row"+strconv.Itoa(i)).Style(style.Width(style.Fill), style.Gap(24), style.Padding(10, 0), style.Align(style.Start)).Children(func() {
			theme.Text(r.label, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.Width(labelWidth), style.NoShrink(true)).Unselectable()
			ui.Column().Key("v").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				ui.Row().Key("val").Style(style.Gap(8), style.Align(style.Start)).Children(func() {
					statusIcon(r.status)
					t := theme.Text(r.value, "secondary").Style(style.TextColor(theme.C("ink")), style.Shrink(1), style.MinWidth(0))
					if r.status == statusError {
						t.Style(style.FontWeight(500))
					}
				})
				if r.detail != "" {
					theme.Text(r.detail, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.Margin(4, 0, 0, 24), style.MaxWidth(576))
				}
			})
		})
	}
}

// diagLoading is the 7-row label/value skeleton, announced busy.
func (s *settings) diagLoading() {
	ui.Column().Key("loading").Style(style.Width(style.Fill)).Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
		s.marginal(10, func() {
			kit.Bar(112, 16)
		}, func() {
			for i := range 7 {
				ui.Box().Key("line"+strconv.Itoa(i)).Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(theme.C("line")))
				ui.Row().Style(style.Width(style.Fill), style.Height(40), style.Align(style.Center), style.Gap(24)).Children(func() {
					kit.Bar(128, 12)
					kit.Bar(float32(160+(i*13)%35*6), 12)
				})
			}
		})
	})
}
