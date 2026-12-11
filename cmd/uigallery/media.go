package main

import (
	"context"
	"os"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/lyrics"
	"github.com/coredev-uk/sona-go/internal/playback/video"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/media"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// galleryFile is the motion policy of the sections that play. Motion needs a
// decoder and a file: SONA_GALLERY_MOTION names an MP4 (a generated clip:
// gst-launch-1.0 videotestsrc num-buffers=90 pattern=smpte ! x264enc ! mp4mux
// ! filesink location=clip.mp4); without it covers show their stills, as where
// motion is off.
type galleryFile string

func (f galleryFile) Local(context.Context, string, int, string) (string, error) {
	return string(f), nil
}

var (
	galleryOnce   sync.Once
	galleryPolicy *kit.MotionPolicy
	galleryFeed   *kit.VideoFeed
)

// galleryPost runs a func on the window's main thread and redraws it. The
// gallery's test has no window and nothing to run it: it drops the func.
func galleryPost(g *gallery) store.Poster {
	return func(fn func()) {
		if g.win != nil {
			g.win.Update(fn)
		}
	}
}

// galleryMedia is the motion policy and the music video feed (one grey-ramp
// picture) of the sections that play.
func galleryMedia(g *gallery) (*kit.MotionPolicy, *kit.VideoFeed) {
	galleryOnce.Do(func() {
		var files media.MotionFiles
		if f := os.Getenv("SONA_GALLERY_MOTION"); f != "" {
			files = galleryFile(f)
		}
		galleryPolicy = kit.NewMotionPolicy(nil, galleryPost(g), kit.MotionOptions{Files: files, Art: g.art})
		surface := video.NewSurface()
		w, h := 160, 90
		pic := make([]byte, media.I420Len(w, h))
		for y := range h {
			for x := range w {
				pic[y*w+x] = byte(40 + 180*x/w)
			}
		}
		for i := w * h; i < len(pic); i++ {
			pic[i] = 128
		}
		surface.Show(w, h, 0, pic)
		galleryFeed = kit.NewVideoFeed(surface, galleryPost(g))
		galleryFeed.Start()
	})
	return galleryPolicy, galleryFeed
}

func init() {
	register(section{name: "Media / MotionCover, TileMotion", build: func(g *gallery) {
		p, _ := galleryMedia(g)
		ui.Row().Style(style.Gap(16)).Children(func() {
			kit.MotionCover(p, g.art, "/art/gallery-1/300x300.jpg", "/motion/gallery-1/720.mp4", 120, kit.MotionOpts{}).Key("square")
			kit.MotionCover(p, g.art, "/art/gallery-1/300x300.jpg", "/motion/gallery-1/720.mp4", 120, kit.MotionOpts{Round: true}).Key("round")
			// A tile whose motion plays while it is hovered or focused, after 400 ms.
			hover := ui.NewSignal(false)
			tile := ui.Box().Key("tile").Style(style.Width(120), style.Height(120)).OnHover(hover.Set)
			tile.Children(func() {
				kit.Artwork(g.art, "/art/gallery-1/300x300.jpg", 120, kit.ArtOpts{Edge: true})
				kit.TileMotion(p, "/motion/gallery-1/720.mp4", 120, kit.TileMotionOpts{Hot: func() bool { return hover.Get() || tile.FocusWithin() }})
			})
		})
	}})

	register(section{name: "Media / VideoSurface, FluidArtwork", build: func(g *gallery) {
		_, feed := galleryMedia(g)
		ui.Row().Style(style.Gap(16)).Children(func() {
			ui.Box().Key("surface").Style(style.Width(240), style.Height(135), style.Background(theme.C("surface"))).Children(func() {
				kit.VideoSurface(feed, kit.VideoOpts{A11yLabel: "Music video"})
			})
			ui.Box().Key("fluid").Style(style.Width(160)).Children(func() {
				kit.FluidArtwork(g.art, "/art/gallery-1/300x300.jpg", 160, kit.ArtOpts{Aspect: 16.0 / 9, Edge: true})
			})
			ui.Box().Key("round").Style(style.Width(100)).Children(func() {
				kit.FluidArtwork(g.art, "/art/gallery-1/300x300.jpg", 100, kit.ArtOpts{Round: true})
			})
		})
	}})

	register(section{name: "Media / PersonAvatar and Avatar", build: func(g *gallery) {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			for i, n := range []string{"Thom Yorke", "Nigel Godrich", "The Bad Plus", "米津玄師", "Madonna", "50 Cent", "$$$", ""} {
				kit.PersonAvatar(g.art, n, "", 40).Key(i)
			}
			kit.PersonAvatar(g.art, "Thom Yorke", "/art/gallery-1/300x300.jpg", 40).Key("pic")
		})
		ui.Row().Key("avatars").Style(style.Gap(16), style.Align(style.Center), style.Margin(16, 0, 0, 0)).Children(func() {
			kit.Avatar(g.art, kit.AvatarOpts{Fallback: "AB", Size: kit.AvatarSmall}).Key("sm")
			kit.Avatar(g.art, kit.AvatarOpts{Fallback: "AB", Badge: true}).Key("md")
			kit.Avatar(g.art, kit.AvatarOpts{Fallback: "AB", Badge: true, Size: kit.AvatarLarge}).Key("lg")
			kit.AvatarGroup(g.art, []kit.AvatarOpts{{Fallback: "A"}, {Fallback: "B"}, {Fallback: "C"}}, 4).Key("group")
			kit.SonaMark(0).Key("mark")
		})
	}})

	register(section{name: "Media / Backdrop", build: func(g *gallery) {
		ui.Row().Style(style.Gap(16)).Children(func() {
			for i, tone := range []kit.BackdropTone{kit.ToneSurface, kit.ToneGround} {
				kit.Backdrop(g.art, kit.BackdropOpts{Src: "/art/gallery-1/backdrop.jpg", Color: "#c2553a", Tone: tone}, func() {
					ui.Text("Title over a backdrop").Style(style.FontSize(16), style.FontWeight(600), style.TextColor(theme.C("ink")))
					ui.Text("Text keeps 4.5:1 over any cover").Style(style.TextColor(theme.C("ink-muted")))
				}).Key(i).Style(style.Width(260), style.Height(96), style.Padding(12))
			}
		})
	}})

	register(section{name: "Media / Equaliser, SonaMark, GradientText", build: func(g *gallery) {
		ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
			kit.EqualiserBars(true, nil).Key("playing")
			kit.EqualiserBars(false, nil).Key("paused")
		})
		for i, p := range []float32{0, 0.3, 0.6, 1} {
			kit.GradientText("A word being sung", kit.GradientOpts{
				Size: 28, Weight: 700, Base: theme.C("ink-muted"), Fill: theme.C("amber-ink"), Progress: p,
			}).Key(i)
		}
		words := []lyrics.Word{{Begin: 0, End: time.Second, Text: "Held "}, {Begin: time.Second, End: 3 * time.Second, Text: "note"}}
		sw := kit.NewSweepText(words, "", 28, 700, 36, 300)
		base, fill := theme.C("ink-muted"), theme.C("amber-ink")
		ui.Box().Key("sweep").Style(style.Width(sw.Width()), style.Height(sw.Height())).Draw(func(p *ui.Painter, r ui.Rect) {
			t := time.Duration(p.Now().UnixNano()) % (4 * time.Second)
			clock := kit.SweepClock{T: t, Sung: 1}
			if sw.Paint(p, r.X, r.Y, base, fill, clock, false) {
				p.RepaintNext()
			}
		})
	}})
}
