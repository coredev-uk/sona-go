package onboarding

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The layer's metrics: the card's top edge stays put from step to step at the
// larger of 24 and a tenth of the window, a step taller than the window
// scrolls inside it. Where the window has the room (a card of at least
// railMinPanel, and the rail's height under the head) the card is two panes,
// the step rail beside the step, up to panelWidth wide; otherwise it is the
// narrow card, narrowWidth wide, with the steps as a strip under its head.
const (
	panelWidth   = 800
	railMinPanel = 720
	narrowWidth  = 640
	panelMargin  = 24
	headerHeight = 16 + 32 + 8 + stripHeight // the narrow card's head: padding, the title row, the gap, the strip
	headHeight   = 56                        // the wide card's head: the title row alone
	footHeight   = 64
)

// cardWidth is the card's width on a window w wide, and whether it holds the
// rail (wideLayout also asks for the height).
func cardWidth(w float32) (width float32, rail bool) {
	room := max(w-2*panelMargin, 0)
	if room >= railMinPanel {
		return min(panelWidth, room), true
	}
	return min(narrowWidth, room), false
}

// stepText is each step's title and the one line under it.
func stepText(step string, signedIn bool) (title, line string) {
	switch step {
	case store.SetupAccount:
		return stepName(step), i18n.T("Signing in brings your library, playlists and recommendations, and plays whole songs. Sona keeps the sign-in in your keyring and never saves your password.")
	case store.SetupPlayback:
		return stepName(step), i18n.T("What plays your music and how it sounds.")
	case store.SetupConnections:
		return stepName(step), i18n.T("Optional. Keep a record of what you play, or show it on Discord.")
	case store.SetupAppearance:
		return stepName(step), i18n.T("Each choice applies at once, to the app behind.")
	case store.SetupDesktop:
		return stepName(step), i18n.T("How Sona starts, and what it does in the background.")
	case store.SetupDone:
		title = i18n.T("Setup Is Done")
		if signedIn {
			title = i18n.T("You're All Set")
		}
		return title, i18n.T("Settings has all of this, and Settings → General runs the setup again.")
	}
	return i18n.T("Welcome to Sona"), i18n.T("Sona plays Apple Music on this computer.")
}

// arrive is a step the layer has not shown yet (an opening, a way on or back,
// a jump from the strip, a sign-in asked for elsewhere): what belongs to
// reaching it. The step's title takes the focus by itself (it is a new
// element), and its body is a new scroll container, so it starts at its top.
func (o *onboarding) arrive(step string) {
	o.shown = step
	o.resetListenBrainz()
	if step == store.SetupDone {
		o.complete() // saved once: a later run finds the setup already marked
	}
}

// metrics are the card's: the step rail beside the step, or not, and the
// room the window leaves. Only the rail changes what is made; the sizes are
// followed.
type metrics struct{ top, maxH, width float32 }

func metricsOf(sz ui.Size) (m metrics, rail bool) {
	m.top = max(panelMargin, sz.Height/10)
	m.maxH = max(sz.Height-m.top-panelMargin, 0)
	m.width, rail = cardWidth(sz.Width)
	// The rail needs its height between the head and the foot; a short window
	// takes the strip instead.
	rail = rail && m.maxH-headHeight-footHeight >= railHeight()
	return m, rail
}

