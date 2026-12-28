package player

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The seek bar is the bar's whole top edge. The right group (sleep timer,
// lyrics, queue, mute, volume) is built after it so that Tab goes on from
// Seek to it, and the group's box runs the bar's whole height, so it covers
// the top edge too: where the group was above the bar in the hit order, the
// pointer over the right of the edge reached the group's box, not the
// slider, and pressing there did nothing (no hover, no seek). The edge takes
// the pointer from end to end, above the group's controls too.
func TestTheSeekBarTakesThePointerAlongTheWholeTopEdge(t *testing.T) {
	r := newRig(t, true)
	r.seed() // 30 s into 3 min
	seek, ok := r.tt.AccessByRole(ui.RoleSlider, "Seek")
	if !ok {
		t.Fatal("no seek slider")
	}
	edge := seek.Bounds

	type probe struct {
		what string
		x    float32
	}
	probes := []probe{
		{"the left quarter", edge.X + edge.W/4},
		{"the middle", edge.X + edge.W/2},
	}
	// Above each control of the right group, left to right, then the edge's end.
	for _, name := range []string{"Sleep timer", "Lyrics", "Queue", "Mute", "Volume"} {
		c, ok := r.tt.Find(name)
		if !ok {
			t.Fatalf("no %q in the bar: %q", name, r.tt.Texts())
		}
		probes = append(probes, probe{"above " + name, c.X + c.W/2})
	}
	probes = append(probes, probe{"the right end", edge.X + edge.W - 8})

	const (
		durMs = 180_000
		slack = durMs / 50 // the slider's steps are a hundredth of the song
	)
	y := edge.Y + seekHit/2
	start := edge.X + seekThumb/2
	// Each seek reaches the service before the next press: seeks asked for
	// while one is on its way collapse into the newest (kit.Transport.SeekTo).
	for _, p := range probes {
		// The slider's content box is its width less the thumb's padding.
		want := float64(p.x-start) / float64(edge.W-seekThumb) * durMs
		r.tt.Move(p.x, y)
		r.tt.Frame()
		if got := r.tt.Cursor(); got != s.CursorPointer {
			t.Errorf("%s: the cursor over the seek bar is %v, want the pointer's: the pointer is over something else", p.what, got)
		}
		r.tt.Press(ui.Point{X: p.x, Y: y}, 0)
		r.tt.Frame()
		r.tt.Release(ui.Point{X: p.x, Y: y})
		r.tt.Frame()
		if got := float64(r.env.Play.State().PositionMs); math.Abs(got-want) > slack {
			t.Errorf("%s: pressing the seek bar at %.0f put the song at %.0f ms, want about %.0f", p.what, p.x, got, want)
		}
		r.fake.Wait(t, 1)
		// Back to the start, so that the next press is a change.
		r.tt.Press(ui.Point{X: start, Y: y}, 0)
		r.tt.Release(ui.Point{X: start, Y: y})
		r.tt.Frame()
		r.fake.Wait(t, 1)
	}
	// Two seeks for each probe: it, and the one back to the start.
	if got := len(r.fake.Seeks()); got != 2*len(probes) {
		t.Errorf("%d seeks reached the service, want %d", got, 2*len(probes))
	}
}
