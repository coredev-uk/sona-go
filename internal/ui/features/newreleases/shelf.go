package newreleases

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
)

// shelfRows is how many releases For You's shelf shows: the page behind "See
// all" has the rest.
const shelfRows = 4

// shelfItems are the releases the shelf is for: those still to come (soonest
// first), then the unread ones that are out (newest first). Read releases
// that are out stay on the page only.
func shelfItems(groups []group) []services.NewRelease {
	var out []services.NewRelease
	for _, g := range groups {
		for _, r := range g.items {
			if g.id == "soon" || !r.Read {
				out = append(out, r)
			}
		}
	}
	return out
}

// forYouShelf is Env.NewReleasesShelf, For You's "New from Artists You Love":
// the next shelfRows of the upcoming and unread releases, with the whole list
// one "See all" away. Nothing is made while the tracker is off, the list is
// loading or can't be had (For You has plenty without), and when no release is
// unread or upcoming: the shelf comes back with the next one.
func (n *newReleases) forYouShelf(frame func(title string, more func(), body func())) {
	list := n.releasesQuery()
	items := ui.NewMemoFunc(func() []services.NewRelease {
		if !n.tracking() {
			return nil
		}
		l := list.Get()
		if !l.HasData {
			return nil
		}
		return shelfItems(groupsOf(l.Data.Items, n.now()))
	}, nil)
	shown := ui.NewMemoFunc(func() []group {
		it := items.Get()
		if len(it) == 0 {
			return nil
		}
		return []group{{id: "shelf", title: shelfTitle(), items: it[:min(len(it), shelfRows)]}}
	}, nil)
	ui.Show(func() bool { return len(items.Get()) > 0 }, func() {
		frame(shelfTitle(), func() { n.env.Nav.Push(path) }, func() {
			n.releases(&n.shelf, shown, false)
		})
	})
}
