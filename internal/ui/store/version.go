package store

import "github.com/egoist/mygo/ui"

// Version is a count of changes views follow: a getter of state kept in
// plain fields calls Track, and every write of that state calls Bump, so
// the bindings, memos and effects that read the getter run again. It is
// MyGo 1.0's signal for state that is not one value (docs/ui-architecture.md,
// "Store, queries and events"). The zero Version is ready. Main thread: the
// signal is made on first use, and a goroutine changes the state through a
// Poster, which runs the write and its Bump there.
type Version struct {
	sig *ui.Signal[uint64]
}

func (v *Version) signal() *ui.Signal[uint64] {
	if v.sig == nil {
		v.sig = ui.NewSignal[uint64](0)
	}
	return v.sig
}

// Track has the binding, memo or effect running follow v. Read in a view's
// body it is read once, as a signal is.
func (v *Version) Track() { v.signal().Get() }

// Bump tells what follows v that the state changed. Call it where a signal
// may be written: a handler, a Watch's apply, a posted function.
func (v *Version) Bump() { v.signal().Update(func(n uint64) uint64 { return n + 1 }) }
