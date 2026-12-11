// Command uigallery shows every component of the native UI's kit in the
// look of the theme, light and dark, with knobs to try each one: the place
// to build and review a component without the app around it.
//
//	devenv shell -- gallery                 # watches the sources (cmd/devloop)
//	go run -tags dev,sqlite_fts5 ./cmd/uigallery
//
// Under cmd/devloop (the gallery script) a save restarts it on the section
// it was on, in the same mode and window, and edits to design tokens show
// without a restart.
//
// A kit component adds its section in a file of its own, cmd/uigallery/<area>.go:
//
//	func init() {
//		register(section{name: "Tabs", build: func(g *gallery) { … }})
//	}
//
// Sections list in the sidebar by name. g carries the mode (dark) and the
// artwork loader (art) that serves a generated cover for any src.
package main

import (
	"fmt"
	"log"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/devstate"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// section is a page of the gallery: the components of one kit area.
type section struct {
	name  string
	build func(g *gallery)
}

var sections []section

// register adds a section; call it from an init in the area's file.
func register(s section) {
	if s.name == "" || s.build == nil {
		panic("uigallery: a section needs a name and a build func")
	}
	if slices.ContainsFunc(sections, func(o section) bool { return o.name == s.name }) {
		panic("uigallery: two sections named " + s.name)
	}
	sections = append(sections, s)
}

// gallery is the state sections build against. Its knobs are signals, so a
// section's content follows them without the window being made again.
type gallery struct {
	// dark is the mode the toolbar's switch chose; the theme follows it.
	dark *ui.Signal[bool]
	// scale is the window's zoom.
	scale *ui.Signal[float64]
	// selected is the name of the section shown.
	selected *ui.Signal[string]
	// art serves a generated cover for any src.
	art *kit.ArtLoader

	win *mygo.Window
	log *slog.Logger
	// darkFlag mirrors dark for devstate, which keeps a plain bool.
	darkFlag bool
	scrolls  map[string]*ui.ScrollState
	once     sync.Once
}

// newGallery is the gallery on the first section.
func newGallery(log *slog.Logger, first string, dark bool) *gallery {
	return &gallery{
		dark:     ui.NewSignal(dark),
		scale:    ui.NewSignal(1.0),
		selected: ui.NewSignal(first),
		log:      log,
		scrolls:  map[string]*ui.ScrollState{},
	}
}

func main() {
	slices.SortFunc(sections, func(a, b section) int { return strings.Compare(a.name, b.name) })
	g := newGallery(slog.New(slog.NewTextHandler(os.Stderr, nil)), sections[0].name, false)
	mygo.App.SetName("Sona UI Gallery")
	mygo.App.WhenReady(g.open)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// open makes the window; it runs on the main thread once MyGo is ready.
func (g *gallery) open() {
	if err := theme.RegisterFonts(); err != nil {
		g.log.Error("interface font", "err", err)
	}
	g.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "Sona UI Gallery", Width: 1100, Height: 800, MinWidth: 760, MinHeight: 520,
		Content: ui.View(g.view),
	})
	g.art = kit.NewArtLoaderFrom(coverSource{}, g.win.Update)
	g.dev()
}

// dev is what a development build does with the window: land where the last
// run was, and reload the tokens as their file changes (devstate).
func (g *gallery) dev() {
	devstate.SetName("uigallery") // its own restore file, not the app's
	devstate.SetLocation(func() string { return "/" + g.selected.Peek() })
	devstate.Flag("gallery.dark", &g.darkFlag)
	devstate.Live(g.win.Update, g.log)
	if st, ok := devstate.Load(); ok {
		if w := st.Window; w != nil && w.Width > 0 && w.Height > 0 {
			g.win.SetBounds(mygo.Rectangle{X: w.X, Y: w.Y, Width: w.Width, Height: w.Height})
		}
		if name := strings.TrimPrefix(st.Route, "/"); slices.ContainsFunc(sections, func(s section) bool { return s.name == name }) {
			g.selected.Set(name)
		}
		devstate.Restore(st)
		g.dark.Set(g.darkFlag)
	}
	save := func() {
		if g.win.IsDestroyed() {
			return
		}
		if b := g.win.Bounds(); b.Width > 0 && b.Height > 0 {
			devstate.Save("/"+g.selected.Peek(), &devstate.Window{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height})
		}
	}
	g.win.OnClose(func(*mygo.CloseEvent) { save() })
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { save() })
}

