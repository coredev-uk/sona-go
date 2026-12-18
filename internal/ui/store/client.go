package store

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// Forever is a Stale that never expires (v0.2.0's TanStack default,
// staleTime: Infinity): the data is refetched only after Invalidate.
const Forever = time.Duration(1<<63 - 1)

const (
	defaultKeep = 5 * time.Minute
	// mountGap is how long a query may go without a reader before the next
	// one counts as a new mount (a view made again, as TanStack's observer
	// mounting): only then is stale data refetched. A binding that runs
	// again lets go of the query and takes it again at once, which is the
	// same mount.
	mountGap = time.Second
	// activeFor is how recently a query had a reader for Invalidate to
	// refetch it at once; older ones are only marked stale, and refetch
	// when next read.
	activeFor = time.Minute
	// errorRetry is how long a query with no data waits before it asks again
	// after a failure while a view still reads it, so a broken service is not
	// asked over and over.
	errorRetry = 5 * time.Second
	// sweepEvery is how often queries no view reads are looked at to be
	// dropped.
	sweepEvery = 30 * time.Second
)

// Options tune a query.
type Options struct {
	// Stale is how long fetched data counts as fresh. A view that starts
	// reading a query (a mount, see mountGap) refetches data older than that
	// and shows the old data meanwhile. 0 is stale at once, TanStack's
	// default; Forever is never.
	Stale time.Duration
	// Keep is how long a query no view reads is kept before it is dropped
	// (and its fetch cancelled). 0 is five minutes.
	Keep time.Duration
	// NoRetry is TanStack's `retry: false`: a query that failed with no data
	// keeps its error, and is not asked again while a view keeps reading it,
	// until Invalidate or until a view mounts it again (errorRetry would ask
	// every 5 s for as long as it shows). For network reads whose failure is
	// an answer (Apple said no), not a hiccup.
	NoRetry bool
}

// Result is a query as a view reads it.
type Result[T any] struct {
	Data     T
	Err      error // the last fetch's error (services.Error inside); Data may still be an earlier result
	HasData  bool
	Loading  bool // no data yet, a fetch in flight
	Fetching bool // any fetch in flight
}

// Client caches query results by Key. A view reads a query with Use (or
// Query, which keeps it in a memo) inside a binding, a memo, an effect or a
// Show, For or Dynamic: the read follows the query, so what shows it runs
// again when its result changes, and holds the query while it lives. The
// fetch runs on a goroutine and its result is published through the Poster
// the Client was made with, on the main thread.
type Client struct {
	post Poster
	now  func() time.Time

	mu      sync.Mutex
	entries map[string]*entry
	timer   *time.Timer
}

type entry struct {
	key Key
	id  string

	ctx  context.Context // cancelled when the entry is dropped
	stop context.CancelFunc

	gen         uint64 // of the latest fetch; an older one's result is ignored
	cancelFetch context.CancelFunc
	fetching    bool
	fetch       func(ctx context.Context) (any, error)

	data    any
	has     bool
	err     error
	updated time.Time // of the data
	failed  time.Time // of the last failure
	invalid bool      // Invalidate ran since the data arrived
	retry   *time.Timer

	// readers is how many owners (bindings, memos, effects, components)
	// hold the query now; released is when the last one let go, the zero
	// time while one holds it or none ever did.
	readers  int
	released time.Time
	ever     bool // a reader held it once
	stale    time.Duration
	keep     time.Duration
	// noRetry is Options.NoRetry as the last Use set it.
	noRetry bool

	// ver is what readers follow. Main thread only.
	ver Version
}

// NewClient returns a Client publishing through post (nil: at once, on the
// calling goroutine).
func NewClient(post Poster) *Client {
	if post == nil {
		post = runNow
	}
	return &Client{post: post, now: time.Now, entries: map[string]*entry{}}
}

// Use returns the cached result for key and starts a fetch, on a goroutine
// whose context is cancelled when the entry is dropped, when there is no
// data, or the data is stale as a view starts reading it. Fetches of one
// key never run twice at once. Two calls with one key must mean one query:
// the key holds every input of fetch.
//
// Main thread. Read in a binding, a memo, an effect, or a Show, For or
// Dynamic, Use follows the query (what read it runs again as its result
// changes) and holds it until that owner runs again or goes. Read in a
// view's body it is read once; read in a handler it neither follows nor
// holds.
func Use[T any](cl *Client, key Key, fetch func(ctx context.Context) (T, error), o ...Options) Result[T] {
	var opt Options
	if len(o) > 0 {
		opt = o[0]
	}
	now := cl.now()
	cl.mu.Lock()
	e := cl.entryLocked(key)
	mounting := cl.holdLocked(e, now)
	e.stale, e.keep, e.noRetry = opt.Stale, keepOf(opt), opt.NoRetry
	if e.fetch == nil || mounting {
		e.fetch = func(ctx context.Context) (any, error) { return fetch(ctx) }
	}
	data, typed := e.data.(T)
	has := e.has && typed
	var need bool
	switch {
	case e.fetching:
	case !has:
		switch {
		case e.failed.IsZero() || mounting:
			need = true
		case !opt.NoRetry:
			need = now.Sub(e.failed) >= errorRetry
		}
	case e.invalid:
		need = true
	case mounting:
		need = now.Sub(e.updated) >= e.stale
	}
	if need {
		cl.fetchLocked(e)
	}
	r := Result[T]{Err: e.err, HasData: has, Fetching: e.fetching}
	if has {
		r.Data = data
	}
	r.Loading = !has && e.fetching
	cl.mu.Unlock()
	e.ver.Track()
	return r
}

