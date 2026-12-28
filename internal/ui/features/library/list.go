package library

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// pageSize is how many rows a list asks of the service at a time
// (v0.2.0's PAGE).
const pageSize = 200

// listPage is one page of a long list and the size of the whole list.
type listPage[T any] struct {
	Items []T
	Total int
}

// pager is the part of a paged list a page keeps between visits: the pages
// the rows built last live in (pages of 200, fetched only for the rows on
// screen: v0.2.0's usePagedList). A signal, so the lists following it fetch
// the pages the rows built move to.
type pager struct {
	rng *ui.Signal[[2]int] // first, last page
}

// newPager is a pager at the top of a list.
func newPager() pager { return pager{rng: ui.NewSignal([2]int{})} }

// onRange is the list's OnRange: the rows built, first to last. The pages
// fetched follow it.
func (p *pager) onRange() func(start, end int) {
	return func(start, end int) {
		if next := [2]int{start / pageSize, end / pageSize}; next != p.rng.Peek() {
			p.rng.Set(next)
		}
	}
}

// pages is the pages the rows built live in, followed.
func (p *pager) pages() [2]int { return p.rng.Get() }

// listSnap is what a paged list holds at a moment: the first page's query,
// and every page read of the ones in view.
type listSnap[T any] struct {
	first store.Result[listPage[T]]
	pages map[int][]T
	// total is the size of the whole list (0 until the first page arrives).
	total int
}

// listView is a paged list as the page reads it: At gives row i, nil for a
// row whose page is not here yet; Total is the full length from the first
// page, so the scroll bar is stable. Every method that reads the list is
// followed: call them in bindings, Shows and the lists' count and at.
type listView[T any] struct {
	snap  *ui.Memo[*listSnap[T]]
	retry func()
}

// usePaged reads a list in pages of 200: the first page always, and those
// the rows in view (and their neighbours) live in. q reads what the list is
// of (a sort, a filter: signals the list follows), key is the query key of
// page n of it (keys mirror v0.2.0's, `["library", kind, sort, desc, n,
// type?]`), rng the pages the rows built live in, and fetch reads rows
// offset…offset+limit of q on a worker (it reads no state). Pages are never
// stale until invalidated. Made once where the page is made: the memo holds
// the queries while the page lives.
func usePaged[Q, T any](l *library, q func() Q, rng func() [2]int, key func(q Q, page int) store.Key, fetch func(ctx context.Context, q Q, offset, limit int) (listPage[T], error)) *listView[T] {
	get := func(q Q, n int) store.Result[listPage[T]] {
		return store.Use(l.env.Queries, key(q, n), func(ctx context.Context) (listPage[T], error) {
			return fetch(ctx, q, n*pageSize, pageSize)
		}, store.Options{Stale: store.Forever})
	}
	v := &listView[T]{}
	v.retry = func() { l.env.Queries.Invalidate(key(q(), 0)) }
	v.snap = ui.NewMemo(func() *listSnap[T] {
		q, pages := q(), rng()
		s := &listSnap[T]{first: get(q, 0)}
		s.total = s.first.Data.Total
		if !s.first.HasData {
			return s
		}
		s.pages = map[int][]T{0: s.first.Data.Items}
		lastPage := max(0, (s.total+pageSize-1)/pageSize-1)
		for n := max(1, pages[0]-1); n <= min(lastPage, pages[1]+1); n++ {
			if res := get(q, n); res.HasData {
				s.pages[n] = res.Data.Items
			}
		}
		return s
	})
	return v
}

// Total is the size of the whole list, 0 until the first page arrives.
func (v *listView[T]) Total() int { return v.snap.Get().total }

// HasFirst: the first page is in.
func (v *listView[T]) HasFirst() bool { return v.snap.Get().first.HasData }

// Pending: the first page is still being read.
func (v *listView[T]) Pending() bool {
	s := v.snap.Get()
	return !s.first.HasData && s.first.Err == nil
}

// Err is why the first page could not be read; nil while there is data.
func (v *listView[T]) Err() error {
	s := v.snap.Get()
	if s.first.HasData {
		return nil
	}
	return s.first.Err
}

// Retrying: the first page is being read again after an error.
func (v *listView[T]) Retrying() bool {
	s := v.snap.Get()
	return s.first.Fetching && s.first.Err != nil
}

// Retry reads the first page again.
func (v *listView[T]) Retry() { v.retry() }

// First is the first page's items: what a list that groups its rows by the
// first page reads.
func (v *listView[T]) First() []T { return v.snap.Get().first.Data.Items }

// At is row i, nil when its page has not loaded.
func (v *listView[T]) At(i int) *T { return atOf(v.snap.Get(), i) }

func atOf[T any](s *listSnap[T], i int) *T {
	items := s.pages[i/pageSize]
	if j := i % pageSize; j < len(items) {
		return &items[j]
	}
	return nil
}

// Loaded is the rows that have loaded as a slice of Total entries (nil for
// those that have not), for plays that need the songs. Not followed: it is
// for handlers.
func (v *listView[T]) Loaded() []*T {
	s := v.snap.Peek()
	out := make([]*T, s.total)
	for i := range out {
		out[i] = atOf(s, i)
	}
	return out
}

// none is the query of a list that is only ever one list.
type none = struct{}

// noQuery reads the query of such a list.
func noQuery() none { return none{} }
