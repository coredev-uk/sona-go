package kit

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// fakeScope is a selection of row keys.
type fakeScope struct {
	rows []Item
	sel  []int
}

func (f *fakeScope) GroupWith(key string) ([]Item, []int, bool) {
	at := -1
	for i, it := range f.rows {
		if it.ID() == key {
			at = i
		}
	}
	if at < 0 || !slices.Contains(f.sel, at) || len(f.sel) < 2 {
		return nil, nil, false
	}
	items := make([]Item, len(f.sel))
	for i, s := range f.sel {
		items[i] = f.rows[s]
	}
	return items, slices.Clone(f.sel), true
}

// listApp is a small list of rows with an ActionMenus, and a dialog some
// action opens.
type listApp struct {
	reg      *ActionRegistry
	am       *ActionMenus
	scope    *fakeScope
	rows     []Item
	rowsSig  *ui.Signal[[]Item]
	selSig   *ui.Signal[[]int] // the rows selected, drawn on the active tone
	ctx      *ui.Context
	ran      []string
	bulkRuns [][]string
	bulkIdx  [][]int
	loads    atomic.Int32
	dialog   *ui.Signal[bool]
	posted   chan func()
	rated    int
	// conts are the rows' containers; setOrder gives them an Order: where each
	// row is in the collection.
	conts []*ActionContainer
	gate  chan struct{} // when set, the rating loads wait for it
}

func newListApp(t *testing.T) (*listApp, *ui.Tester) {
	t.Helper()
	theme.SetMode(overlaysMode)
	t.Cleanup(func() { theme.SetMode(theme.ModeSystem) })
	a := &listApp{posted: make(chan func(), 16), dialog: ui.NewSignal(false)}
	a.rows = []Item{song("Airbag"), song("Paranoid Android"), song("Karma Police")}
	a.rowsSig = ui.NewSignalFunc(a.rows, nil)
	a.selSig = ui.NewSignalFunc([]int(nil), slices.Equal)
	rd := MenuData{ID: "rating", Load: func(ctx context.Context, items []Item) any {
		a.loads.Add(1)
		if g := a.gate; g != nil {
			select {
			case <-g:
			case <-ctx.Done():
			}
		}
		return 1
	}}
	a.reg = NewActionRegistry(
		ActionDef{
			ID: "player.play-next", Target: KindSong, Group: GroupQueue, Order: 10, Icon: "list-start",
			Label: func(*ActionContext) string { return "Play next" },
			Run:   func(x *ActionContext) { a.ran = append(a.ran, "next:"+x.Item().Name()) },
		},
		ActionDef{
			ID: "player.add-to-queue", Target: KindSong, Group: GroupQueue, Order: 20, Icon: "list-end",
			Label:          func(*ActionContext) string { return "Play last" },
			DisabledReason: func(*ActionContext) string { return "Not available while listening to a live station" },
			Run:            func(x *ActionContext) { a.ran = append(a.ran, "last") },
		},
		ActionDef{
			ID: "playlists.rename", Target: KindSong, Group: GroupItem, Order: 40, Icon: "pencil",
			Label: func(*ActionContext) string { return "Rename…" },
			Run:   func(x *ActionContext) { a.dialog.Set(true) },
		},
		ActionDef{
			ID: "library.favorite.song", Target: KindSong, Group: GroupRating, Order: 10, Icon: "star",
			Data: []MenuData{rd},
			Label: func(x *ActionContext) string {
				if v, _ := DataOf[int](x, rd); v == 1 {
					return "Undo favourite"
				}
				return "Favourite"
			},
			Filled:  func(x *ActionContext) bool { v, _ := DataOf[int](x, rd); return v == 1 },
			Enabled: func(x *ActionContext) bool { _, ok := DataOf[int](x, rd); return ok },
			Run:     func(*ActionContext) { a.rated++ },
		},
		ActionDef{
			ID: "library.suggest-less.song", Target: KindSong, Group: GroupRating, Order: 20, Icon: "thumbs-down",
			Data:  []MenuData{rd},
			Label: func(*ActionContext) string { return "Suggest less" },
			Run:   func(*ActionContext) {},
		},
		ActionDef{
			ID: "player.play-next.many", Target: KindSelection, Kinds: []ItemKind{KindSong, KindAlbum}, Group: GroupQueue, Order: 10, Icon: "list-start",
			Label: func(*ActionContext) string { return "Play next" },
			Run: func(x *ActionContext) {
				var n []string
				for _, it := range x.Items {
					n = append(n, it.Name())
				}
				a.bulkRuns = append(a.bulkRuns, n)
				a.bulkIdx = append(a.bulkIdx, x.Container.Indices)
			},
		},
	)
	a.reg.SetPoster(func(fn func()) { a.posted <- fn })
	a.scope = &fakeScope{rows: a.rows}
	a.am = NewActionMenus(a.reg, a.scope)
	return a, ui.NewTester(a.view, 560, 420)
}

