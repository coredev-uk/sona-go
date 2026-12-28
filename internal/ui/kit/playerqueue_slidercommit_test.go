package kit

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSliderCommittedWaitsForTheReleaseEvenOffTheSlider(t *testing.T) {
	ui.TakeTurn(t)
	v := ui.NewSignal(20.0)
	commits := 0
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(40)).Children(func() {
			sl := ui.SliderBase(v, 0, 100).Key("s").Style(s.Height(16), s.Width(200))
			SliderCommitted(sl, func() { commits++ })
		})
	}, 400, 300)
	tt.Frame()
	tt.Press(ui.Point{X: 60, Y: 48}, 0)
	tt.MoveTo(ui.Point{X: 120, Y: 48})
	tt.Frame()
	// Drifted far off the 16 DIP slider, still held.
	tt.MoveTo(ui.Point{X: 150, Y: 250})
	tt.MoveTo(ui.Point{X: 180, Y: 280})
	tt.Frame()
	if commits != 0 {
		t.Fatalf("%d commits while the pointer is still held", commits)
	}
	tt.Release(ui.Point{X: 180, Y: 280})
	tt.Frame()
	tt.Frame()
	if commits != 1 {
		t.Errorf("%d commits after the release, want 1", commits)
	}
	if v.Peek() <= 20 {
		t.Errorf("the drag did not move the value: %v", v.Peek())
	}
	tt.Frame()
	if commits != 1 {
		t.Errorf("the commit repeated: %d", commits)
	}
}

func TestSliderCommittedAtOnceForAKeyChange(t *testing.T) {
	ui.TakeTurn(t)
	v := ui.NewSignal(20.0)
	commits := 0
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Padding(40)).Children(func() {
			sl := ui.SliderBase(v, 0, 100).Key("s").Style(s.Height(16), s.Width(200))
			SliderCommitted(sl, func() { commits++ })
		})
	}, 400, 300)
	tt.Frame()
	tt.Press(ui.Point{X: 60, Y: 48}, 0)
	tt.Release(ui.Point{X: 60, Y: 48})
	if commits != 1 {
		t.Fatalf("%d commits after a click, want 1", commits)
	}
	tt.Key(0, ui.KeyRight)
	if commits != 2 {
		t.Errorf("%d commits after an arrow key, want 2", commits)
	}
}
