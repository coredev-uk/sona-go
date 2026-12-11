package player

import (
	"bytes"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// Now Playing's wash and Full-Screen Lyrics' follow the music: the levels of
// what is heard are read where they paint and the view is not built for
// them. Now Playing, which has no drift, shows the music in its picture; what
// a wash does with nothing to follow is the kit's test (media_backdrop_beat_test.go).
func TestTheWashFollowsTheMusicInBothViews(t *testing.T) {
	for _, screen := range []string{"pane", "room"} {
		t.Run(screen, func(t *testing.T) {
			_, stop := kit.ProbeFrames(true)
			t.Cleanup(stop)
			var (
				heard = kit.HeardUnknown
				lv    levels.Levels
				asked int
			)
			r := newNPRigWith(t, nil)
			pol := kit.NewMotionPolicy(nil, r.h.Main.Post, kit.MotionOptions{Levels: func(time.Time) (levels.Levels, kit.Heard) {
				asked++
				return lv, heard
			}})
			t.Cleanup(pol.Close)
			r.h.Env.Motion = pol
			loader := kit.NewArtLoaderFrom(backdropArt{}, r.h.Main.Post)
			t.Cleanup(loader.Close)
			r.h.Env.Art = loader
			r.lyr.set(services.Lyrics{Timing: "Line", Lines: timedLines(30, false)}, nil)
			r.play(5000, func(s *services.PlaybackState) { s.Current.Backdrop = "/art/k1/backdrop.jpg" })
			if screen == "room" {
				r.p.ui.openRoom()
			} else {
				r.open("")
			}
			r.tt.Until("the lyrics", r.tt.Shows("Line 1 sung words"))
			r.tt.Until("the backdrop to load", func() bool { return loader.Pending() == 0 })
			r.settle()
			r.advance(300 * time.Millisecond)
			r.advance(300 * time.Millisecond)

			// frames paints d of frames without building the view.
			frames := func(d time.Duration) {
				for at := time.Duration(0); at < d; at += time.Second / 60 {
					// Music is never still: the levels move in every frame, as the
					// wash's envelope keeps asking for frames while they do.
					lv = levels.Levels{1 - lv[0], 1 - lv[1], 1 - lv[2]}
					pol.HeardChanged()
					r.h.Main.Drain()
					r.h.Clock.Advance(time.Second / 60)
					r.tt.Advance(time.Second / 60)
				}
			}
			heard, lv = kit.HeardLevels, levels.Levels{1, 1, 1}
			pol.HeardChanged() // the shell does this as the playback state changes
			r.h.Main.Drain()
			r.advance(time.Second / 60) // the view is built as the music starts
			before := append([]byte(nil), r.tt.Image().Pix...)
			made := r.tt.Stats().Made
			asked = 0
			frames(time.Second)
			if asked < 50 {
				t.Errorf("the wash read the levels %d times in a second of following them, want a read a frame", asked)
			}
			if built := r.tt.Stats().Made - made; built != 0 {
				t.Errorf("following the music made %d nodes of the view", built)
			}
			if screen == "pane" && bytes.Equal(r.tt.Image().Pix, before) {
				t.Error("Now Playing's wash stands as it was while the music plays")
			}
		})
	}
}