// layer is the first-run setup: a modal sheet over the live app (a module
// layer, so it covers the sidebar, top bar and player bar, which stay inert
// behind the scrim), sized to its step. Its frame: where the setup is (a strip
// of the steps), the step's title and line, the step, and its way on along the
// foot. Every step can be skipped ("Not now", Continue, a later step in the
// strip); "Skip setup" ends it at once, and Escape asks first. Opened by Go on
// a first start (/welcome, services.StartRoute), its ?step= links and
// Settings → General's "Set up Sona again" (SetupLayer.tsx). It is made once
// with the window and builds the sheet while the setup is open.
func (o *onboarding) layer() {
	surf := o.env.Surfaces
	size := ui.Current().Size()
	// Reaching a step, and leaving the setup, are what the open state and
	// the step say; a layer made again (a language change) is not an arrival.
	ui.Watch(func() string {
		if !surf.SetupOpen() {
			return ""
		}
		return surf.SetupStep()
	}, func(step, _ string) {
		switch {
		case step == "":
			if o.shown != "" {
				o.shown, o.sec, o.secStep = "", nil, ""
				o.resetListenBrainz()
			}
		case step != o.shown:
			o.arrive(step)
		}
	})
	ui.Show(surf.SetupOpen, func() {
		signedIn := signedInOf(o.authQ())
		ui.Overlay(func() {
			ui.DynamicOn(func() bool { _, rail := metricsOf(size.Get()); return rail }, func(rail bool) {
				o.card(size, rail, signedIn)
			})
		})
	})
}

// card is the sheet: the scrim and the panel on it.
func (o *onboarding) card(size ui.Reader[ui.Size], rail bool, signedIn func() bool) {
	surf := o.env.Surfaces
	tk := theme.Current()
	sizes := func() metrics { m, _ := metricsOf(size.Get()); return m }
	head := float32(headerHeight)
	if rail {
		head = headHeight
	}
	titleOf := func() string { t, _ := stepText(surf.SetupStep(), signedIn()); return t }
	lineOf := func() string { _, l := stepText(surf.SetupStep(), signedIn()); return l }

	back := ui.Column().Key("setup").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Background(theme.C("scrim")), s.Align(s.Center),
		s.Dynamic(func() s.Attr { return s.Padding(sizes().top, 0, 0, 0) })).Modal()
	back.Children(func() {
		sh := tk.Shadow["float"]
		panel := ui.Column().Key("panel").Style(s.Radius(tk.Radius["lg"]), s.Background(theme.C("raised")), s.Overflow(s.Clip), s.Shadow(s.BoxShadow{X: sh.X, Y: sh.Y, Blur: sh.Blur, Spread: sh.Spread, Color: sh.Color}),
			s.Dynamic(func() s.Attr { m := sizes(); return s.Of(s.Width(m.width), s.MaxHeight(m.maxH)) })).Role(ui.RoleDialog).Label(titleOf).Description(lineOf)
		if edge := theme.C("dialog-border"); edge.A > 0 {
			panel.Style(s.BorderWidth(1), s.BorderColor(edge))
		}
		panel.Children(func() {
			ui.DynamicOn(surf.SetupStep, func(step string) {
				// What the step makes of the sign-in is its own: a new section
				// for each step reached.
				if step != o.secStep {
					o.sec, o.secStep = nil, step
				}
				o.header(step, rail)
				o.body(step, func() float32 { return max(sizes().maxH-head-footHeight, 0) }, titleOf, lineOf, signedIn, rail)
				o.foot(step, signedIn)
			})
		})
	})
	// A press on the scrim does nothing; Escape on the last step is Done,
	// elsewhere it asks first.
	back.OverlayShortcut(0, ui.KeyEscape, func() {
		if surf.SetupStep() == store.SetupDone {
			o.leave()
		} else {
			o.askToSkip()
		}
	})
}

// askToSkip asks before Escape ends the setup; what was chosen so far is kept.
func (o *onboarding) askToSkip() {
	kit.Confirm(kit.ConfirmOptions{
		Title:        i18n.T("Skip the Rest of the Setup?"),
		Body:         i18n.T("What you've chosen so far is kept. Settings → General runs the setup again."),
		ConfirmLabel: i18n.T("Skip setup"),
	}, func(skip bool) {
		if skip {
			o.leave()
		}
	})
}

