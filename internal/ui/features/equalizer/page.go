package equalizer

import (
	"cmp"
	"math"
	"slices"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The page's geometry, in DIPs. The bands panel is one graphic equaliser:
// every fader column is a value, the fader and a name, and the response
// curve is drawn in the box behind the faders' travel, so that its rules and
// the faders share one dB scale.
const (
	padTop     = 28
	padBottom  = 48
	narrow     = 960  // the gutters shrink below this width (as the library's)
	maxWidth   = 1120 // the page column's widest
	chipHeight = 32
	chipGap    = 8

	panelPadX   = 24
	panelPadTop = 24
	panelPadBot = 20
	faderLength = 224 // a fader's whole height, thumb included
	faderGap    = 8   // between a fader and the lines above and below it
	lineHeight  = 16  // the value above a fader and its name below (meta)
	// faderTop is where a fader starts in its column, under its value.
	faderTop = lineHeight + faderGap
	// stageHeight is a fader column: value, fader, name.
	stageHeight = faderTop + faderLength + faderGap + lineHeight
	// thumbInset is how far a fader's travel starts inside its box (half the
	// thumb), which the curve and the rules follow.
	thumbInset = 6
	preampW    = 64 // the preamp's column
	scaleW     = 48 // the dB scale, right of the bands
	ruleGap    = 20 // either side of the rule that sets the preamp apart
	noteGap    = 20
	panelH     = panelPadTop + stageHeight + noteGap + lineHeight + panelPadBot
)

// page is EqualizerPage: the header, the presets as a row of chips, then the
// bands panel, a graphic equaliser the width of the column. Where the
// platform has no equaliser it says so instead.
func (e *equalizer) page(_ *ui.Route) {
	e.body.Scroll(kit.Const(""), func(*kit.Pane, func() float32) {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MaxWidth(maxWidth)).Children(func() { e.content() })
	})
}

// The page's states, which the content is made anew on.
const (
	stateError = iota
	stateLoading
	stateReady
)

// content is everything under the scroll container's padding.
func (e *equalizer) content() {
	if !e.supported() {
		kit.PageHeader(i18n.T("Equaliser"), i18n.T("Not available on this platform yet"), nil)
		e.unavailable()
		return
	}
	settings, info := e.settingsQuery(), e.infoQuery()
	state := ui.NewMemo(func() int {
		st, in := settings.Get(), info.Get()
		switch {
		case cmp.Or(st.Err, in.Err) != nil:
			return stateError
		case !st.HasData || !in.HasData:
			return stateLoading
		}
		return stateReady
	})
	ui.DynamicOn(state.Get, func(k int) {
		switch k {
		case stateError:
			kit.PageHeaderCounted(i18n.T("Equaliser"), "", nil)
			kit.ErrorBlock(i18n.T("Couldn't load the equaliser"), func() error { return cmp.Or(settings.Get().Err, info.Get().Err) }, kit.ErrorBlockOpts{
				OnRetry:  e.refetch,
				Retrying: func() bool { return settings.Get().Fetching || info.Get().Fetching },
			})
		case stateLoading:
			kit.PageHeaderCounted(i18n.T("Equaliser"), "", nil) // the line's place is kept
			e.skeleton()
		default:
			e.ready(settings, info)
		}
	})
}

// sameEq compares two equaliser settings by value.
func sameEq(a, b config.Equalizer) bool {
	return a.Enabled == b.Enabled && a.Preset == b.Preset && a.Preamp == b.Preamp && slices.Equal(a.Custom, b.Custom)
}

