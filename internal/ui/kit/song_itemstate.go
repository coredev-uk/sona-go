package kit

import (
	"cmp"
	"context"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// ItemStateService is what the item state helpers ask of LibraryService
// (*services.LibraryService implements it).
type ItemStateService interface {
	States(ctx context.Context, refs []services.ItemRef) ([]services.ItemState, error)
	Favorite(ctx context.Context, r services.ItemRef, on bool) (services.ItemState, error)
	SuggestLess(ctx context.Context, r services.ItemRef, on bool) (services.ItemState, error)
	Remove(ctx context.Context, r services.ItemRef) (services.ItemState, error)
	Add(ctx context.Context, typ string, ids []string) error
}

// State kinds, Apple's catalogue types (v0.2.0's StateKind).
const (
	StateSongs       = "songs"
	StateAlbums      = "albums"
	StateArtists     = "artists"
	StatePlaylists   = "playlists"
	StateMusicVideos = "music-videos"
)

// StateItem is what the item DTOs (Song, Album, Artist, Playlist,
// MusicVideo) share.
type StateItem struct {
	ID        string
	Source    services.Source
	CatalogID string
	LibraryID string
}

// StateOfSong, StateOfAlbum and StateOfVideo name the item of a DTO.
func StateOfSong(s services.Song) StateItem {
	return StateItem{s.ID, s.Source, s.CatalogID, s.LibraryID}
}

// StateOfAlbum is the StateItem of an album.
func StateOfAlbum(a services.Album) StateItem {
	return StateItem{a.ID, a.Source, a.CatalogID, a.LibraryID}
}

// StateOfVideo is the StateItem of a music video.
func StateOfVideo(v services.MusicVideo) StateItem {
	return StateItem{v.ID, v.Source, v.CatalogID, v.LibraryID}
}

// ItemRefOf is the ItemRef LibraryService takes for an item.
func ItemRefOf(kind string, it StateItem) services.ItemRef {
	return services.ItemRef{Kind: kind, ID: it.ID, Source: it.Source, CatalogID: it.CatalogID, LibraryID: it.LibraryID}
}

// StateKey is the query key of an item's state (v0.2.0's keys.itemState):
// ["library","state",kind,id].
func StateKey(kind, id string) store.Key { return store.Key{"library", "state", kind, id} }

// membershipLists are the library lists to refresh when an item joins or
// leaves the library (v0.2.0's item-state.ts).
var membershipLists = []store.Key{
	{"library", "counts"},
	{"library", "songs"},
	{"library", "playlists"},
	{"library", "albums"},
	{"library", "artists"},
	{"library", "album"},
	{"library", "artist"},
	{"library", "recently-added"},
	{"library", "favorite-songs"},
	{"library", "music-videos"},
}

// stateStale is how long a state is fresh: Go caches Apple's answers for
// two minutes, the views refresh after one.
const stateStale = time.Minute

// stateBatchWait is how long loads gather into one States call.
const stateBatchWait = 16 * time.Millisecond

type stateAnswer struct {
	st  services.ItemState
	err error
}

type statePending struct {
	ref services.ItemRef
	ch  chan stateAnswer
}

// ItemStates is the library state and rating of the items a page shows, and
// the commands that change them (v0.2.0's shared/lib/item-state.ts and
// library-actions.ts): states load in batches (every load within a frame
// is one LibraryService.States call), changes show at once and are put
// back when they fail, and a toast says what failed. One per feature
// factory; Use, the buttons and the commands run on the main thread. The
// states live in the query cache, so what reads Use (or Query, InLibrary)
// inside a binding, a memo or a Show follows them: a change, an event of Go's
// and an answer all show where the item is shown.
type ItemStates struct {
	q   *store.Client
	api ItemStateService
	now func() time.Time // the clock of staleness: tests set it

	mu        sync.Mutex
	queue     []statePending
	scheduled bool

	// last is the state each item was last known in (loaded or changed),
	// under mu: the base of a change and what Load answers from. Writes to
	// the query cache (store.Set) happen under mu too, so a late answer can
	// never land after a newer write.
	last map[string]knownState
	// armed is the items whose state is asked again when it turns stale.
	armed map[string]bool
}

// knownState is a state, when it was learnt from Go (or written by a change)
// and how many writes (changes) the item has had: a load that began before a
// write must not replace it.
type knownState struct {
	st  services.ItemState
	at  time.Time
	gen uint64
}

// NewItemStates is the item states over a query client and LibraryService.
// The Poster is the caller's (Env.Post); store.Set asks for the frames
// itself, so it is not kept.
func NewItemStates(q *store.Client, _ store.Poster, api ItemStateService) *ItemStates {
	return &ItemStates{q: q, api: api, now: time.Now, last: map[string]knownState{}, armed: map[string]bool{}}
}

// load asks for one state, batched with every other made soon.
func (s *ItemStates) load(ctx context.Context, ref services.ItemRef) (services.ItemState, error) {
	ch := make(chan stateAnswer, 1)
	s.mu.Lock()
	s.queue = append(s.queue, statePending{ref, ch})
	if !s.scheduled {
		s.scheduled = true
		time.AfterFunc(stateBatchWait, s.flush)
	}
	s.mu.Unlock()
	select {
	case a := <-ch:
		return a.st, a.err
	case <-ctx.Done():
		return services.ItemState{}, ctx.Err()
	}
}

func (s *ItemStates) flush() {
	s.mu.Lock()
	batch := s.queue
	s.queue, s.scheduled = nil, false
	s.mu.Unlock()
	refs := make([]services.ItemRef, len(batch))
	for i, p := range batch {
		refs[i] = p.ref
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	states, err := s.api.States(ctx, refs)
	for i, p := range batch {
		switch {
		case err != nil:
			p.ch <- stateAnswer{err: err}
		case i >= len(states):
			p.ch <- stateAnswer{err: context.DeadlineExceeded}
		default:
			p.ch <- stateAnswer{st: states[i]}
		}
	}
}

func stateID(kind, id string) string { return kind + "/" + id }

// genOf is how many writes the item has had.
func (s *ItemStates) genOf(kind, id string) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last[stateID(kind, id)].gen
}

// write is a change's write of the item's state: it shows at once, and any
// load begun before it is outdated (a late answer is dropped, store.Set
// cancels the query fetch in flight).
func (s *ItemStates) write(kind, id string, st services.ItemState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st.Kind, st.ID = kind, id
	k := s.last[stateID(kind, id)]
	s.last[stateID(kind, id)] = knownState{st, s.now(), k.gen + 1}
	store.Set(s.q, StateKey(kind, id), st)
}

// Remember writes a state Go announced (the "library:item-state" event after
// a change made outside the UI, `sona like`): menus and headers show it at
// once, and a load begun before it is outdated. Main thread.
func (s *ItemStates) Remember(st services.ItemState) {
	if st.ID == "" {
		return
	}
	s.write(st.Kind, st.ID, st)
	// A like or dislike made outside the UI changes the favourites too.
	s.q.Invalidate(store.KeyLibraryFavourites)
}

// Follow subscribes the states to "library:item-state" and the lists to
// "library:changed" (a removal hides the item before Apple answers, and
// puts it back when Apple refuses): call it from a module's Init.
func (s *ItemStates) Follow(bus *store.Bus) {
	store.On(bus, services.EventItemState, s.Remember)
	store.On(bus, services.EventLibraryChanged, func(services.LibraryChanged) {
		s.q.Invalidate(membershipLists...)
	})
}

// learn records what Go answered to a load begun when the item had gen
// writes, and writes it to the query cache, unless the item was written
// since: then the newer state stays, and learn returns it (ok false).
func (s *ItemStates) learn(kind, id string, st services.ItemState, gen uint64, set bool) (cur services.ItemState, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := stateID(kind, id)
	k := s.last[key]
	if k.gen != gen {
		return k.st, false
	}
	s.last[key] = knownState{st, s.now(), gen}
	if set {
		store.Set(s.q, StateKey(kind, id), st)
	}
	return st, true
}

// known is the state learnt within the stale time.
func (s *ItemStates) known(kind, id string) (services.ItemState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.last[stateID(kind, id)]
	return k.st, ok && s.now().Sub(k.at) < stateStale
}

// base is the state a change starts from: the last one learnt, however old,
// else what the item itself says.
func (s *ItemStates) base(kind string, it StateItem) (st services.ItemState, learnt bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k, ok := s.last[stateID(kind, it.ID)]; ok && !k.at.IsZero() {
		return k.st, true
	}
	return services.ItemState{Kind: kind, ID: it.ID, InLibrary: it.Source == services.SourceLibrary, LibraryID: it.LibraryID}, false
}

// forget drops what is known of an item (a change failed with nothing to go
// back to); it counts as a write.
func (s *ItemStates) forget(kind, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.last[stateID(kind, id)]
	s.last[stateID(kind, id)] = knownState{gen: k.gen + 1}
}

// adopt notes a state the query cache holds that this layer did not fetch
// (an event's payload, Set elsewhere): it is fresh now, and Load answers
// with it.
func (s *ItemStates) adopt(kind, itemID string, st services.ItemState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := stateID(kind, itemID)
	if k, ok := s.last[id]; !ok || k.st != st || k.at.IsZero() {
		s.last[id] = knownState{st, s.now(), k.gen}
	}
}

// refreshLater has the state asked again once it turns stale (v0.2.0's
// STALE_MS), even while the item stays on screen: a view runs once and reads
// the state when it changes, so nothing would ask again. The refetch
// happens only for a state a view still reads (Invalidate leaves the others
// to the next read); its answer wakes the reader, which arms the next one.
func (s *ItemStates) refreshLater(kind, itemID string) {
	id := stateID(kind, itemID)
	s.mu.Lock()
	if s.armed[id] {
		s.mu.Unlock()
		return
	}
	s.armed[id] = true
	s.mu.Unlock()
	time.AfterFunc(stateStale, func() {
		s.mu.Lock()
		delete(s.armed, id)
		s.mu.Unlock()
		s.q.Invalidate(StateKey(kind, itemID))
	})
}

// StateOfArtist and StateOfPlaylist are the StateItem of those DTOs.
func StateOfArtist(a services.Artist) StateItem {
	return StateItem{a.ID, a.Source, a.CatalogID, a.LibraryID}
}

// StateOfPlaylist is the StateItem of a playlist.
func StateOfPlaylist(p services.Playlist) StateItem {
	return StateItem{p.ID, p.Source, p.CatalogID, p.LibraryID}
}

// Load is an item's state for a command (a menu): the one last known, else
// asked of Go, batched with every other load of the frame. ok is false when
// it cannot be had. Safe from any goroutine.
func (s *ItemStates) Load(ctx context.Context, kind string, it StateItem) (services.ItemState, bool) {
	if it.ID == "" {
		return services.ItemState{}, false
	}
	if st, ok := s.known(kind, it.ID); ok {
		return st, true
	}
	gen := s.genOf(kind, it.ID)
	st, err := s.load(ctx, ItemRefOf(kind, it))
	if err != nil {
		return services.ItemState{}, false
	}
	// An answer to a load begun before a change is outdated: the change's
	// state stays (v0.2.0 cancels the queries before an optimistic write).
	cur, _ := s.learn(kind, it.ID, st, gen, true)
	return cur, true
}

// Use is an item's library state and rating; no data while it loads, and
// never loaded for an item without an ID. It is followed: read it in a
// binding, a memo or a Show (Query keeps it in a memo), never in a handler.
func (s *ItemStates) Use(kind string, it StateItem) store.Result[services.ItemState] {
	if it.ID == "" {
		return store.Result[services.ItemState]{}
	}
	ref := ItemRefOf(kind, it)
	key := StateKey(kind, it.ID)
	r := store.Use(s.q, key, func(ctx context.Context) (services.ItemState, error) {
		gen := s.genOf(kind, it.ID)
		st, err := s.load(ctx, ref)
		if err == nil {
			s.learn(kind, it.ID, st, gen, false) // the query stores the answer itself
		}
		return st, err
	}, store.Options{Stale: stateStale})
	if r.HasData {
		s.adopt(kind, it.ID, r.Data)
		if !r.Fetching {
			s.refreshLater(kind, it.ID)
		}
	}
	return r
}

// Query is Use kept in a memo, made where it is called (a component's body, a
// Show branch, a For row): what reads the memo follows the state.
func (s *ItemStates) Query(kind string, it StateItem) *ui.Memo[store.Result[services.ItemState]] {
	return ui.NewMemoFunc(func() store.Result[services.ItemState] { return s.Use(kind, it) }, nil)
}

// failed toasts what failed and why.
func failedToast(what string, err error) {
	ToastErrorf(what, i18n.ErrorMessage(err))
}

// StateChange is a command that changes an item's state: a rating (the
// RatingAction values) or its removal from the library.
type StateChange string

// The changes besides ratings.
const ChangeRemove StateChange = "remove"

// ratingChange is the StateChange of a RatingAction.
func ratingChange(a RatingAction) StateChange { return StateChange(a) }

// ratingFailure is the toast of a failed change of subject.
func ratingFailure(ch StateChange, subject string) string {
	switch RatingAction(ch) {
	case RateFavorite:
		return i18n.T("Couldn't favourite {subject}", "subject", subject)
	case RateUnfavorite:
		return i18n.T("Couldn't undo favourite for {subject}", "subject", subject)
	case RateSuggestLess:
		return i18n.T("Couldn't suggest less of {subject}", "subject", subject)
	case RateUndoSuggestLess:
		return i18n.T("Couldn't undo suggest less for {subject}", "subject", subject)
	}
	return i18n.T("Couldn't remove {subject}", "subject", subject)
}

// Change changes an item's rating or removes it from the library: the new
// state shows at once, Go's answer replaces it, and a failure restores the
// old state and returns the error (no toast: Rate and the bulk commands
// say what failed). The lists a membership change touches are refreshed.
// Safe from any goroutine; it blocks for the call.
func (s *ItemStates) Change(ctx context.Context, kind string, it StateItem, ch StateChange) (services.ItemState, error) {
	key := StateKey(kind, it.ID)
	prev, learnt := s.base(kind, it)
	next := prev
	switch RatingAction(ch) {
	case RateFavorite:
		next.Rating = 1
	case RateSuggestLess:
		next.Rating = -1
	case RateUnfavorite, RateUndoSuggestLess:
		next.Rating = 0
	default:
		next.InLibrary, next.LibraryID = false, ""
	}
	s.write(kind, it.ID, next)
	ref := ItemRefOf(kind, it)
	var got services.ItemState
	var err error
	switch RatingAction(ch) {
	case RateFavorite, RateUnfavorite:
		got, err = s.api.Favorite(ctx, ref, ch == StateChange(RateFavorite))
	case RateSuggestLess, RateUndoSuggestLess:
		got, err = s.api.SuggestLess(ctx, ref, ch == StateChange(RateSuggestLess))
	default:
		got, err = s.api.Remove(ctx, ref)
	}
	if err != nil {
		if learnt {
			s.write(kind, it.ID, prev)
		} else {
			s.forget(kind, it.ID)
			s.q.Invalidate(key)
		}
		return services.ItemState{}, err
	}
	s.write(kind, it.ID, got)
	switch {
	case got.InLibrary != prev.InLibrary || ch == ChangeRemove:
		s.q.Invalidate(membershipLists...)
	case kind == StateSongs:
		s.q.Invalidate(store.KeyLibraryFavourites)
	}
	return got, nil
}

// Rate changes an item's rating from the main thread, with a toast naming
// what failed.
func (s *ItemStates) Rate(kind string, it StateItem, name string, a RatingAction) {
	if a == RateNone || it.ID == "" {
		return
	}
	go func() {
		if _, err := s.Change(context.Background(), kind, it, ratingChange(a)); err != nil {
			failedToast(ratingFailure(ratingChange(a), i18n.T("“{name}”", "name", name)), err)
		}
	}()
}

// KindedItem is one item of a bulk command, with its state kind.
type KindedItem struct {
	Kind string
	Item StateItem
}

// RateMany changes the rating of several items at once (each shows at
// once); one toast names how many failed, what being the items in words
// ("12 songs").
func (s *ItemStates) RateMany(items []KindedItem, a RatingAction, what string) {
	if a == RateNone || len(items) == 0 {
		return
	}
	go func() {
		var wg sync.WaitGroup
		errs := make([]error, len(items))
		for i, it := range items {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = s.Change(context.Background(), it.Kind, it.Item, ratingChange(a))
			}()
		}
		wg.Wait()
		failed := 0
		var first error
		for _, err := range errs {
			if err != nil {
				failed++
				if first == nil {
					first = err
				}
			}
		}
		if failed == 0 {
			return
		}
		subject := what
		if failed != len(items) {
			subject = i18n.T("{count} of {what}", "count", failed, "what", what)
		}
		failedToast(ratingFailure(ratingChange(a), subject), first)
	}()
}