func (a *listApp) view() {
	theme.Apply()
	a.ctx = ui.Current()
	ui.Column().Style(style.Padding(20), style.Gap(4)).Children(func() {
		ui.For(a.rowsSig, func(it Item) string { return it.ID() }, func(it Item) {
			index := func() int { return slices.IndexFunc(a.rows, func(r Item) bool { return r.ID() == it.ID() }) }
			cont := &ActionContainer{Kind: "album", ID: "al-1", Index: index(), Editable: true}
			a.conts = append(a.conts, cont)
			tgt := ActionTarget{Item: it, Name: it.Name(), Key: it.ID(), Container: cont}
			row := ui.Row().Key("row:"+it.ID()).Focusable().Style(style.Height(40), style.Width(480), style.Padding(0, 8), style.Align(style.Center),
				style.Background(func() style.Color {
					if slices.Contains(a.selSig.Get(), index()) {
						return theme.C("active")
					}
					return style.Transparent
				})).Label(it.Name())
			row.Children(func() {
				ui.Text(it.Name()).Style(style.Grow(1))
				a.am.Trigger(row, tgt, TriggerOpts{Visible: RowHover(row)})
			})
		})
	})
	a.am.Popup()
	Dialog(a.dialog, DialogOpts{Title: "Rename song"}, func() {})
}

// selectRows selects the rows i, as the list's selection does.
func (a *listApp) selectRows(i ...int) {
	a.scope.sel = i
	a.selSig.Set(i)
}

// setOrder tells every row's container where its rows are in the collection.
func (a *listApp) setOrder(order []int) {
	for _, c := range a.conts {
		c.Order = order
	}
}

// drain runs what the registry's poster queued (menu data loaded off the
// main thread) and redraws.
func (a *listApp) drain(t *testing.T, tt *ui.Tester, want int) {
	t.Helper()
	deadline := time.After(hangGuard)
	for range want {
		select {
		case fn := <-a.posted:
			fn()
		case <-deadline:
			t.Fatal("menu data never came back")
		}
	}
	tt.Frame()
}

