package kit

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// A list whose rows reach its end edge gives them room for the scroll bar
// only while the bar stays shown: the desktop keeps scroll bars shown at rest
// and the rows overflow the list. Elsewhere the rows keep the whole width.
func TestBarRoomOnlyWhileTheBarStaysShown(t *testing.T) {
	bar := theme.Current().Metric["scrollbar"]
	for _, tc := range []struct {
		name         string
		always, tall bool
		room         bool
	}{
		{"shown at rest, overflowing", true, true, true},
		{"shown at rest, fitting", true, false, false},
		{"shown on hover, overflowing", false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := 3
			if tc.tall {
				rows = 30
			}
			var list, first ui.Element
			tt := ui.NewTester(func() {
				theme.Apply()
				pos := ui.NewScrollState()
				ui.ScrollView().Ref(&list).TrackScroll(pos).Style(s.Width(200), s.MaxHeight(300), BarRoom(4, pos)).Children(func() {
					for i := range rows {
						row := ui.Box().Style(s.Width(s.Fill), s.Height(40))
						if i == 0 {
							row.Ref(&first)
						}
					}
				})
			}, 400, 400)
			tt.SetPreferences(ui.Preferences{AlwaysShowScrollbars: tc.always})
			for range 3 {
				tt.Frame()
			}
			want := 200 - 4 - bar
			if !tc.room {
				want = 200 - 4
			}
			if got := first.Bounds().W; got != want {
				t.Errorf("the row is %v wide in a list of %v, want %v", got, list.Bounds().W, want)
			}
		})
	}
}