// header is the card's head: the mark, the setup's name and position and
// "Skip setup" (not on the last step). On the narrow card the strip of steps
// is under it; beside the step rail the head is the one row.
func (o *onboarding) header(step string, rail bool) {
	if rail {
		ui.Row().Key("header").Style(s.Width(s.Fill), s.Height(headHeight), s.NoShrink(true), s.Padding(0, 24), s.Gap(8), s.Align(s.Center)).Children(func() {
			o.headRow(step)
		})
		return
	}
	ui.Column().Key("header").Style(s.Width(s.Fill), s.Height(headerHeight), s.NoShrink(true), s.Padding(16, 24, 0, 24), s.Gap(8)).Children(func() {
		ui.Row().Key("title-row").Style(s.Width(s.Fill), s.Height(32), s.Gap(8), s.Align(s.Center)).Children(func() {
			o.headRow(step)
		})
		o.stepStrip(step)
	})
}

// headRow is what the head's row holds, from the mark to Skip setup.
func (o *onboarding) headRow(step string) {
	// The Sona mark: a record label seen from above, amber with a spindle hole.
	ui.Row().Key("mark").Style(s.Width(20), s.Height(20), s.NoShrink(true), s.Radius(10), s.Background(theme.C("amber")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Box().Key("hole").Style(s.Width(4), s.Height(4), s.Radius(2), s.Background(theme.C("surface")))
	})
	theme.Text(i18n.T("Set Up Sona"), "ui").Style(s.FontWeight(600), s.TextColor(theme.C("ink")))
	theme.Figures(i18n.T("{position} of {total}", "position", stepIndex(step)+1, "total", len(setupSteps)), "meta").
		Style(s.TextColor(theme.C("ink-faint")))
	ui.Box().Key("spacer").Style(s.Grow(1))
	if step != store.SetupDone {
		kit.Button(i18n.T("Skip setup"), kit.ButtonOpts{
			Variant: kit.Ghost, Size: kit.SizeSM, Muted: true,
			Tip: i18n.T("Ends the setup; Settings → General opens it again."),
		}).Key("skip").Style(s.Margin(0, -10, 0, 0)).OnClick(o.leave)
	}
}

// body is the step, beside the step rail when the card has one: its title (the
// dialog's name, which takes the focus when the step is reached), its line and
// the step itself, scrolling when taller than the window.
func (o *onboarding) body(step string, maxHeight func() float32, title, line func() string, signedIn func() bool, rail bool) {
	if !rail {
		o.stepPane(step, maxHeight, title, line, false)
		return
	}
	ui.Row().Key("main").Style(s.Width(s.Fill), s.Shrink(1), s.MinHeight(0), s.MaxHeight(maxHeight), s.Align(s.Stretch)).Children(func() {
		o.stepRail(step)
		o.stepPane(step, maxHeight, title, line, true)
	})
}

// stepPane is the scrolling step; beside the rail it takes the rest of the row.
func (o *onboarding) stepPane(step string, maxHeight func() float32, title, line func() string, rail bool) {
	pane := ui.ScrollView().Key("body:"+step).Style(s.Shrink(1), s.MinHeight(0), s.MaxHeight(maxHeight))
	if rail {
		pane.Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(20, 28, 28, 28))
	} else {
		pane.Style(s.Width(s.Fill), s.Padding(20, 24, 24, 24))
	}
	pane.Children(func() {
		ui.Column().Key("content").Style(s.Width(s.Fill)).Children(func() {
			o.stepHead(step, title, line)
			ui.Column().Key("step").Style(s.Width(s.Fill), s.Margin(20, 0, 0, 0)).Children(func() {
				switch step {
				case store.SetupAccount:
					o.accountStep()
				case store.SetupPlayback:
					o.playbackStep()
				case store.SetupConnections:
					o.connectionsStep()
				case store.SetupAppearance:
					o.appearanceStep()
				case store.SetupDesktop:
					o.desktopStep()
				case store.SetupDone:
					o.doneStep()
				default:
					o.welcomeStep()
				}
			})
		})
	})
}

