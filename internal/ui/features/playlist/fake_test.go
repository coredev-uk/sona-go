package playlist

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/artwork"
	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/library"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
)

// errOffline classifies as services.CodeNetwork.
var errOffline = &net.OpError{Op: "dial", Err: errors.New("offline")}

// fakeAPI is PlaylistsService over memory: the tests set what it holds and
// read what it was asked (calls, in order, as "Method args").
type fakeAPI struct {
	mu   sync.Mutex
	tree services.PlaylistTree
	// treeGate, when set, holds Tree back until it is closed.
	treeGate    chan struct{}
	pins        []services.Pin
	details     map[string]services.PlaylistDetail
	collab      map[string]services.PlaylistCollaboration
	suggestions map[string][]services.Song
	// suggestSets, when set for a playlist, are the sets Suggestions returns
	// one after another (the last one repeats): Apple draws a new set on
	// every call.
	suggestSets map[string][][]services.Song
	suggestN    map[string]int
	recents     []string
	pinTracks   map[string][]services.Song
	// covers are the cover pickers by playlist; SetCover, UploadCover and
	// RemoveCoverUpload change them as the service would.
	covers  map[string]services.PlaylistCovers
	uploads int
	// err is returned by every call that changes something while set; reads
	// fail too when failReads is set.
	err       error
	failReads bool
	calls     []string
	// remote is what CheckRemote does for a playlist changed on another
	// device: it changes the playlist as Apple holds it and reports whether
	// it did (nil: nothing changed).
	remote func(id string) bool
	// gate, when set, blocks Add/MoveTrack/RemoveTracks until it is closed
	// (to keep an edit in flight); parked counts the calls blocked on it.
	gate   chan struct{}
	parked int
	// changed, when set, runs after a move or a reorder changed the tree, as
	// the service's PlaylistsChanged event would.
	changed func()
}

func newFakeAPI() *fakeAPI {
	return &fakeAPI{
		details:     map[string]services.PlaylistDetail{},
		collab:      map[string]services.PlaylistCollaboration{},
		suggestions: map[string][]services.Song{},
		suggestSets: map[string][][]services.Song{},
		suggestN:    map[string]int{},
		pinTracks:   map[string][]services.Song{},
		covers:      map[string]services.PlaylistCovers{},
	}
}

func (f *fakeAPI) note(format string, args ...any) {
	f.mu.Lock()
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
	f.mu.Unlock()
}

// asked returns the calls so far.
func (f *fakeAPI) asked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// did reports whether a call with exactly this text was made.
func (f *fakeAPI) did(call string) bool { return slices.Contains(f.asked(), call) }

func (f *fakeAPI) wait() {
	f.mu.Lock()
	g := f.gate
	if g != nil {
		f.parked++
	}
	f.mu.Unlock()
	if g != nil {
		<-g
		f.mu.Lock()
		f.parked--
		f.mu.Unlock()
	}
}

// waiting is how many calls are blocked on the gate.
func (f *fakeAPI) waiting() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.parked
}

// setGate sets gate while calls may be running.
func (f *fakeAPI) setGate(g chan struct{}) {
	f.mu.Lock()
	f.gate = g
	f.mu.Unlock()
}

func (f *fakeAPI) readErr() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failReads {
		return errOffline
	}
	return nil
}

