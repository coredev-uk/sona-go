package playlist

import (
	"slices"
	"sync"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// withMove is a playlist page with the track at from moved to to (what the
// user sees at once); out-of-range or equal positions change nothing.
func withMove(d services.PlaylistDetail, from, to int) services.PlaylistDetail {
	n := len(d.Tracks)
	if from == to || from < 0 || to < 0 || from >= n || to >= n {
		return d
	}
	tracks := slices.Clone(d.Tracks)
	moved := tracks[from]
	tracks = slices.Delete(tracks, from, from+1)
	tracks = slices.Insert(tracks, to, moved)
	d.Tracks = tracks
	return d
}

// withRemoved is a playlist page without the tracks at positions, with its
// duration and track count recomputed.
func withRemoved(d services.PlaylistDetail, positions []int) services.PlaylistDetail {
	drop := make(map[int]bool, len(positions))
	for _, p := range positions {
		drop[p] = true
	}
	tracks := make([]services.Song, 0, len(d.Tracks))
	var ms int64
	for i, t := range d.Tracks {
		if !drop[i] {
			tracks = append(tracks, t)
			ms += t.DurationMs
		}
	}
	d.Tracks, d.DurationMs = tracks, ms
	d.Playlist.TrackCount = len(tracks)
	return d
}

// edits runs a playlist's edits one after another, in the order they were
// made: each names positions in the state the previous one left, so Go must
// apply them in that order (edit.ts's serial and editing).
type edits struct {
	mu      sync.Mutex
	pending map[string]int
	tail    map[string]chan struct{}
}

// serial runs call after the playlist's earlier edits, on a goroutine, and
// hands its outcome to done on the main thread (through post) with later true
// when edits were made since this one: their optimistic state is what the
// page shows, and their answers are still to come. An edit counts until its
// answer reaches done, not until Go has answered: an earlier answer run on
// the main thread after a later edit was made, however soon the later one
// finished, would put the page back on a state the user has already left,
// and the edits made from there would name positions Go no longer has. The
// next edit of the playlist starts once this one's outcome is posted, so
// the outcomes reach done in the order the edits were made.
func (e *edits) serial(id string, post store.Poster, call func() (services.PlaylistDetail, error), done func(d services.PlaylistDetail, err error, later bool)) {
	e.mu.Lock()
	if e.pending == nil {
		e.pending, e.tail = map[string]int{}, map[string]chan struct{}{}
	}
	e.pending[id]++
	prev := e.tail[id]
	mine := make(chan struct{})
	e.tail[id] = mine
	e.mu.Unlock()
	go func() {
		if prev != nil {
			<-prev
		}
		d, err := call()
		post(func() {
			e.mu.Lock()
			e.pending[id]--
			later := e.pending[id] > 0
			if !later {
				delete(e.pending, id)
			}
			e.mu.Unlock()
			done(d, err, later)
		})
		e.mu.Lock()
		if e.tail[id] == mine {
			delete(e.tail, id)
		}
		e.mu.Unlock()
		close(mine)
	}()
}

// editing reports whether an edit of the playlist is queued, on its way to
// Apple, or answered but not yet shown.
func (e *edits) editing(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pending[id] > 0
}
