package main

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// artKnobs is the Artwork playground's state.
var artKnobs = struct {
	seed, size, delay, radius *ui.Signal[float64]
	aspect                    *ui.Signal[int] // 0 is 1:1, 1 is 16:9
	round, edge, fail         *ui.Signal[bool]
	placeholder               *ui.Signal[string]
	nonce                     *ui.Signal[int]
}{
	seed: ui.NewSignal(3.0), size: ui.NewSignal(160.0), delay: ui.NewSignal(600.0), radius: ui.NewSignal(0.0),
	aspect: ui.NewSignal(0), round: ui.NewSignal(false), edge: ui.NewSignal(true), fail: ui.NewSignal(false),
	placeholder: ui.NewSignal("music"), nonce: ui.NewSignal(0),
}

func init() {
	register(section{name: "Artwork", build: artwork})
}

func artwork(g *gallery) {
	k := &artKnobs
	note("kit.Artwork shows a cover at an exact size: a placeholder while it loads (and if it fails), the decoded picture once it is ready. Covers here are generated.")

	heading("Playground")
	panel(func() {
		knob("Cover", func() {
			ui.StepSlider(k.seed, 0, 40, 1).Label("Cover").Style(s.Width(240))
		})
		knob("Size", func() {
			ui.StepSlider(k.size, 24, 320, 8).Label("Size").Style(s.Width(240))
		})
		knob("Radius", func() {
			ui.StepSlider(k.radius, 0, 40, 2).Label("Radius").Style(s.Width(240))
		})
		knob("Delay (ms)", func() {
			ui.StepSlider(k.delay, 0, 3000, 100).Label("Delay").Style(s.Width(240))
		})
		knob("Aspect", func() {
			ui.Segmented(k.aspect, "1:1", "16:9").Label("Aspect")
		})
		knob("Placeholder", func() {
			ui.Select(k.placeholder, []string{"music", "user", "disc-3", "play"}).Label("Placeholder glyph").Style(s.Width(160))
		})
		knob("Options", func() {
			ui.Checkbox(k.round, "Round")
			ui.Checkbox(k.edge, "Edge")
			ui.Checkbox(k.fail, "Fails")
		})
		aspect := func() float64 {
			if k.aspect.Get() == 1 {
				return 16.0 / 9
			}
			return 0
		}
		ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
			kit.Button("Load again", kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "shuffle"}).Key("reload").OnClick(func() {
				k.nonce.Update(func(n int) int { return n + 1 }) // a src of its own: the loader asks again, the placeholder shows for the delay
			})
			theme.Text(func() string {
				size := k.size.Get()
				return fmt.Sprintf("%.0f×%.0f DIPs", size, size/maxf(aspect(), 1))
			}, "meta").Style(s.TextColor(theme.C("ink-faint")))
		})
		// The cover is made again with its knobs: an Artwork reads its
		// src, size and options as it is made.
		ui.Dynamic(func() {
			src := coverURL(int(k.seed.Get()), time.Duration(k.delay.Get())*time.Millisecond, k.fail.Get(), k.nonce.Get())
			kit.Artwork(g.art, src, float32(k.size.Get()), kit.ArtOpts{
				Radius: float32(k.radius.Get()), Round: k.round.Get(), Edge: k.edge.Get(), Placeholder: k.placeholder.Get(), Aspect: float32(aspect()), A11yLabel: "Playground cover",
			})
		})
	})

	heading("States")
	note("Failed covers are asked for again after 5 s and 30 s, then the placeholder stays.")
	ui.Row().Style(s.Gap(24), s.Wrap(true)).Children(func() {
		labelled("Placeholder (no src)", func() { kit.Artwork(g.art, "", 120, kit.ArtOpts{}) })
		labelled("Loaded", func() { kit.Artwork(g.art, coverURL(1, 0, false, 0), 120, kit.ArtOpts{}) })
		labelled("Loaded, edge", func() { kit.Artwork(g.art, coverURL(2, 0, false, 0), 120, kit.ArtOpts{Edge: true}) })
		labelled("Failed", func() { kit.Artwork(g.art, coverURL(3, 0, true, 0), 120, kit.ArtOpts{}) })
		labelled("Round", func() { kit.Artwork(g.art, coverURL(4, 0, false, 0), 120, kit.ArtOpts{Round: true, Edge: true}) })
		labelled("Round placeholder", func() { kit.Artwork(g.art, "", 120, kit.ArtOpts{Round: true}) })
		labelled("16:9", func() { kit.Artwork(g.art, coverURL(5, 0, false, 0), 213, kit.ArtOpts{Aspect: 16.0 / 9}) })
	})

	heading("Sizes")
	ui.Row().Style(s.Gap(16), s.Align(s.End), s.Wrap(true)).Children(func() {
		for i, size := range []float32{24, 32, 40, 56, 80, 120, 176, 240} {
			labelled(fmt.Sprintf("%.0f", size), func() { kit.Artwork(g.art, coverURL(10+i, 0, false, 0), size, kit.ArtOpts{Edge: true}) })
		}
	})
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
