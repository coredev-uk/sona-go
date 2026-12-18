package kit

import "github.com/egoist/mygo/ui"

// ClickRun runs fn for each click of el, telling whether it is the second
// click of a double-click, and returns el. A double-click is two clicks, and
// the second one lands where the first one's action left the item (the page
// it opened, the station it started), so it is not a second choice: an item
// whose click is an action (opening a page, playing or toggling a station,
// the browser) runs it only when again is false (ClickOnce). A click that
// selects still counts, as a Ctrl+click right after another is a choice of
// its own.
func ClickRun(el ui.Element, fn func(again bool)) ui.Element {
	second := false
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			second = ev.Clicks >= 2
		}
	})
	return el.OnClick(func() {
		again := second
		second = false
		fn(again)
	})
}

// ClickOnce runs fn for each click of el that is not the second of a
// double-click, and returns el: ClickRun for an item that only acts.
func ClickOnce(el ui.Element, fn func()) ui.Element {
	return ClickRun(el, func(again bool) {
		if !again {
			fn()
		}
	})
}