func (f *fakeAPI) Playlist(_ context.Context, id string) (services.PlaylistDetail, error) {
	f.note("Playlist %s", id)
	if err := f.readErr(); err != nil {
		return services.PlaylistDetail{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.details[id]
	if !ok {
		return services.PlaylistDetail{}, library.ErrNotFound
	}
	return d, nil
}

func (f *fakeAPI) Collaboration(_ context.Context, id string) (services.PlaylistCollaboration, error) {
	f.note("Collaboration %s", id)
	if err := f.readErr(); err != nil {
		return services.PlaylistCollaboration{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.collab[id], nil
}

func (f *fakeAPI) CheckRemote(_ context.Context, id string) (bool, error) {
	f.note("CheckRemote %s", id)
	f.mu.Lock()
	fn := f.remote
	f.mu.Unlock()
	if fn == nil {
		return false, nil
	}
	return fn(id), nil
}

func (f *fakeAPI) Suggestions(_ context.Context, id string) ([]services.Song, error) {
	f.note("Suggestions %s", id)
	if err := f.readErr(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if sets := f.suggestSets[id]; len(sets) > 0 {
		n := min(f.suggestN[id], len(sets)-1)
		f.suggestN[id]++
		return sets[n], nil
	}
	return f.suggestions[id], nil
}

func (f *fakeAPI) Tree(context.Context) (services.PlaylistTree, error) {
	f.note("Tree")
	if f.treeGate != nil {
		<-f.treeGate
	}
	if err := f.readErr(); err != nil {
		return services.PlaylistTree{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tree, nil
}

func (f *fakeAPI) RecentTargets(context.Context) ([]string, error) {
	f.note("RecentTargets")
	if err := f.readErr(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.recents, nil
}

func itemsText(items []services.PlaylistItem) string {
	var s []string
	for _, it := range items {
		s = append(s, it.Kind+":"+it.ID)
	}
	return fmt.Sprint(s)
}

func (f *fakeAPI) Create(_ context.Context, in services.PlaylistInput, items []services.PlaylistItem, folderID string) (services.Playlist, error) {
	f.note("Create %q desc=%q public=%v items=%s folder=%q", in.Name, in.Description, in.IsPublic, itemsText(items), folderID)
	if f.err != nil {
		return services.Playlist{}, f.err
	}
	return services.Playlist{ID: "p.created", Source: services.SourceLibrary, Name: in.Name, CanEdit: true}, nil
}

func (f *fakeAPI) Update(_ context.Context, id string, in services.PlaylistInput) error {
	f.note("Update %s %q desc=%q public=%v", id, in.Name, in.Description, in.IsPublic)
	return f.err
}

func (f *fakeAPI) CoverOptions(_ context.Context, id string) (services.PlaylistCovers, error) {
	f.note("CoverOptions %s", id)
	if err := f.readErr(); err != nil {
		return services.PlaylistCovers{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if c, ok := f.covers[id]; ok {
		return c, nil
	}
	return testCovers(true, false), nil
}

func (f *fakeAPI) SetCover(_ context.Context, id, option string) (services.PlaylistCovers, error) {
	f.note("SetCover %s %s", id, option)
	f.wait()
	if f.err != nil {
		return services.PlaylistCovers{}, f.err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.covers[id]
	if !ok {
		c = testCovers(true, false)
	}
	c.Current = option
	f.covers[id] = c
	return c, nil
}

func (f *fakeAPI) UploadCover(_ context.Context, id string) (services.PlaylistCovers, error) {
	f.note("UploadCover %s", id)
	f.wait()
	if f.err != nil {
		return services.PlaylistCovers{}, f.err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	c := testCovers(true, true)
	f.uploads++
	for i := range c.Options {
		if c.Options[i].Kind == "upload" {
			c.Options[i].Art.Large = fmt.Sprintf("upload-%d", f.uploads) // never drawn: tiles use Medium
		}
	}
	c.Current = services.CoverUpload
	f.covers[id] = c
	return c, nil
}

func (f *fakeAPI) RemoveCoverUpload(_ context.Context, id string) (services.PlaylistCovers, error) {
	f.note("RemoveCoverUpload %s", id)
	if f.err != nil {
		return services.PlaylistCovers{}, f.err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	c := testCovers(true, false)
	f.covers[id] = c
	return c, nil
}

// testCovers is a cover picker as the service builds one for a playlist
// Apple generated a cover for: automatic, none, the user's image when
// upload, and Apple's nine designs.
func testCovers(canUpload, upload bool) services.PlaylistCovers {
	c := services.PlaylistCovers{
		Current:   services.CoverAuto,
		CanUpload: canUpload,
		Limits:    services.CoverLimits{MaxBytes: 20 << 20, MinEdge: 300, MaxMpx: 40},
		Options: []services.CoverOption{
			{ID: services.CoverAuto, Kind: "auto"},
			{ID: services.CoverNone, Kind: "none"},
		},
	}
	if upload {
		c.Options = append(c.Options, services.CoverOption{ID: services.CoverUpload, Kind: "upload"})
	}
	for _, p := range artwork.Patterns {
		c.Options = append(c.Options, services.CoverOption{ID: p, Kind: "pattern"})
	}
	return c
}

func (f *fakeAPI) Delete(_ context.Context, id string) error {
	f.note("Delete %s", id)
	return f.err
}

func (f *fakeAPI) Add(_ context.Context, id string, items []services.PlaylistItem) (services.PlaylistDetail, error) {
	f.note("Add %s %s", id, itemsText(items))
	f.wait()
	if f.err != nil {
		return services.PlaylistDetail{}, f.err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	d := f.details[id]
	if d.Playlist.ID == "" {
		d.Playlist.ID = id
	}
	return d, nil
}

func (f *fakeAPI) MoveTrack(_ context.Context, id string, from, to int, trackID string) (services.PlaylistDetail, error) {
	f.note("MoveTrack %s %d %d %s", id, from, to, trackID)
	f.wait()
	if f.err != nil {
		return services.PlaylistDetail{}, f.err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	d := withMove(f.details[id], from, to)
	f.details[id] = d
	return d, nil
}

func (f *fakeAPI) RemoveTracks(_ context.Context, id string, positions []int, trackIDs []string) (services.PlaylistDetail, error) {
	f.note("RemoveTracks %s %v %v", id, positions, trackIDs)
	f.wait()
	if f.err != nil {
		return services.PlaylistDetail{}, f.err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	d := withRemoved(f.details[id], positions)
	f.details[id] = d
	return d, nil
}

func (f *fakeAPI) MoveToFolder(_ context.Context, id, folderID string) error {
	f.note("MoveToFolder %s %q", id, folderID)
	if f.err != nil {
		return f.err
	}
	f.edit(func(pls []services.TreePlaylist) {
		last := -1
		for _, tp := range pls {
			if tp.FolderID == folderID {
				last = max(last, tp.Position)
			}
		}
		for i := range pls {
			if pls[i].Playlist.ID == id {
				pls[i].FolderID, pls[i].Position, pls[i].Order = folderID, last+1, 0
			}
		}
	})
	return nil
}

// ReorderPlaylist places the playlist as the service does: every playlist of
// its folder gets an order, the user's own first, then Apple's.
func (f *fakeAPI) ReorderPlaylist(_ context.Context, id, beforeID string) error {
	f.note("ReorderPlaylist %s %q", id, beforeID)
	if f.err != nil {
		return f.err
	}
	f.edit(func(pls []services.TreePlaylist) {
		var folder string
		for _, tp := range pls {
			if tp.Playlist.ID == id {
				folder = tp.FolderID
			}
		}
		var siblings []*services.TreePlaylist
		for i := range pls {
			if pls[i].FolderID == folder {
				siblings = append(siblings, &pls[i])
			}
		}
		slices.SortStableFunc(siblings, func(a, b *services.TreePlaylist) int {
			if (a.Order > 0) != (b.Order > 0) {
				return b.Order - a.Order
			}
			if a.Order != b.Order {
				return a.Order - b.Order
			}
			return a.Position - b.Position
		})
		var order []*services.TreePlaylist
		var moved *services.TreePlaylist
		for _, s := range siblings {
			if s.Playlist.ID == id {
				moved = s
			} else {
				order = append(order, s)
			}
		}
		at := len(order)
		if i := slices.IndexFunc(order, func(s *services.TreePlaylist) bool { return s.Playlist.ID == beforeID }); beforeID != "" && i >= 0 {
			at = i
		}
		order = slices.Insert(order, at, moved)
		for i, s := range order {
			s.Order = i + 1
		}
	})
	return nil
}

// edit changes a copy of the tree's playlists (the sidebar keeps what it
// derived until the slice is another one) and tells the sidebar.
func (f *fakeAPI) edit(change func([]services.TreePlaylist)) {
	f.mu.Lock()
	pls := slices.Clone(f.tree.Playlists)
	change(pls)
	f.tree.Playlists = pls
	changed := f.changed
	f.mu.Unlock()
	if changed != nil {
		changed()
	}
}

func (f *fakeAPI) CreateFolder(_ context.Context, name string) (services.PlaylistFolder, error) {
	f.note("CreateFolder %q", name)
	if f.err != nil {
		return services.PlaylistFolder{}, f.err
	}
	return services.PlaylistFolder{ID: "pf.created", Name: name}, nil
}

func (f *fakeAPI) RenameFolder(_ context.Context, id, name string) error {
	f.note("RenameFolder %s %q", id, name)
	return f.err
}

func (f *fakeAPI) DeleteFolder(_ context.Context, id string) error {
	f.note("DeleteFolder %s", id)
	return f.err
}

func (f *fakeAPI) Pins(context.Context) ([]services.Pin, error) {
	f.note("Pins")
	if err := f.readErr(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.pins), nil
}

func (f *fakeAPI) Pin(_ context.Context, id string) error {
	f.note("Pin %s", id)
	return f.err
}

func (f *fakeAPI) Unpin(_ context.Context, id string) error {
	f.note("Unpin %s", id)
	return f.err
}

func (f *fakeAPI) MovePin(_ context.Context, id, afterID string) error {
	f.note("MovePin %s after %q", id, afterID)
	return f.err
}

func (f *fakeAPI) SetPinAction(_ context.Context, id, action string) error {
	f.note("SetPinAction %s %s", id, action)
	return f.err
}

func (f *fakeAPI) PinTracks(_ context.Context, id string) ([]services.Song, error) {
	f.note("PinTracks %s", id)
	if f.err != nil {
		return nil, f.err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pinTracks[id], nil
}

// fakePlay is PlaybackService's play calls, noted.
type fakePlay struct {
	mu      sync.Mutex
	plays   []string
	shuffle bool
}

func (f *fakePlay) PlayItems(_ context.Context, refs []services.TrackRef, start int, from services.PlayFrom) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	ids := make([]string, len(refs))
	for i, r := range refs {
		ids[i] = r.ID
	}
	f.plays = append(f.plays, fmt.Sprintf("%v start=%d from=%s:%s", ids, start, from.Kind, from.ID))
	return nil
}

func (f *fakePlay) SetShuffle(on bool) {
	f.mu.Lock()
	f.shuffle = on
	f.mu.Unlock()
}

// The rest of the queue service: no test here queues or undoes.
func (f *fakePlay) PlayNext(context.Context, []services.TrackRef) error    { return nil }
func (f *fakePlay) Append(context.Context, []services.TrackRef) error      { return nil }
func (f *fakePlay) Insert(context.Context, int, []services.TrackRef) error { return nil }
func (f *fakePlay) UndoReplace(context.Context) (bool, error)              { return false, nil }

func (f *fakePlay) played() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.plays)
}

// testPlaylists builds the feature over the fakes on a bare uitest Env with
// a router at start and a prefs file of its own. p.init has run.
func testPlaylists(t *testing.T, start string) (*playlists, *fakeAPI, *fakePlay, *uitest.Harness, *ui.Router) {
	t.Helper()
	return testPlaylistsWith(t, start, uitest.Bare())
}

// testPlaylistsWith is testPlaylists over a harness built with opts (without
// Bare it has the artwork cache, so covers load).
func testPlaylistsWith(t *testing.T, start string, opts ...uitest.Option) (*playlists, *fakeAPI, *fakePlay, *uitest.Harness, *ui.Router) {
	t.Helper()
	h := uitest.New(t, opts...)
	router := ui.NewRouter(start)
	h.Env.Nav = router
	api, play := newFakeAPI(), &fakePlay{}
	h.Env.Queue = kit.NewQueueCommands(kit.QueueDeps{Svc: play, Play: h.Env.Play, Post: h.Env.Post})
	p := newPlaylists(h.Env, api, newPrefs(config.Sidebar{}, nil))
	p.init()
	return p, api, play, h, router
}

// song, treePlaylist and folder build test data.
func song(id, name, artist string) services.Song {
	return services.Song{ID: id, Source: services.SourceLibrary, CatalogID: "c" + id, Name: name, Artist: artist, DurationMs: 200_000, Playable: true}
}

func treePlaylist(id, name, folder string, position int, canEdit bool) services.TreePlaylist {
	return services.TreePlaylist{
		Playlist: services.Playlist{ID: id, Source: services.SourceLibrary, Name: name, CanEdit: canEdit, TrackCount: 3},
		FolderID: folder, Position: position, CanDelete: canEdit,
	}
}

func folder(id, name, parent string, position int) services.PlaylistFolder {
	return services.PlaylistFolder{ID: id, Name: name, ParentID: parent, Position: position}
}