// Query is Use kept in a memo, made where it is called (a view's body, a
// Show branch, a For row): the memo holds the query while it lives, and
// what reads the memo follows the result.
func Query[T any](cl *Client, key Key, fetch func(ctx context.Context) (T, error), o ...Options) *ui.Memo[Result[T]] {
	return ui.NewMemoFunc(func() Result[T] { return Use(cl, key, fetch, o...) }, nil)
}

// QueryFunc is Query for a key that follows signals: key runs tracked, and
// the memo moves to the new key's query (keeping the old result until the
// new one's arrives is the caller's: Result.HasData says which it has).
func QueryFunc[T any](cl *Client, key func() Key, fetch func(ctx context.Context, k Key) (T, error), o ...Options) *ui.Memo[Result[T]] {
	return ui.NewMemoFunc(func() Result[T] {
		k := key()
		return Use(cl, k, func(ctx context.Context) (T, error) { return fetch(ctx, k) }, o...)
	}, nil)
}

// Get is the data cached under key, followed as Use follows it, without
// starting a fetch (a mirror of Go's state that events fill). Main thread.
func Get[T any](cl *Client, key Key) (T, bool) {
	now := cl.now()
	cl.mu.Lock()
	e := cl.entryLocked(key)
	cl.holdLocked(e, now)
	v, ok := e.data.(T)
	has := e.has && ok
	cl.mu.Unlock()
	e.ver.Track()
	if !has {
		var zero T
		return zero, false
	}
	return v, true
}

// holdLocked counts a reader of e for as long as the owner running now
// lives (ui.OnCleanup lets go of it), and reports whether this is a mount:
// the first reader since none held it for mountGap. Use and Get therefore
// run only where an owner does: a view's body, a binding, a memo, an
// effect, a Show, For or Dynamic. A handler reads with Peek.
func (cl *Client) holdLocked(e *entry, now time.Time) (mounting bool) {
	mounting = !e.ever || (e.readers == 0 && now.Sub(e.released) > mountGap)
	e.ever = true
	e.readers++
	e.released = time.Time{}
	ui.OnCleanup(func() { cl.release(e) })
	return mounting
}

// release lets go of one reader of e.
func (cl *Client) release(e *entry) {
	now := cl.now()
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if e.readers > 0 {
		e.readers--
	}
	if e.readers == 0 {
		e.released = now
	}
}

// Set writes a query's data: an optimistic update, or an event's payload.
// The data counts as fetched now; what reads the key runs again with it. A
// fetch in flight is cancelled and its answer dropped: it predates the
// write. Any goroutine.
func Set[T any](cl *Client, key Key, v T) {
	cl.mu.Lock()
	e := cl.setLocked(key, v)
	cl.mu.Unlock()
	cl.post(e.ver.Bump)
}

// setLocked is Set's write; cl.mu is held.
func (cl *Client) setLocked(key Key, v any) *entry {
	e := cl.entryLocked(key)
	if e.cancelFetch != nil {
		// What a fetch in flight finds was true before this write: its answer
		// must not replace it (v0.2.0's setQueryData after cancelQueries).
		e.cancelFetch()
		e.cancelFetch = nil
		e.fetching = false
		e.gen++
	}
	e.data, e.has, e.err = v, true, nil
	e.updated, e.invalid = cl.now(), false
	return e
}

// Invalidate marks every query whose key starts with one of prefixes stale
// (all of them when none is given) and refetches the ones read within the
// last minute; the rest refetch when they are next read. A fetch in flight
// is cancelled and started again. Any goroutine.
func (cl *Client) Invalidate(prefixes ...Key) {
	now := cl.now()
	var woke []*entry
	cl.mu.Lock()
	for _, e := range cl.entries {
		if len(prefixes) > 0 && !matchesAny(e.key, prefixes) {
			continue
		}
		e.invalid = true
		e.failed = time.Time{} // a failure is asked again, even with NoRetry
		if e.fetch != nil && (e.readers > 0 || now.Sub(e.released) < activeFor) {
			cl.fetchLocked(e)
			woke = append(woke, e)
		}
	}
	cl.mu.Unlock()
	if len(woke) > 0 {
		cl.post(func() {
			for _, e := range woke {
				e.ver.Bump()
			}
		})
	}
}

