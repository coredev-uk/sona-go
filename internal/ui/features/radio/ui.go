package radio

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Page geometry, from the reference page (AppShell's main and the pages'
// own spacing), in DIPs.
const (
	bandGap    = 56 // mt-14: the line across the column above a band
	bandPad    = 24 // pt-6: from that line to the band's heading
	headingGap = 20 // mb-5: under a band's heading
	textMax    = 72 * 9
	railMin    = 880 // content width from which a band hangs its heading in a rail
)

// refreshEvery is how often schedules are read again.
const refreshEvery = 30 * time.Second

// newClock is v0.2.0's useNow(30 000): the moment a page reads its schedules
// against (Unix ms), taken again every 30 seconds and never ticking in
// between. It is followed; the timer lasts as long as the component making it.
func (r *radio) newClock() *ui.Signal[int64] {
	c := ui.Current()
	now := ui.NewSignal(r.now().UnixMilli())
	var cancel func()
	var arm func()
	arm = func() {
		cancel = c.After(refreshEvery, func() {
			now.Set(r.now().UnixMilli())
			arm()
		})
	}
	arm()
	ui.OnCleanup(func() { cancel() })
	return now
}

// listKey tells a slice by where it starts and how long it is: the same while
// the slice is the one a query handed out.
type listKey[T any] struct {
	first *T
	n     int
}

func keyOf[T any](list []T) listKey[T] {
	k := listKey[T]{n: len(list)}
	if len(list) > 0 {
		k.first = &list[0]
	}
	return k
}