// ready is the page with its data: the curve shown is the draft while a
// fader is held, the saved one otherwise. The data is made once; what a save
// or a drag changes is followed by the controls themselves.
func (e *equalizer) ready(settings *ui.Memo[store.Result[config.Settings]], info *ui.Memo[store.Result[services.EqualizerInfo]]) {
	in := info.Peek().Data
	eq := ui.NewMemoFunc(func() config.Equalizer {
		if d := e.draft.Get(); d != nil {
			return *d
		}
		return settings.Get().Data.Audio.Equalizer
	}, sameEq)
	gains := ui.NewMemoFunc(func() []float64 { return gainsOf(eq.Get(), in.Presets) }, func(a, b []float64) bool { return slices.Equal(a, b) })
	room := ui.NewMemo(func() float64 { return -headroom(gains.Get()) })
	dim := ui.NewMemo(func() bool { return !eq.Get().Enabled })
	save := func(next config.Equalizer) { e.save(settings.Peek().Data, next) }

	subline := func() string {
		cur := eq.Get()
		if !cur.Enabled {
			return i18n.T("Off · Sona plays the music as mastered")
		}
		curveName := presetName(custom, "")
		for _, p := range in.Presets {
			if p.ID == cur.Preset {
				curveName = presetName(p.ID, p.Name)
			}
		}
		return i18n.T("{curveName} · shapes everything Sona plays", "curveName", curveName)
	}
	kit.PageHeader(i18n.T("Equaliser"), subline, func() {
		on := ui.NewSignal(eq.Peek().Enabled)
		ui.Watch(func() bool { return eq.Get().Enabled }, func(v, _ bool) { on.Set(v) })
		name := func() string {
			if on.Get() {
				return i18n.T("On")
			}
			return i18n.T("Off")
		}
		ui.Row().Style(mygostyle.Gap(10), mygostyle.Align(mygostyle.Center)).Children(func() {
			kit.Switch(on, kit.SwitchOpts{A11yLabel: name}).OnChange(func() {
				next := eq.Peek()
				next.Enabled = on.Peek()
				save(next)
			})
			// The word is part of the switch's label: a click on it toggles too.
			// A plain row, not a button: the switch is the one control (and
			// the one Tab stop) assistive technology finds.
			word := ui.Row().Key("switch:word").Style(mygostyle.Cursor(mygostyle.CursorPointer))
			word.Children(func() { text(name, "body").Style(mygostyle.TextColor(theme.C("ink"))) })
			word.OnClick(func() {
				next := eq.Peek()
				next.Enabled = !next.Enabled
				save(next)
			})
		})
	})

	e.presets(eq, in, save)
	e.bands(eq, in, gains, room, dim, save)
}

// text is a single line of text in one of the theme's type styles; v is a
// string, or a function, signal or memo of one.
func text[V ui.StringValue](v V, style string) ui.Element {
	return theme.Text(v, style).Style(mygostyle.MinWidth(0))
}

// presets is the preset chips: the user's own curve first, then the built-in
// curves, wrapping over as many rows as the width needs. They are one radio
// group and one stop of Tab; the arrows choose in reading order, wrapping,
// and the focus goes with the choice. Choosing one saves it and turns the
// equaliser on. The chosen chip is filled with ink while the equaliser is
// on; off, it keeps the selected tone and an ink outline, so the fill always
// means "this is shaping the sound".
func (e *equalizer) presets(eq *ui.Memo[config.Equalizer], in services.EqualizerInfo, save func(config.Equalizer)) {
	type item struct{ id, name string }
	items := []item{{custom, presetName(custom, "")}}
	for _, p := range in.Presets {
		items = append(items, item{p.ID, presetName(p.ID, p.Name)})
	}
	sel := ui.NewSignal(eq.Peek().Preset)
	ui.Watch(func() string { return eq.Get().Preset }, func(v, _ string) { sel.Set(v) })
	// pick chooses a preset and turns the equaliser on; a chosen one that is
	// already on has nothing to save.
	pick := func(id string) {
		next := eq.Peek()
		if next.Preset == id && next.Enabled {
			return
		}
		next.Preset, next.Enabled = id, true
		save(next)
	}
	radius := theme.Current().Radius["md"]
	surface, muted, ink, ground := theme.C("surface"), theme.C("ink-muted"), theme.C("ink"), theme.C("ground")
	active, hover := theme.C("active"), theme.C("hover")
	ui.RadioGroup(func() {
		for i, it := range items {
			look := mygostyle.Dynamic(func() mygostyle.Attr {
				cur := eq.Get()
				on := it.id == cur.Preset
				switch {
				case on && cur.Enabled:
					return mygostyle.Of(mygostyle.Background(ink), mygostyle.TextColor(ground))
				case on:
					return mygostyle.Of(mygostyle.Background(active), mygostyle.TextColor(ink), mygostyle.BorderColor(ink))
				}
				return mygostyle.Of(mygostyle.Background(surface), mygostyle.TextColor(muted),
					mygostyle.Hover(mygostyle.Background(hover), mygostyle.TextColor(ink)))
			})
			r := ui.RadioBase(sel, it.id).Key(it.id).Style(mygostyle.Height(chipHeight), mygostyle.Padding(0, 12, 0, 12), mygostyle.Align(mygostyle.Center), mygostyle.Radius(radius), mygostyle.Cursor(mygostyle.CursorPointer), mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Transparent), look).Label(it.name)
			if i == 0 {
				r.Style(mygostyle.Margin(0, chipGap, 0, 0)) // your curve stands apart from the built-in ones
			}
			r.Children(func() {
				text(it.name, "body").Style(mygostyle.FontWeight(500), mygostyle.SingleLine(true))
			})
			r.OnChange(func() { pick(it.id) })
			r.OnClick(func() { pick(it.id) })
		}
	}).Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.Wrap(true), mygostyle.Gap(chipGap), mygostyle.Width(mygostyle.Fill), mygostyle.Margin(0, 0, 20, 0)).Label(i18n.T("Preset"))
}