// view is the window: the toolbar over the sidebar and the section. It
// runs once; the mode, the zoom, the look and the section are followed.
func (g *gallery) view() {
	c := ui.Current()
	ui.Watch(g.dark.Get, func(dark, _ bool) {
		g.darkFlag = dark
		if dark {
			theme.SetMode(theme.ModeDark)
		} else {
			theme.SetMode(theme.ModeLight)
		}
	})
	ui.Watch(g.scale.Get, func(z, _ float64) { c.SetZoom(float32(z)) })
	theme.Apply()

	// Colours and type are read as the elements are made: a look that
	// changes (the mode, reloaded tokens) makes the shell anew, and the
	// knobs, being signals made outside it, stay.
	ui.DynamicOn(theme.CurrentLook, func(theme.Look) {
		root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.C("ground")))
		root.Draw(func(*ui.Painter, ui.Rect) {
			g.once.Do(func() { g.log.Info("startup: first paint") })
		})
		root.Children(func() {
			g.toolbar()
			ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(theme.C("line")))
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
				g.sidebar()
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(theme.C("line")))
				g.content()
			})
		})
	})
}

// toolbar holds the knobs of the gallery itself: the mode and the scale.
func (g *gallery) toolbar() {
	ui.Row().Style(s.Height(52), s.Width(s.Fill), s.Background(theme.C("surface")), s.Padding(0, 16), s.Gap(20), s.Align(s.Center)).Children(func() {
		text("Sona UI Gallery", "heading").Style(s.TextColor(theme.C("ink")))
		ui.Box().Style(s.Grow(1), s.Height(1))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			text("Dark", "label").Style(s.TextColor(theme.C("ink-muted")))
			ui.Switch(g.dark, "Dark mode")
		})
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			theme.Text(func() string { return fmt.Sprintf("Scale %d%%", int(g.scale.Get()*100+0.5)) }, "label").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.Width(88))
			ui.StepSlider(g.scale, 0.5, 2, 0.25).Label("Scale").Style(s.Width(160))
		})
	})
}

// sidebar lists the sections, scrolling when they don't fit (a short window,
// or a larger scale).
func (g *gallery) sidebar() {
	ui.ScrollView().Style(s.Width(theme.Current().Metric["sidebar"]), s.Height(s.Fill), s.MinHeight(0), s.Background(theme.C("surface"))).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(2)).Role(ui.RoleGroup).Label("Sections").Children(func() {
			for _, sec := range sections {
				name := sec.name
				kit.Button(name, kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Pressed: func() bool { return g.selected.Get() == name }}).
					Key("section:"+name).
					Style(s.Width(s.Fill), s.Justify(s.Start)).
					OnClick(func() { g.selected.Set(name) })
			}
		})
	})
}

// content builds the selected section in a scroll container of its own
// (each keeps its place).
func (g *gallery) content() {
	ui.DynamicOn(g.selected.Get, func(name string) {
		i := slices.IndexFunc(sections, func(s section) bool { return s.name == name })
		if i < 0 {
			i = 0
		}
		sec := sections[i]
		pos := g.scrolls[sec.name]
		if pos == nil {
			pos = ui.NewScrollState()
			g.scrolls[sec.name] = pos
		}
		devstate.Scroll(pos)
		ui.ScrollView().TrackScroll(pos).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.MinWidth(0)).Children(func() {
			ui.Column().Style(s.Padding(28, 32, 48), s.Gap(8)).Children(func() {
				text(sec.name, "title").Style(s.TextColor(theme.C("ink")))
				sec.build(g)
			})
		})
	})
}