// Add adds a catalogue item to the library, with a toast either way.
func (s *ItemStates) Add(kind string, it StateItem, name string) {
	s.add([]KindedItem{{kind, it}},
		i18n.T("Couldn't add “{name}” to your library", "name", name),
		i18n.T("Added “{name}” to your library", "name", name))
}

// AddMany adds catalogue items of several kinds to the library, one call
// per kind, with one toast naming them (what: "3 songs").
func (s *ItemStates) AddMany(items []KindedItem, what string) {
	s.add(items,
		i18n.T("Couldn't add {what} to your library", "what", what),
		i18n.T("Added {what} to your library", "what", what))
}

// add adds the items, one call per kind; failTitle and doneTitle are the
// toasts.
func (s *ItemStates) add(items []KindedItem, failTitle, doneTitle string) {
	if len(items) == 0 {
		return
	}
	go func() {
		byKind := map[string][]StateItem{}
		var kinds []string
		for _, it := range items {
			if _, ok := byKind[it.Kind]; !ok {
				kinds = append(kinds, it.Kind)
			}
			byKind[it.Kind] = append(byKind[it.Kind], it.Item)
		}
		for _, kind := range kinds {
			list := byKind[kind]
			ids := make([]string, len(list))
			for i, it := range list {
				ids[i] = cmp.Or(it.CatalogID, it.ID)
			}
			if err := s.api.Add(context.Background(), kind, ids); err != nil {
				failedToast(failTitle, err)
				return
			}
			for _, it := range list {
				if st, ok := s.known(kind, it.ID); ok {
					st.InLibrary = true
					s.write(kind, it.ID, st)
				}
				s.q.Invalidate(StateKey(kind, it.ID))
			}
		}
		s.q.Invalidate(membershipLists...)
		ShowToast(ToastSpec{Title: doneTitle})
	}()
}