// bands is the Bands panel: the preamp, a rule, then the ten band faders
// over their response curve with the dB scale to the right, and a note on
// the level change.
func (e *equalizer) bands(eq *ui.Memo[config.Equalizer], in services.EqualizerInfo, gains *ui.Memo[[]float64], room *ui.Memo[float64], dim *ui.Memo[bool], save func(config.Equalizer)) {
	tk := theme.Current()
	panel := ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(panelPadTop, panelPadX, panelPadBot, panelPadX), mygostyle.Radius(tk.Radius["lg"]), mygostyle.Background(theme.C("surface"))).Role(ui.RoleGroup).Label(i18n.T("Bands"))
	panel.Children(func() {
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(stageHeight)).Children(func() {
			e.fader(fader{
				id: "preamp", label: i18n.T("Preamp"), name: i18n.T("Preamp"),
				lo: in.MinPreamp, hi: in.MaxPreamp, width: preampW,
			}, func() float64 { return eq.Get().Preamp }, dim.Get, func(db float64) {
				next := eq.Peek()
				next.Preamp = db
				e.live(next)
			}, func(db float64) {
				next := eq.Peek()
				next.Preamp = db
				save(next)
			})
			ui.Box().Style(mygostyle.Width(1), mygostyle.Height(stageHeight), mygostyle.NoShrink(true), mygostyle.Margin(0, ruleGap, 0, ruleGap), mygostyle.Background(theme.C("line"))).Role(ui.RoleNone)

			// The curve's box is in the flow and the faders lie over it.
			ui.Column().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Height(stageHeight)).Children(func() {
				e.graphView(in.Frequencies, gains, in.MaxGain, dim)
				ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Top(0), mygostyle.Bottom(0)).Children(func() {
					for i, hz := range in.Frequencies {
						freq := formatHz(hz)
						e.fader(fader{
							id: freq, label: i18n.T("{freq} Hz", "freq", freq), name: freq,
							lo: in.MinGain, hi: in.MaxGain,
						}, func() float64 {
							if g := gains.Get(); i < len(g) {
								return g[i]
							}
							return 0
						}, dim.Get, func(db float64) {
							e.live(withBand(eq.Peek(), in.Presets, i, db))
						}, func(db float64) {
							save(withBand(eq.Peek(), in.Presets, i, db))
						})
					}
				})
			})
			e.scale(in.MaxGain, in.MinGain)
		})
		text(func() string {
			if r := room.Get(); r > 0 {
				return i18n.T("The level drops {drop} dB ahead of the bands, so the largest boost cannot clip. Preamp lowers it further.",
					"drop", i18n.FormatNumber(math.Round(r*10)/10))
			}
			return i18n.T("Cuts only: the level stays as it is. Preamp lowers it further.")
		}, "meta").Style(mygostyle.TextColor(theme.C("ink-muted")), mygostyle.Margin(noteGap, 0, 0, 0), mygostyle.Width(mygostyle.Fill))
	})
}

// scale is the dB labels at the rules' height, right of the bands, and the
// unit of the names under the faders.
func (e *equalizer) scale(top, bottom float64) {
	ui.Box().Style(mygostyle.Width(scaleW), mygostyle.Height(stageHeight), mygostyle.NoShrink(true)).Role(ui.RoleNone).Children(func() {
		travel := float32(faderLength - 2*thumbInset)
		for i, label := range []string{formatDb(top), i18n.T("0 dB"), formatDb(bottom)} {
			y := faderTop + thumbInset + travel*float32(i)/2 - lineHeight/2
			theme.Figures(label, "meta").Style(mygostyle.MinWidth(0), mygostyle.TextColor(theme.C("ink-faint")), mygostyle.SingleLine(true),
				mygostyle.Position(mygostyle.Absolute), mygostyle.Left(10), mygostyle.Right(0), mygostyle.Top(y)).Role(ui.RoleNone)
		}
		// translators: the unit of the frequencies under the equaliser's faders (hertz)
		text(i18n.T("Hz"), "meta").Style(mygostyle.TextColor(theme.C("ink-faint")), mygostyle.SingleLine(true), mygostyle.Position(mygostyle.Absolute), mygostyle.Left(10), mygostyle.Right(0), mygostyle.Bottom(0)).Role(ui.RoleNone)
	})
}

