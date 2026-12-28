// Package keepfocus keeps the keyboard focus on a control when the content
// around it is made again. Two things do that: the shell makes the whole
// window's content again when the look or the language changes (colours, type
// and strings are read as plain values as an element is made), and the router
// keeps no page it left (Router.MaxKeepAlive), so that its queries are not
// read while it is hidden: Back and Forward make the page anew.
//
// A control that should keep the focus names itself as it is made:
//
//	keepfocus.Mark(ui.Button("Dark").OnClick(pick), "settings.mode.dark")
//
// The control made again under the same key takes the focus as it shows:
// after a remake of the window, the one that had it; as Back or Forward shows
// a page again, the one of the page that had it last. Keys identify a control
// among those of its page (and, for the remake, among all the marked controls
// alive at once): scope them by feature ("settings.accent.amber"). A control
// that comes later than the content (data arriving) does not take the focus
// from where the user has put it: the shell calls Release once the content is
// made. Main thread only.
package keepfocus

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

type marked struct {
	key string
	el  ui.Element
}

// pageKeys is how many pages remember their control, as kit.PageMemory
// keeps as many pages' scroll places.
const pageKeys = 32

// lastKey is what a page remembers: the key of its control that had the
// focus last.
type lastKey struct{ page, key string }

var (
	live   []*marked
	wanted string
	scope  string
	// last holds the pages' controls, the most recent last.
	last []lastKey
)

// Scope runs build, the content of the page at path: the controls it marks
// remember there which of them had the focus. A page shown again at the same
// path (Back, Forward) finds it there (Restore). Pages are remembered by path,
// as kit.PageMemory remembers them, so an entry of the history and a later one
// of the same page share it.
func Scope(path string, build func()) {
	was := scope
	scope = path
	defer func() { scope = was }()
	build()
}

// Mark names el, a focusable control, key, for as long as the component
// making it lasts. If the control of this key had the focus as the shell made
// its content again, or as the page it is in came back, el takes it. Call it
// where el is made, in a view or component body. It returns el.
func Mark(el ui.Element, key string) ui.Element {
	m := &marked{key: key, el: el}
	live = append(live, m)
	own := scope
	ui.OnCleanup(func() {
		for i, o := range live {
			if o == m {
				live = append(live[:i], live[i+1:]...)
				return
			}
		}
	})
	if own != "" {
		// What the page's focus was, as it goes out of sight.
		ui.Watch(el.Focused, func(on, _ bool) {
			if on {
				remember(own, key)
			}
		})
	}
	if wanted != "" && wanted == key {
		wanted = ""
		el.AutoFocus()
	}
	return el
}

// remember notes key as the page's control with the focus, the page the most
// recent; the oldest page beyond pageKeys is forgotten.
func remember(page, key string) {
	last = slices.DeleteFunc(last, func(l lastKey) bool { return l.page == page })
	if len(last) >= pageKeys {
		last = slices.Delete(last, 0, len(last)-pageKeys+1)
	}
	last = append(last, lastKey{page, key})
}

// Capture notes which marked control has the focus: the shell calls it
// before it makes the window's content again.
func Capture() {
	wanted = ""
	for _, m := range live {
		if m.el.Focused() {
			wanted = m.key
			return
		}
	}
}

// Restore notes the control of the page at path that had the focus last, for
// the page's content, made again now.
func Restore(path string) {
	wanted = ""
	for _, l := range last {
		if l.page == path {
			wanted = l.key
		}
	}
}

// Release forgets what Capture or Restore noted, once the new content is
// made.
func Release() { wanted = "" }