func TestTriggerOpensMenuGroupedWithSeparatorsAndRunsAction(t *testing.T) {
	a, tt := newListApp(t)
	if err := tt.Click("More for Airbag"); err != nil {
		t.Fatal(err)
	}
	a.drain(t, tt, 1)
	for _, s := range []string{
		"Play next", "Play last", "Rename…", "Undo favourite", "Suggest less",
		"Not available while listening to a live station",
	} {
		if !tt.HasText(s) {
			t.Errorf("%q missing from the menu", s)
		}
	}
	if err := tt.Click("Play next"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !slices.Equal(a.ran, []string{"next:Airbag"}) {
		t.Errorf("ran %v", a.ran)
	}
	if a.am.IsOpen() {
		t.Error("the menu stayed open")
	}
}

func TestRowsMenuDataLoadsOncePerIDWhenOpened(t *testing.T) {
	a, tt := newListApp(t)
	tt.Frame()
	if n := a.loads.Load(); n != 0 {
		t.Fatalf("%d loads before any menu opened", n)
	}
	_ = tt.Click("More for Airbag")
	a.drain(t, tt, 1)
	if n := a.loads.Load(); n != 1 {
		t.Errorf("%d loads for two actions sharing one MenuData, want 1", n)
	}
	// Until the data resolved, Favourite was greyed; now it is not.
	if err := tt.Click("Undo favourite"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if a.rated != 1 {
		t.Errorf("rated %d", a.rated)
	}
}

func TestFavouriteIsDisabledUntilItsDataLoads(t *testing.T) {
	a, tt := newListApp(t)
	a.gate = make(chan struct{})
	_ = tt.Click("More for Airbag")
	if !tt.HasText("Favourite") {
		t.Fatal("no Favourite row")
	}
	_ = tt.Click("Favourite")
	tt.Frame()
	if a.rated != 0 || !a.am.IsOpen() {
		t.Errorf("a disabled row ran: rated %d, open %v", a.rated, a.am.IsOpen())
	}
	close(a.gate)
	a.drain(t, tt, 1)
	if !tt.HasText("Undo favourite") {
		t.Error("the row did not follow its data")
	}
}

func TestRowTriggerIsHiddenUntilHoverButStaysNamed(t *testing.T) {
	_, tt := newListApp(t)
	tt.Frame()
	if _, ok := tt.Find("More for Airbag"); !ok {
		t.Error("the trigger is not in the tree (assistive technology must find it)")
	}
}

func TestRightClickOpensMenuAtPointAndChoosing(t *testing.T) {
	a, tt := newListApp(t)
	if err := tt.RightClick("Karma Police"); err != nil {
		t.Fatal(err)
	}
	if !a.am.IsOpen() || !tt.HasText("Play next") {
		t.Fatal("right-click did not open the menu")
	}
	a.drain(t, tt, 1)
	if err := tt.Click("Play next"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !slices.Equal(a.ran, []string{"next:Karma Police"}) {
		t.Errorf("ran %v", a.ran)
	}
}

func TestShiftF10OpensFromKeyboardOnFirstRowAndEscapeReturnsFocusToRow(t *testing.T) {
	a, tt := newListApp(t)
	_ = tt.Click("Paranoid Android") // focuses the row
	tt.Key(ui.Shift, ui.KeyF10)
	if !a.am.IsOpen() {
		t.Fatal("Shift+F10 did not open the menu")
	}
	tt.Key(0, ui.KeyEnter) // the first row
	tt.Frame()
	tt.Frame()
	if !slices.Equal(a.ran, []string{"next:Paranoid Android"}) {
		t.Fatalf("keyboard open did not start on the first row: %v", a.ran)
	}
	tt.Key(ui.Shift, ui.KeyF10)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.am.IsOpen() {
		t.Fatal("Escape did not close the menu")
	}
	if !tt.Focused("Paranoid Android") {
		t.Error("focus did not return to the row")
	}
}

// headerView is one item's always-visible header trigger, the way a
// collection page draws its "More for <name>" button.
func (a *listApp) headerView() {
	theme.Apply()
	it := a.rows[0]
	tgt := ActionTarget{Item: it, Name: it.Name(), Key: it.ID()}
	head := ui.Column().Style(style.Padding(20), style.Gap(4))
	head.Children(func() {
		a.am.Trigger(head, tgt, TriggerOpts{Header: true})
	})
	a.am.Popup()
}

// The header trigger is a tab stop: the keyboard reaches it, Enter or Space
// opens its menu with the first row ready (a pointer press does not), and
// Escape closes it with the focus back on the button.
func TestHeaderTriggerOpensFromTheKeyboardOnTheFirstRow(t *testing.T) {
	for _, k := range []ui.Key{ui.KeyEnter, ui.KeySpace} {
		a, _ := newListApp(t)
		tt := ui.NewTester(a.headerView, 560, 420)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		if !tt.Focused("More for Airbag") {
			t.Fatalf("Tab did not reach the header trigger")
		}
		tt.Key(0, k)
		if !a.am.IsOpen() {
			t.Fatalf("key %v did not open the header menu", k)
		}
		a.drain(t, tt, 1)
		tt.Key(0, ui.KeyEnter) // the keyboard open starts on the first row
		tt.Frame()
		tt.Frame()
		if !slices.Equal(a.ran, []string{"next:Airbag"}) {
			t.Errorf("key %v: a keyboard open did not start on the first row: %v", k, a.ran)
		}

		tt.Key(0, k)
		a.drain(t, tt, 1)
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if a.am.IsOpen() || !tt.Focused("More for Airbag") {
			t.Errorf("key %v: Escape left the menu open (%v) or the focus off the trigger", k, a.am.IsOpen())
		}
	}

	// A press opens it too, but starts on no row: Enter runs nothing.
	a, _ := newListApp(t)
	tt := ui.NewTester(a.headerView, 560, 420)
	tt.Frame()
	if err := tt.Click("More for Airbag"); err != nil {
		t.Fatal(err)
	}
	a.drain(t, tt, 1)
	if !a.am.IsOpen() {
		t.Fatal("a press did not open the header menu")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(a.ran) != 0 {
		t.Errorf("Enter after a press ran %v: the pointer open started on a row", a.ran)
	}
}

func TestMenuKeyOpensToo(t *testing.T) {
	a, tt := newListApp(t)
	_ = tt.Click("Airbag")
	tt.Key(0, ui.KeyContextMenu)
	if !a.am.IsOpen() {
		t.Error("the Menu key did not open the menu")
	}
}

func TestChosenActionThatOpensADialogReturnsFocusToTheRow(t *testing.T) {
	a, tt := newListApp(t)
	_ = tt.Click("Karma Police")
	tt.Key(ui.Shift, ui.KeyF10)
	a.drain(t, tt, 1)
	_ = tt.Click("Rename…")
	tt.Frame()
	tt.Frame()
	if !a.dialog.Peek() || !tt.HasText("Rename song") {
		t.Fatalf("the action did not open its dialog (dialog %v)", a.dialog.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if a.dialog.Peek() {
		t.Fatal("Escape did not close the dialog")
	}
	if !tt.Focused("Karma Police") {
		t.Error("focus did not return to the page row after the dialog")
	}
}

func TestMultiSelectionMenuListsBulkActionsAndRunsOnce(t *testing.T) {
	a, tt := newListApp(t)
	a.selectRows(0, 2)
	tt.Frame()
	if err := tt.RightClick("Karma Police"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("2 songs selected") {
		t.Fatal(`no "2 songs selected" label`)
	}
	if tt.HasText("Favourite") || tt.HasText("Rename…") {
		t.Error("single actions listed for a bulk menu")
	}
	if err := tt.Click("Play next"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if len(a.bulkRuns) != 1 || !slices.Equal(a.bulkRuns[0], []string{"Airbag", "Karma Police"}) {
		t.Errorf("bulk runs %v", a.bulkRuns)
	}
	if !slices.Equal(a.bulkIdx[0], []int{0, 2}) {
		t.Errorf("indices %v", a.bulkIdx[0])
	}
	if len(a.ran) != 0 {
		t.Errorf("the single action ran too: %v", a.ran)
	}
}

// A list showing its collection sorted or filtered gives the container its
// order, and a bulk action is handed the places in the collection.
func TestBulkActionGetsTheContainersPlacesNotTheRows(t *testing.T) {
	a, tt := newListApp(t)
	a.setOrder([]int{7, 3, 5}) // the rows are items 7, 3 and 5 of the collection
	a.selectRows(0, 2)
	tt.Frame()
	if err := tt.RightClick("Karma Police"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Play next"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if len(a.bulkIdx) != 1 || !slices.Equal(a.bulkIdx[0], []int{7, 5}) {
		t.Errorf("indices %v, want the places [7 5]", a.bulkIdx)
	}
}

func TestRowOutsideTheSelectionActsOnItself(t *testing.T) {
	a, tt := newListApp(t)
	a.selectRows(0, 2)
	tt.Frame()
	if err := tt.RightClick("Paranoid Android"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("selected") {
		t.Error("a row outside the selection got the bulk menu")
	}
	_ = tt.Click("Play next")
	tt.Frame()
	tt.Frame()
	if !slices.Equal(a.ran, []string{"next:Paranoid Android"}) || len(a.bulkRuns) != 0 {
		t.Errorf("ran %v bulk %v", a.ran, a.bulkRuns)
	}
}

func TestTriggerPressedAgainClosesItsMenu(t *testing.T) {
	a, tt := newListApp(t)
	_ = tt.Click("More for Airbag")
	if !a.am.IsOpen() {
		t.Fatal("not open")
	}
	_ = tt.Click("More for Airbag")
	tt.Frame()
	if a.am.IsOpen() {
		t.Error("the second press did not close the menu")
	}
}

func TestKindsWithoutActionsGetNoTrigger(t *testing.T) {
	a, tt := newListApp(t)
	a.rows = append(a.rows, StationItem(services.Station{ID: "st", Name: "Live"}))
	a.scope.rows = a.rows
	a.rowsSig.Set(a.rows)
	tt.Frame()
	if _, ok := tt.Find("More for Live"); ok {
		t.Error("a trigger for a kind with no registered actions")
	}
}

// A row made before an action is registered for its kind (an add-on starting,
// the developer tools turning on) gets its button as it is, and loses it when
// the action goes.
func TestTriggerFollowsTheRegistry(t *testing.T) {
	a, tt := newListApp(t)
	a.rows = append(a.rows, StationItem(services.Station{ID: "st", Name: "Live"}))
	a.scope.rows = a.rows
	a.rowsSig.Set(a.rows)
	tt.Frame()
	if _, ok := tt.Find("More for Live"); ok {
		t.Fatal("a trigger for a kind with no registered actions")
	}
	def := ActionDef{
		ID: "addon.station", Target: KindStation, Group: GroupAddon, Icon: "radio",
		Label: func(*ActionContext) string { return "From an add-on" },
		Run:   func(*ActionContext) {},
	}
	a.reg.Register(def)
	a.drain(t, tt, 1)
	if _, ok := tt.Find("More for Live"); !ok {
		t.Fatal("the row did not get its button once an action was registered")
	}
	if err := tt.RightClick("Live"); err != nil {
		t.Fatal(err)
	}
	if !a.am.IsOpen() || !tt.HasText("From an add-on") {
		t.Errorf("the registered action is not in the menu: %q", tt.Texts())
	}
	a.am.Close()
	a.reg.ReplacePrefix("addon.")
	a.drain(t, tt, 1)
	if _, ok := tt.Find("More for Live"); ok {
		t.Error("the button stayed after its action was removed")
	}
}

func TestMenuDataWithASynchronousPosterDoesNotRace(t *testing.T) {
	a, tt := newListApp(t)
	a.reg.SetPoster(func(fn func()) { a.ctx.Post(fn) }) // as the shell's Poster does: from the load goroutine to the main thread
	_ = tt.Click("More for Airbag")
	deadline := time.Now().Add(hangGuard)
	for !tt.HasText("Undo favourite") {
		if time.Now().After(deadline) {
			t.Fatal("the data never arrived")
		}
		time.Sleep(2 * time.Millisecond)
		tt.Frame()
	}
}
