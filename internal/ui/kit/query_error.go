package kit

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// QueryError is the ErrorBlock of a failed query: res's error under title
// (a string, or a function, signal or memo giving one), with Try again
// invalidating keys (and so asking again) while res fetches. res is read in
// bindings: pass the query's memo's Get, or a function reading store.Use.
func QueryError[T any](q *store.Client, title any, res func() store.Result[T], keys ...store.Key) ui.Element {
	return ErrorBlock(title, func() error { return res().Err }, ErrorBlockOpts{
		OnRetry:  func() { q.Invalidate(keys...) },
		Retrying: func() bool { return res().Fetching },
	})
}

// QueryFailed is QueryError for a block that never says "Retrying…": Try
// again invalidates keys and the block stays as it is while the fetch runs.
// err is an error, or a function giving one.
func QueryFailed(q *store.Client, title any, err any, keys ...store.Key) ui.Element {
	return ErrorBlock(title, err, ErrorBlockOpts{OnRetry: func() { q.Invalidate(keys...) }})
}

// DetailQueryError is DetailError of a failed query: Try again invalidates
// keys while res fetches; back is the "not found" link. It is made once the
// query has failed: res is read as the block is made (for its error) and by
// the Try again button while it shows.
func DetailQueryError[T any](noun DetailNoun, q *store.Client, res func() store.Result[T], back EmptyAction, signIn func(), keys ...store.Key) ui.Element {
	return DetailError(noun, res().Err, DetailErrorOpts{
		Retry:    func() { q.Invalidate(keys...) },
		Retrying: func() bool { return res().Fetching },
		Back:     back,
		SignIn:   signIn,
	})
}

// BackAction is the "not found" link of a detail page: label opens path
// through push, and runs nothing (the link is not drawn) unless routed says a
// module serves path.
func BackAction(label, path string, routed bool, push func(string)) EmptyAction {
	back := EmptyAction{Label: label}
	if routed {
		back.Run = func() { push(path) }
	}
	return back
}
