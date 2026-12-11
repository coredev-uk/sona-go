package search

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// scopeSwitch is v0.2.0's ScopeSwitch: where the search looks, the Apple
// Music catalogue or the library on this computer. Changing it replaces
// the page's history entry, keeping the term and writing scope=library only
// for the library. q and scope follow the route.
func (s *search) scopeSwitch(q, scope *ui.Memo[string]) {
	v := ui.NewSignal(scope.Peek())
	ui.Watch(scope.Get, func(sc, _ string) {
		if v.Peek() != sc {
			v.Set(sc)
		}
	})
	opts := []kit.SegmentOption[string]{
		{Value: scopeCatalog, Label: i18n.T("Apple Music")},
		{Value: scopeLibrary, Label: i18n.T("Library")},
	}
	kit.Segmented(v, opts, i18n.T("Search in"), func(chosen string) {
		if chosen != scope.Peek() {
			s.env.Nav.Replace(searchLocation(q.Peek(), chosen))
		}
	})
}