// removeNote is what else a removal takes with it.
func removeNote(kind string) string {
	switch kind {
	case StateAlbums:
		return i18n.T("Its songs leave your library and any playlists they're in.")
	case StateArtists:
		return i18n.T("Their albums and songs leave your library too.")
	default:
		return i18n.T("It also leaves any playlists it's in.")
	}
}

// Remove asks, then deletes an item from the library, with a toast either
// way. The question is Confirm's: the shell hosts it. Main thread only.
func (s *ItemStates) Remove(kind string, it StateItem, name string) {
	Confirm(ConfirmOptions{
		Title:        i18n.T("Delete “{name}” From Your Library?", "name", name),
		Body:         removeNote(kind),
		ConfirmLabel: i18n.T("Delete"),
		Destructive:  true,
	}, func(ok bool) {
		if !ok {
			return
		}
		go func() {
			if _, err := s.Change(context.Background(), kind, it, ChangeRemove); err != nil {
				failedToast(i18n.T("Couldn't delete “{name}”", "name", name), err)
				return
			}
			ShowToast(ToastSpec{Title: i18n.T("Deleted “{name}” from your library", "name", name)})
		}()
	})
}

// RemoveMany asks once, then deletes several items from the library, with
// one toast (what: "3 songs").
func (s *ItemStates) RemoveMany(items []KindedItem, what string) {
	if len(items) == 0 {
		return
	}
	Confirm(ConfirmOptions{
		Title:        i18n.T("Delete {what} From Your Library?", "what", what),
		Body:         i18n.T("They also leave any playlists they're in."),
		ConfirmLabel: i18n.T("Delete"),
		Destructive:  true,
	}, func(ok bool) {
		if !ok {
			return
		}
		go func() {
			var wg sync.WaitGroup
			errs := make([]error, len(items))
			for i, it := range items {
				wg.Add(1)
				go func() {
					defer wg.Done()
					_, errs[i] = s.Change(context.Background(), it.Kind, it.Item, ChangeRemove)
				}()
			}
			wg.Wait()
			for _, err := range errs {
				if err != nil {
					failedToast(i18n.T("Couldn't delete {what}", "what", what), err)
					return
				}
			}
			ShowToast(ToastSpec{Title: i18n.T("Deleted {what} from your library", "what", what)})
		}()
	})
}

