package kit

import "github.com/egoist/mygo/ui"

// Openers are the elements of controls that open something over the page,
// by key: a list of tiles keeps one per tile, kept with Ref, so the video
// view the button opens can return the focus to it. The zero value is ready.
//
//	btn.Ref(openers.For(key))
//	env.Video.OpenFrom(*openers.For(key))
type Openers struct{ m map[string]*ui.Element }

// For is the element for key, made on first use. It stays the same one for
// as long as the Openers does.
func (o *Openers) For(key string) *ui.Element {
	if h := o.m[key]; h != nil {
		return h
	}
	if o.m == nil {
		o.m = map[string]*ui.Element{}
	}
	h := new(ui.Element)
	o.m[key] = h
	return h
}
