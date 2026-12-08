// Package keepfocus keeps the keyboard focus on a control when the content
// around it is made again. Two things do that: the shell makes the whole
// window's content again when the look or the language changes (colours, type
// and strings are read as plain values as an element is made), and a page's
// content goes while the page is out of sight and is made again as the router
// shows it (Back, Forward), so that its queries are not read while it is
// hidden.
//
// A control that should keep the focus names itself as it is made:
//
//	keepfocus.Mark(ui.Button("Dark").OnClick(pick), "settings.mode.dark")
//
// The control made again under the same key takes the focus as it shows:
// after a remake of the window, the one that had it; as a page is shown
// again, the one of the page that had it last. Keys identify a control among
// those of its page (and, for the remake, among all the marked controls alive
// at once): scope them by feature ("settings.accent.amber"). A control that
// comes later than the content (data arriving) does not take the focus from
// where the user has put it: the shell calls Release once the content is made.
// Main thread only.
package keepfocus

import "github.com/egoist/mygo/ui"

type marked struct {
	key string
	el  ui.Element
}

var (
	live    []*marked
	wanted  string
	scope   any
	lastKey = map[any]string{}
)

// Scope runs build, the content of one page (id names it for as long as it
// lives): the controls it marks remember there which of them had the focus.
func Scope(id any, build func()) {
	was := scope
	scope = id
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
	if own != nil {
		// What the page's focus was, as it goes out of sight.
		ui.Watch(el.Focused, func(on, _ bool) {
			if on {
				lastKey[own] = key
			}
		})
	}
	if wanted != "" && wanted == key {
		wanted = ""
		el.AutoFocus()
	}
	return el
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

// Restore notes the control of the page id that had the focus last, for the
// page's content, made again now.
func Restore(id any) { wanted = lastKey[id] }

// Forget drops what the page id remembers: the page itself is gone.
func Forget(id any) { delete(lastKey, id) }

// Release forgets what Capture or Restore noted, once the new content is
// made.
func Release() { wanted = "" }
