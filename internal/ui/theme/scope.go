package theme

import s "github.com/egoist/mygo/style"

// scopes are the colour overrides in force, innermost last. Views are made
// on the main thread, and a scope is only open while its children are being
// made, so the stack is as deep as the nesting.
var scopes []map[string]s.Color

// Scope makes children with some colour tokens replaced: a page that is
// printed in its cover's colours (v0.2.0 redeclared custom properties on the
// sleeve, and everything inside followed). C looks a token up in the
// innermost scope that names it, then outward, then in the theme's tokens.
//
// The overrides are resolved where the token is read, so only colours read
// while children runs are affected: a colour read later, in a Draw, a
// binding, or a Show, For or Dynamic that makes its elements after the
// scope closed, is the theme's own. Wrap such functions in Keep, which
// takes the scopes open now with them. The map is read, never changed:
// build it once per cover and theme (internal/ui/theme/palette). A nil or
// empty map just runs children.
func Scope(over map[string]s.Color, children func()) {
	if len(over) == 0 {
		children()
		return
	}
	state.mu.Lock()
	scopes = append(scopes, over)
	state.mu.Unlock()
	defer func() {
		state.mu.Lock()
		scopes = scopes[:len(scopes)-1]
		state.mu.Unlock()
	}()
	children()
}

// Keep returns fn wrapped to run in the scopes open now, for a function
// that runs after Scope returned: a Show branch, a For row, a Dynamic, a
// binding or a Draw reading C. Outside any scope it returns fn.
func Keep(fn func()) func() {
	state.mu.Lock()
	kept := append([]map[string]s.Color(nil), scopes...)
	state.mu.Unlock()
	if len(kept) == 0 {
		return fn
	}
	return func() {
		state.mu.Lock()
		was := scopes
		scopes = kept
		state.mu.Unlock()
		defer func() {
			state.mu.Lock()
			scopes = was
			state.mu.Unlock()
		}()
		fn()
	}
}

// Within is Keep for a function giving a value: a binding made inside a
// scope (s.Dynamic, a colour or attribute function) that reads C each time
// it runs, later too. Outside any scope it returns fn.
func Within[T any](fn func() T) func() T {
	var v T
	run := Keep(func() { v = fn() })
	state.mu.Lock()
	open := len(scopes) > 0
	state.mu.Unlock()
	if !open {
		return fn
	}
	return func() T {
		run()
		return v
	}
}

// scopedLocked is the override of a token, if a scope has one.
func scopedLocked(name string) (s.Color, bool) {
	for i := len(scopes) - 1; i >= 0; i-- {
		if c, ok := scopes[i][name]; ok {
			return c, true
		}
	}
	return s.Color{}, false
}
