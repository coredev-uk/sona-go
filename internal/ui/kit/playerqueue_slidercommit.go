package kit

import "github.com/egoist/mygo/ui"

// SliderCommitted calls commit, once, when the user finished changing the
// slider sl: when the pointer let go of it, wherever the pointer is (a drag
// that drifts off the thin slider is still held, and the slider keeps the
// pointer until its release), or at once for a key's change (no pointer holds
// it then). A seek bar commits with it, so a drag seeks once instead of on
// every move. Call it where the slider is made; it returns sl.
func SliderCommitted(sl ui.Element, commit func()) ui.Element {
	var held, pending bool
	return sl.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			held = true
		case ui.PointerRelease, ui.PointerCancel:
			held = false
			if pending {
				pending = false
				commit()
			}
		}
	}).OnChange(func() {
		if held {
			pending = true
			return
		}
		commit()
	})
}