// LibraryButton is the header's library control of an item: Add, or "In
// library" which asks to delete (v0.2.0's LibraryButton over useItemState).
// addLabel replaces "Add" ("Pre-add").
func (s *ItemStates) LibraryButton(kind string, it StateItem, name, addLabel string) {
	s.LibraryButtonWith(kind, it, name, LibraryOpts{AddLabel: addLabel})
}

// InLibrary reports whether an item is in the library: its batched state, or
// until that arrives, whether it is a library item.
func (s *ItemStates) InLibrary(kind string, it StateItem) bool {
	if st := s.Use(kind, it); st.HasData {
		return st.Data.InLibrary
	}
	return it.Source == services.SourceLibrary
}

// LibraryButtonWith is LibraryButton with the look of its labels and its
// weight in o (AddLabel, DoneLabel, Lead); the item's state fills in the rest.
// The button is made once and follows the item's state.
func (s *ItemStates) LibraryButtonWith(kind string, it StateItem, name string, o LibraryOpts) {
	q := s.Query(kind, it)
	o.Name, o.Playlist = name, kind == StatePlaylists
	o.InLibrary = func() bool {
		if st := q.Get(); st.HasData {
			return st.Data.InLibrary
		}
		return it.Source == services.SourceLibrary
	}
	o.Pending = func() bool { return !q.Get().HasData }
	LibraryButton(o, func(a LibraryAction) {
		switch a {
		case LibraryAdd:
			s.Add(kind, it, name)
		case LibraryRemove:
			s.Remove(kind, it, name)
		}
	})
}

// RatingButtons is the header's Favourite and Suggest Less of an item
// (v0.2.0's RatingButtons over useItemState), made once; they follow the
// item's state.
func (s *ItemStates) RatingButtons(kind string, it StateItem, name string) {
	q := s.Query(kind, it)
	RatingButtons(RatingOpts{
		Name:    name,
		Rating:  func() int { return q.Get().Data.Rating },
		Pending: func() bool { return !q.Get().HasData },
	}, func(a RatingAction) { s.Rate(kind, it, name, a) })
}