// stepHead is the step's title and its line. The welcome sets them beside
// the large mark, at the display size.
func (o *onboarding) stepHead(step string, title, line func() string) {
	// The title takes the focus: a group named by it holds the heading,
	// because Orca reads a focused heading's role and level only (it takes a
	// heading's words from the text, which MyGo gives to labels).
	heading := func(style string) {
		focus := ui.Column().Key("title-focus").Style(s.Width(s.Fill)).Role(ui.RoleGroup).Label(title).TabStop(false).FocusRing(false)
		focus.Children(func() {
			theme.Text(title, style).Key("title").Style(s.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(2)
		})
		focus.AutoFocus()
	}
	if step == store.SetupWelcome {
		ui.Row().Key("lead").Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
			bigMark()
			ui.Column().Key("words").Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				heading("display")
				theme.Text(line, "ui").Key("line").Style(s.TextColor(theme.C("ink-muted")))
			})
		})
		return
	}
	heading("page")
	theme.Text(line, "ui").Key("line").Style(s.TextColor(theme.C("ink-muted")), s.MaxWidth(480), s.Margin(6, 0, 0, 0))
}

// bigMark is the Sona mark at the welcome's size: the label's amber disc,
// two grooves inside its edge and the spindle hole. Decorative.
func bigMark() {
	groove := theme.C("on-amber").Alpha(0.2)
	ui.Row().Key("big-mark").Style(s.Width(56), s.Height(56), s.NoShrink(true), s.Radius(28), s.Background(theme.C("amber")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Row().Key("groove-outer").Style(s.Width(42), s.Height(42), s.Radius(21), s.BorderWidth(1), s.BorderColor(groove), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Row().Key("groove-inner").Style(s.Width(28), s.Height(28), s.Radius(14), s.BorderWidth(1), s.BorderColor(groove), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Box().Key("hole").Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(theme.C("raised")))
			})
		})
	})
}

// foot is the way on along the bottom: Back (not on the welcome) and the
// forward button: "Get started", "Continue", "Done" (which leaves), or on the
// Apple Music step while signed out the ghost "Not now" with the sign-in
// form's own Sign in beside it as the primary action.
func (o *onboarding) foot(step string, signedIn func() bool) {
	ui.Column().Key("foot").Style(s.Width(s.Fill), s.Height(footHeight), s.NoShrink(true)).Children(func() {
		theme.Hairline().Key("line")
		ui.Row().Key("row").Style(s.Width(s.Fill), s.Grow(1), s.Padding(0, 24), s.Gap(12), s.Align(s.Center)).Children(func() {
			if step != store.SetupWelcome {
				kit.Button(i18n.T("Back"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Icon: "chevron-left"}).Key("back").
					Style(s.Margin(0, 0, 0, -10)).OnClick(func() { o.goToStep(stepBefore(step)) })
			}
			ui.Box().Key("spacer").Style(s.Grow(1))
			next := func(label string, v kit.ButtonVariant) {
				kit.Button(label, kit.ButtonOpts{Variant: v, Size: kit.SizeSM}).Key("forward").OnClick(func() { o.goToStep(stepAfter(step)) })
			}
			switch step {
			case store.SetupWelcome:
				next(i18n.T("Get started"), kit.Default)
			case store.SetupAccount:
				ui.Show(func() bool { return !signedIn() }, func() {
					// "Not now" is the way past the sign-in; its own Sign in lands beside it.
					next(i18n.T("Not now"), kit.Ghost)
					o.section().FootAction()
				}, func() {
					next(i18n.T("Continue"), kit.Default)
				})
			case store.SetupDone:
				kit.Button(i18n.T("Done"), kit.ButtonOpts{Size: kit.SizeSM}).Key("forward").OnClick(o.leave)
			default:
				next(i18n.T("Continue"), kit.Default)
			}
		})
	})
}