// fader describes one vertical fader.
type fader struct {
	id string
	// label names it for assistive technology ("947 Hz", "Preamp"); name is
	// shown under it ("947", "Preamp").
	label, name string
	lo, hi      float64
	// width fixes the column's width; 0 shares the row with its siblings.
	width float32
}

// fader is one vertical fader: its value above, the cap on a slim track
// filled from the 0 dB line (or from the top for a cut-only control), its
// name below. value is the band's gain as the curve has it (followed); dim
// says the equaliser is off (the fader is still editable, drawn quieter).
// change is called as the value moves, commit once when the pointer lets go
// (at once for a key).
func (e *equalizer) fader(f fader, value func() float64, dim func() bool, change, commit func(db float64)) {
	col := ui.Column().Key(f.id).Style(mygostyle.MinWidth(0), mygostyle.Align(mygostyle.Center), mygostyle.Gap(faderGap))
	if f.width > 0 {
		col.Style(mygostyle.Width(f.width), mygostyle.NoShrink(true))
	} else {
		col.Style(mygostyle.Grow(1), mygostyle.Basis(0))
	}
	col.Children(func() {
		ink, faint := theme.C("ink"), theme.C("ink-faint")
		theme.FiguresOf(func() string { return formatDb(value()) }, "meta").Style(mygostyle.MinWidth(0), mygostyle.SingleLine(true),
			mygostyle.Dynamic(func() mygostyle.Attr {
				if value() == 0 {
					return mygostyle.TextColor(faint)
				}
				return mygostyle.TextColor(ink)
			})).Role(ui.RoleNone)
		// The slider's own value: it follows the curve, and the user's moves
		// go to change and commit.
		v := ui.NewSignal(ui.Untrack(value))
		ui.Watch(value, func(db, _ float64) { v.Set(db) })
		// Dim is an option of the slider's make: it is made anew as the
		// equaliser turns on or off.
		ui.DynamicOn(dim, func(off bool) {
			opts := kit.OriginSliderOpts{
				SliderOpts: kit.SliderOpts{
					A11yLabel: f.label, Step: 0.5, Vertical: true, Range: theme.C("ink-muted"),
					ValueText: func() string { return i18n.T("{db} dB", "db", formatDb(v.Get())) },
				},
				Origin: 0, Length: faderLength, Cap: true,
			}
			if off {
				opts.Dim = 0.55
			}
			sl := kit.OriginSlider(v, f.lo, f.hi, opts)
			sl.OnChange(func() { change(v.Peek()) })
			kit.SliderCommitted(sl, func() { commit(v.Peek()) })
		})
		theme.Figures(f.name, "meta").Style(mygostyle.MinWidth(0), mygostyle.TextColor(theme.C("ink-muted")), mygostyle.SingleLine(true)).Role(ui.RoleNone)
	})
}

// The curve's points: 160 frequencies on a log scale and where each falls
// on the axis, fixed.
var (
	graphFreqs = logFrequencies(160)
	graphX     = func() []float32 {
		x := make([]float32, len(graphFreqs))
		for i, f := range graphFreqs {
			x[i] = float32(logPosition(f))
		}
		return x
	}()
)

// graphCache keeps the curve of the last gains: it is computed again only
// when they change. The paths are kept to be refilled, not reallocated.
type graphCache struct {
	freqs, gains []float64
	rng          float64
	// y is the curve's height at each point, -1 (bottom) to 1 (top).
	y           []float32
	curve, area ui.Path
}

func (g *graphCache) of(freqs, gains []float64, rng float64) []float32 {
	if g.y != nil && g.rng == rng && slices.Equal(g.freqs, freqs) && slices.Equal(g.gains, gains) {
		return g.y
	}
	db := response(freqs, gains, graphFreqs)
	y := make([]float32, len(db))
	for i, d := range db {
		y[i] = float32(max(-rng, min(rng, d)) / rng)
	}
	g.freqs, g.gains, g.rng, g.y = slices.Clone(freqs), slices.Clone(gains), rng, y
	return y
}

