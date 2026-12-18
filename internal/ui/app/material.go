package app

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// glassSamples are what macOS's window material shows behind the sidebar
// with no tint, by the app's appearance (light, then dark): Liquid Glass and
// the sidebar material, active and inactive, over black, white, grey, red,
// orange, yellow, green, cyan, blue, purple and magenta desktops, measured
// on Apple silicon with macOS 27.2 (#317). Only the worst are kept: a sample
// no worse in every channel than another (lighter for dark text, darker for
// light text) is left out.
var glassSamples = [2][]s.Color{
	{
		s.RGB(124, 124, 255), s.RGB(136, 255, 98), s.RGB(215, 123, 255), s.RGB(255, 255, 85),
		s.RGB(247, 247, 89), s.RGB(133, 133, 133), s.RGB(255, 136, 121), s.RGB(255, 183, 104),
	},
	{
		s.RGB(62, 158, 33), s.RGB(132, 132, 27), s.RGB(144, 34, 255), s.RGB(202, 108, 33),
		s.RGB(252, 57, 39), s.RGB(56, 147, 148), s.RGB(239, 51, 252), s.RGB(122, 122, 122),
	},
}

// micaSamples are what Windows 11's Mica shows with no tint, light and dark,
// over the same desktops, measured on Windows 11 build 26200: Mica tints its
// light or dark base with the wallpaper's colour in an active window and is
// the plain base (243 or 32 grey) in an inactive one, which the first sample
// of each is. None is no worse than another in every channel, so all are
// kept.
var micaSamples = [2][]s.Color{
	{
		s.RGB(243, 243, 243), s.RGB(249, 240, 240), s.RGB(249, 242, 234), s.RGB(249, 249, 194),
		s.RGB(234, 249, 234), s.RGB(229, 249, 249), s.RGB(242, 242, 249), s.RGB(245, 241, 249),
		s.RGB(249, 239, 249),
	},
	{
		s.RGB(32, 32, 32), s.RGB(47, 26, 26), s.RGB(36, 31, 26), s.RGB(33, 33, 26),
		s.RGB(26, 36, 26), s.RGB(26, 35, 35), s.RGB(26, 26, 77), s.RGB(38, 26, 50),
		s.RGB(41, 26, 41),
	},
}

// materialSamples are the samples of material m: Mica's on Windows, the
// glass ones for macOS's materials.
func materialSamples(m mygo.Vibrancy) [2][]s.Color {
	if m == mygo.VibrancyMica {
		return micaSamples
	}
	return glassSamples
}

// tintSteps is how finely sidebarTint searches: in steps of 5%.
const tintSteps = 20

// sidebarTint is the opacity of the surface tone the sidebar lays over the
// window's material m: the least, in steps of 5%, at which the sidebar's
// text (ink, ink-muted, ink-faint) keeps theme.TextFloor over every sample
// of the material; 1 where only a solid sidebar does.
func sidebarTint(tk *theme.Tokens, m mygo.Vibrancy) float32 {
	samples := materialSamples(m)[0]
	if tk.Dark {
		samples = materialSamples(m)[1]
	}
	surface := tk.Color["surface"]
	for i := range tintSteps {
		tint := float32(i) / tintSteps
		if tintHolds(tk, surface.Alpha(tint), samples) {
			return tint
		}
	}
	return 1
}

func tintHolds(tk *theme.Tokens, tinted s.Color, samples []s.Color) bool {
	for _, m := range samples {
		bg := tinted.Over(m)
		for _, ink := range [...]string{"ink", "ink-muted", "ink-faint"} {
			if theme.Contrast(tk.Color[ink].Over(bg), bg) < theme.TextFloor {
				return false
			}
		}
	}
	return true
}

// tintFor is the sidebar's tint for the tokens on screen over the window's
// material, worked out again only when they or the material change (a theme,
// a mode).
func (a *App) tintFor(tk *theme.Tokens) float32 {
	if tk != a.tintTokens || a.material != a.tintMaterial {
		a.tintTokens, a.tintMaterial, a.tint = tk, a.material, sidebarTint(tk, a.material)
	}
	return a.tint
}

// followMaterial keeps the main window's material off while Reduce effects
// or the desktop's Reduce Transparency asks for solid surfaces, or the
// theme's text would need a solid sidebar over it, and on otherwise. (The
// sidebar's tint over the material is the window's view of the same, which
// shellState.tint follows: 1 for a solid sidebar, only where the window has a
// material and shows it, c.Vibrancy.)
func (a *App) followMaterial(c *ui.Context) {
	ui.Watch(func() bool {
		theme.CurrentLook()
		reduced := c.Preferences().ReduceTransparency
		return reduced || theme.ReduceEffects() || a.material == mygo.VibrancyNone || a.tintFor(theme.Current()) >= 1
	}, func(solid, _ bool) {
		want := a.material
		if solid {
			want = mygo.VibrancyNone
		}
		if want == a.materialSet {
			return
		}
		a.materialSet = want
		a.mu.Lock()
		win := a.win
		a.mu.Unlock()
		if win != nil {
			win.SetVibrancy(want)
		}
	})
}

// followAppearance has the system draw what it draws of the windows (the
// material, the window buttons) light or dark as Sona draws: the app's
// appearance is the polarity a theme or the mode setting fixes, else the
// desktop's. Only where the window has a material (macOS, Windows 11).
func (a *App) followAppearance() {
	if a.material == mygo.VibrancyNone {
		return
	}
	src := mygo.ThemeSystem
	if dark, fixed := theme.Fixed(); fixed {
		src = mygo.ThemeLight
		if dark {
			src = mygo.ThemeDark
		}
	}
	if src != a.appearance {
		a.appearance = src
		mygo.Theme.SetSource(src)
	}
}
