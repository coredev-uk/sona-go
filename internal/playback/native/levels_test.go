//go:build linux || (cgo && (darwin || windows))

package native

import (
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/playback"
	"github.com/coredev-uk/sona-go/internal/playback/levels"
)

func batchFor(track uint64, start time.Duration, v byte) levels.Batch {
	return levels.Batch{Track: track, Start: start, Step: levels.Window, Levels: []byte{v, v, v, v, v, v}}
}

func levelOf(t *testing.T, hold *levels.Holder, id string, pos time.Duration) (float32, bool) {
	t.Helper()
	l, ok := hold.At(id, pos)
	return l[levels.Bass], ok
}

// The host is asked for levels only when the engine has a Holder, and what
// it sends reaches the Holder.
func TestHostIsAskedForLevelsOnlyWithAHolder(t *testing.T) {
	e := New(Options{Storefront: func() string { return "gb" }, Preview: true})
	t.Cleanup(func() { _ = e.Close() })
	if o := e.hostOptions("lib", nil, e.eq, ""); o.OnLevels != nil {
		t.Error("the host is asked to measure with nowhere to put it")
	}
	hold := levels.NewHolder()
	e2 := New(Options{Storefront: func() string { return "gb" }, Preview: true, Levels: hold})
	t.Cleanup(func() { _ = e2.Close() })
	o := e2.hostOptions("lib", nil, e2.eq, "")
	if o.OnLevels == nil {
		t.Fatal("the host is not asked to measure")
	}
	hold.Name(1, "X")
	o.OnLevels(batchFor(1, 0, 255))
	if v, ok := levelOf(t, hold, "X", 10*time.Millisecond); !ok || v != 1 {
		t.Errorf("the batch the host sent: %v %v", v, ok)
	}
}

// Levels are the item's: the one playing, the one queued to follow it and a
// seek's new generation each get their own, other items none, and stopping
// clears them.
func TestLevelsBelongToTheItemOfTheirTrack(t *testing.T) {
	h := newHarness(t, -1, false)
	hold := levels.NewHolder()
	h.e.levels = hold // as Options.Levels sets it
	if err := h.e.Play(ctx(t), "A", 0); err != nil {
		t.Fatal(err)
	}
	f := h.host(0)
	loads, _, _ := f.snapshot()
	hold.Put(batchFor(loads[0].track, 0, 100))
	if _, ok := levelOf(t, hold, "A", 0); !ok {
		t.Fatal("no levels for the playing item")
	}
	if _, ok := levelOf(t, hold, "B", 0); ok {
		t.Error("levels for an item that is not playing")
	}

	// The item queued to follow has levels while the current one keeps its own.
	h.e.SetNext(playback.Next{ID: "B", Gapless: true})
	eventually(t, "B queued", func() bool { return len(f.nextCalls()) == 1 })
	hold.Put(batchFor(f.nextCalls()[0].track, 0, 200))
	if v, ok := levelOf(t, hold, "B", 0); !ok || v < 0.7 {
		t.Errorf("queued item's levels %v %v", v, ok)
	}
	if v, ok := levelOf(t, hold, "A", 0); !ok || v > 0.5 {
		t.Errorf("playing item's levels %v %v after the next one's arrived", v, ok)
	}

	// A seek hands the host a new generation of the same item: its levels
	// are the item's too.
	if err := h.e.Seek(ctx(t), 10*time.Second); err != nil {
		t.Fatal(err)
	}
	eventually(t, "A reloaded", func() bool { l, _, _ := f.snapshot(); return len(l) == 2 })
	loads, _, _ = f.snapshot()
	hold.Put(batchFor(loads[1].track, 10*time.Second, 50))
	if _, ok := levelOf(t, hold, "A", 10*time.Second); !ok {
		t.Error("no levels for the item after a seek")
	}

	// A track nothing was told about is dropped.
	hold.Put(batchFor(9999, 0, 255))
	if err := h.e.Stop(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if _, ok := levelOf(t, hold, "A", 10*time.Second); ok {
		t.Error("levels remain after Stop")
	}
}