func matchesAny(k Key, prefixes []Key) bool {
	for _, p := range prefixes {
		if k.hasPrefix(p) {
			return true
		}
	}
	return false
}

// Reset drops every query, as a sign-out must: their fetches are cancelled,
// and what read them reads empty queries, which fetch again. Any goroutine.
func (cl *Client) Reset() {
	cl.mu.Lock()
	dropped := make([]*entry, 0, len(cl.entries))
	for id, e := range cl.entries {
		e.stop()
		if e.retry != nil {
			e.retry.Stop()
		}
		delete(cl.entries, id)
		dropped = append(dropped, e)
	}
	cl.mu.Unlock()
	cl.post(func() {
		for _, e := range dropped {
			e.ver.Bump()
		}
	})
}

func keepOf(o Options) time.Duration {
	if o.Keep > 0 {
		return o.Keep
	}
	return defaultKeep
}

// peekLocked is key's entry, if there is one, without making it.
func (cl *Client) peekLocked(key Key) *entry {
	var buf [128]byte
	return cl.entries[string(key.appendID(buf[:0]))]
}

func (cl *Client) entryLocked(key Key) *entry {
	var buf [128]byte
	b := key.appendID(buf[:0])
	if e := cl.entries[string(b)]; e != nil { // string(b) in a lookup does not allocate
		return e
	}
	id := string(b)
	ctx, stop := context.WithCancel(context.Background())
	e := &entry{key: append(Key(nil), key...), id: id, ctx: ctx, stop: stop, keep: defaultKeep}
	// An entry nothing read yet lives from now.
	e.updated, e.released = cl.now(), cl.now()
	cl.entries[id] = e
	if cl.timer == nil {
		cl.timer = time.AfterFunc(sweepEvery, cl.tick)
	}
	return e
}

// fetchLocked starts e's fetch, cancelling one in flight.
func (cl *Client) fetchLocked(e *entry) {
	if e.cancelFetch != nil {
		e.cancelFetch()
	}
	if e.retry != nil {
		e.retry.Stop()
		e.retry = nil
	}
	e.gen++
	gen := e.gen
	ctx, cancel := context.WithCancel(e.ctx)
	e.cancelFetch = cancel
	e.fetching, e.invalid = true, false
	fetch := e.fetch
	go func() {
		v, err := safeFetch(ctx, fetch)
		cl.post(func() { cl.finish(e, gen, v, err) })
	}()
}

// safeFetch runs fetch, turning a panic into an error: a query must not take
// the app down from its own goroutine.
func safeFetch(ctx context.Context, fetch func(context.Context) (any, error)) (v any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("query panicked: %v", r)
		}
	}()
	return fetch(ctx)
}

// finish publishes a fetch's result, on the main thread.
func (cl *Client) finish(e *entry, gen uint64, v any, err error) {
	now := cl.now()
	cl.mu.Lock()
	if cl.entries[e.id] != e || e.gen != gen {
		cl.mu.Unlock()
		return // dropped, or superseded by a newer fetch
	}
	e.fetching = false
	e.cancelFetch()
	e.cancelFetch = nil
	if err != nil {
		e.err, e.failed = err, now
		if !e.has && !e.noRetry && e.readers > 0 {
			// Nothing runs Use again by itself: ask again after errorRetry
			// while a view still reads it.
			e.retry = time.AfterFunc(errorRetry, func() { cl.post(func() { cl.retryFailed(e) }) })
		}
	} else {
		e.data, e.has, e.err = v, true, nil
		e.updated = now
	}
	cl.mu.Unlock()
	e.ver.Bump()
}

// retryFailed asks a failed query again if a view still reads it and it has
// no data yet.
func (cl *Client) retryFailed(e *entry) {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	e.retry = nil
	if cl.entries[e.id] != e || e.has || e.fetching || e.readers == 0 || e.fetch == nil {
		return
	}
	cl.fetchLocked(e)
	// The answer bumps the version; Fetching shows at once.
	cl.post(e.ver.Bump)
}

// tick drops what has gone unread, then looks again later if anything is
// left.
func (cl *Client) tick() {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	cl.sweepLocked()
	cl.timer = nil
	if len(cl.entries) > 0 {
		cl.timer = time.AfterFunc(sweepEvery, cl.tick)
	}
}

// sweepLocked drops the entries no view has read for their keep time.
func (cl *Client) sweepLocked() {
	now := cl.now()
	for id, e := range cl.entries {
		if e.readers == 0 && now.Sub(e.released) >= e.keep {
			e.stop()
			if e.retry != nil {
				e.retry.Stop()
			}
			delete(cl.entries, id)
		}
	}
}
