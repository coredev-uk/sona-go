// Package store is the UI's data layer: the event bus the Go services emit
// into, cached queries over the typed services, and the playback mirror
// (docs/ui-architecture.md, "Store, queries and events").
//
// Everything here is safe to call from any goroutine unless noted, and every
// callback a UI author passes runs on the main thread, through the Poster
// the app supplies (MyGo's Window.Update fanned out to every window). What
// reads a query, the mirror or a Version in a binding, memo or effect is
// followed: it runs again when a result that arrived off the main thread
// has been posted.
package store

// Poster runs fn on the main thread, where signals may be written, and wakes
// what follows what fn changed. app supplies it (mygo.Window.Update fan-out);
// tests supply a synchronous one.
type Poster func(fn func())

// runNow is the Poster that runs fn at once, for a nil one.
func runNow(fn func()) { fn() }