// graphView is ResponseGraph: the box behind the faders' travel, with the
// rules at +rng, 0 and −rng dB and the curve the filters draw (without the
// level change ahead of them) on a log frequency axis. The box is as wide as
// the ten faders and as tall as one fader, so its top and bottom rule are the
// fader's ends and the curve passes through the thumbs. It is decoration:
// assistive technology has the faders.
func (e *equalizer) graphView(freqs []float64, gains *ui.Memo[[]float64], rng float64, dim *ui.Memo[bool]) {
	ys := ui.NewMemoFunc(func() []float32 { return e.graph.of(freqs, gains.Get(), rng) }, nil)
	g := &e.graph
	line, ink, faint := theme.C("line"), theme.C("ink"), theme.C("ink-faint")
	box := ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(faderLength), mygostyle.Margin(faderTop, 0, 0, 0), mygostyle.NoShrink(true)).Role(ui.RoleNone)
	// Off and on cross-fade over 150 ms (unless motion is reduced).
	target := func() float32 {
		if dim.Get() {
			return 1
		}
		return 0
	}
	var off func() float32
	if theme.ReducedMotion() {
		off = ui.NewMemo(target).Get
	} else {
		off = ui.AnimateTo(target, ui.Animation{Duration: 150 * time.Millisecond}).Get
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		ys, off := ys.Peek(), ui.Untrack(off)
		fillAlpha := 0.07 - 0.04*off
		y0, h := r.Y+thumbInset, r.H-2*thumbInset
		mid := y0 + h/2
		p.Line(r.X, y0, r.X+r.W, y0, 1, line)
		p.Line(r.X, y0+h, r.X+r.W, y0+h, 1, line)
		p.Line(r.X, mid, r.X+r.W, mid, 1, faint.Alpha(0.5))
		g.curve.Reset()
		g.area.Reset()
		for i, x := range graphX {
			px, py := r.X+x*r.W, mid-ys[i]*h/2
			if i == 0 {
				g.curve.MoveTo(px, py)
				g.area.MoveTo(px, py)
			} else {
				g.curve.LineTo(px, py)
				g.area.LineTo(px, py)
			}
		}
		g.area.LineTo(r.X+r.W, mid).LineTo(r.X, mid).Close()
		p.FillPath(&g.area, ink.Alpha(fillAlpha))
		p.StrokePath(&g.curve, 2, faint)
		p.StrokePath(&g.curve, 2, ink.Alpha(1-off))
	})
	ui.Effect(func() {
		ys.Get()
		off()
		box.Repaint()
	})
}

// skeleton is the page while it loads, at its real sizes: the chips as bars
// of an average chip's width, and the panel with its rules.
func (e *equalizer) skeleton() {
	tk := theme.Current()
	ui.Column().Style(mygostyle.Width(mygostyle.Fill)).Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Gap(chipGap), mygostyle.Margin(0, 0, 20, 0)).Children(func() {
			for i := range 16 {
				ui.Box().Key(string(rune('a'+i))).Style(mygostyle.Width(88), mygostyle.Height(chipHeight), mygostyle.NoShrink(true), mygostyle.Radius(tk.Radius["md"]), mygostyle.Background(theme.C("surface")))
			}
		})
		panel := ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(panelH), mygostyle.Radius(tk.Radius["lg"]), mygostyle.Background(theme.C("surface")))
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			y0 := r.Y + panelPadTop + faderTop + thumbInset
			h := float32(faderLength - 2*thumbInset)
			left, right := r.X+panelPadX+preampW+2*ruleGap+1, r.X+r.W-panelPadX-scaleW
			for i := range 3 {
				y := y0 + h*float32(i)/2
				p.Line(left, y, right, y, 1, theme.C("line"))
			}
			p.Fill(ui.Rect{X: left - ruleGap - 1, Y: r.Y + panelPadTop, W: 1, H: stageHeight}, theme.C("line"), 0)
		})
	})
}

// unavailable is the panel where the faders would be on a platform whose
// playback has no equaliser: it takes the panel's place and size, and says
// so, with the way to the sound settings that do exist.
func (e *equalizer) unavailable() {
	tk := theme.Current()
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(panelH), mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.Center), mygostyle.Gap(8), mygostyle.Padding(0, 24), mygostyle.Radius(tk.Radius["lg"]), mygostyle.Background(theme.C("surface"))).Children(func() {
		ui.Icon(theme.Icon("sliders-vertical")).Style(mygostyle.FontSize(24), mygostyle.TextColor(theme.C("ink-faint")), mygostyle.Margin(0, 0, 4, 0))
		text(i18n.T("Playback here has no equaliser, so there is nothing to adjust."), "body").
			Style(mygostyle.TextColor(theme.C("ink")), mygostyle.TextAlign(mygostyle.Center), mygostyle.MaxWidth(480))
		text(i18n.T("The other sound settings are in Settings, under Playback."), "secondary").
			Style(mygostyle.TextColor(theme.C("ink-muted")), mygostyle.TextAlign(mygostyle.Center), mygostyle.MaxWidth(480))
	})
}
