// Package access reads what assistive technology sees of a ui.Tester window:
// the roles, names and states of the tree, and the Tab stops on it. It lives
// beside uitest, not in it, so that the kit's own tests (which uitest
// imports) can use it.
package access

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unsafe" // for go:linkname, and the tree treeHook returns

	"github.com/egoist/mygo/ui"
)

// What assistive technology sees of a window, read from a ui.Tester: the
// tree MyGo describes for it (roles, names, states), as its backends get it,
// with the nodes' actions, states and controlled IDs that Tester.AccessAll
// leaves out (treeHook).
//
// Nested controls (controls inside an element MyGo reads as one piece) are
// found on the engine's nodes, which it reads by field name through
// reflection (e, nodes, ext, styles): MyGo is pinned exactly, and
// TestPinnedMyGo fails at once on a bump so that the constants below (the
// order of internal/platform's states and actions, the node flags and kinds
// of ui/node.go, the roles of ui/access.go) are re-checked; the canaries in
// access_test.go check them against what the engine builds.

// State is a bit of a node's states.
type State uint32

// The states of a node, in MyGo's order (internal/platform.AccessStates).
const (
	Focusable State = 1 << iota
	Disabled
	Checked
	Mixed
	Selected
	Expanded
	Multiline
	Password
	ReadOnly
	Selectable
	Offscreen
	Multiselectable
	Segment
	Search
	Invalid
	SortAscending
	SortDescending
	Expandable
	Vertical
	Busy
	SortOther
	Horizontal
)

// Action is an action assistive technology can ask of a node.
type Action uint16

// The actions of a node, in MyGo's order (internal/platform.AccessActions).
const (
	Press Action = 1 << iota
	Focus
	Increment
	Decrement
	SetValue
	ScrollIntoView
	Expand
	ScrollUp
	ScrollDown
	ScrollLeft
	ScrollRight
	LongPress
)

// Node is an element of the tree assistive technology reads.
type Node struct {
	// Index is the node's place in Tree.Nodes; Parent its parent's, -1 at the top.
	Index, Parent int
	ID            uint64
	// Role is MyGo's role (ui.RoleButton, ui.RoleLink …).
	Role                      ui.AccessRole
	Label, Value, Description string
	States                    State
	Actions                   Action
	Level, PosInSet, SetSize  int
	// RowCount and ColCount are how many rows and columns a table, grid or
	// tree grid says it has, built or not (aria-rowcount, aria-colcount);
	// RowIndex and ColIndex the place of a row or a cell among them, from
	// 1, header rows counted (aria-rowindex, aria-colindex). 0 when not
	// given.
	RowCount, ColCount, RowIndex, ColIndex int
	Min, Max, Now                          float64
	// Current is the kind of current item the node is (aria-current),
	// ui.CurrentNone for none; HasPopup the kind of popup it opens
	// (aria-haspopup), ui.PopupNone for none.
	Current  ui.AccessCurrent
	HasPopup ui.Popup
	// Controls are the IDs of the nodes it controls (aria-controls).
	Controls []uint64
}

// Has reports whether every state in s is set.
func (n Node) Has(s State) bool { return n.States&s == s }

// Can reports whether assistive technology can ask the node for a.
func (n Node) Can(a Action) bool { return n.Actions&a == a }

func (n Node) String() string {
	return fmt.Sprintf("%s %q", roleName(n.Role), n.Label)
}

// Tree is the nodes assistive technology reads, parents before children.
type Tree struct {
	Nodes []Node
	// Focus is the node with the keyboard focus: nil for none, and for a
	// focused element assistive technology cannot see (inside a button, a
	// link, or any element it reads as one piece).
	Focus *Node
	// FocusID is the focused element's ID, 0 when the window has no focus.
	FocusID uint64
	// Announcements are what the frame asked screen readers to read.
	Announcements []string
}

// Read asks for the accessibility tree, draws a frame and reads it.
func Read(t testing.TB, tt *ui.Tester) Tree {
	t.Helper()
	tree, err := readTree(tt)
	if err != nil {
		t.Fatalf("access.Read: %v", err)
	}
	return tree
}

// treeHook is the hook MyGo's own tests read a Tester's tree through
// (internal/uihook.Tree, set as a Tester is made): it returns the
// *platform.AccessTree the backends get. The type cannot be named outside
// MyGo, so the pointer is untyped here and treeOf reads it by field name.
//
//go:linkname treeHook github.com/egoist/mygo/internal/uihook.Tree
var treeHook func(tester any) unsafe.Pointer

// treeOf is the tree of tt's window, a platform.AccessTree.
func treeOf(tt *ui.Tester, eng engine) (reflect.Value, error) {
	// The engine keeps the last tree it told in a field of the type.
	told := eng.v.FieldByName("accessTold")
	if !told.IsValid() || told.Kind() != reflect.Pointer {
		return reflect.Value{}, fmt.Errorf("the engine has no field accessTold any more")
	}
	if treeHook == nil {
		return reflect.Value{}, fmt.Errorf("MyGo's internal/uihook.Tree is not set")
	}
	p := treeHook(tt)
	if p == nil {
		return reflect.Value{}, fmt.Errorf("no accessibility tree after a frame")
	}
	return reflect.NewAt(told.Type().Elem(), p).Elem(), nil
}

// field is the field of v called name, a T. It panics when MyGo renames or
// retypes the field, which TestReadSeesTheTree meets first.
func field[T any](v reflect.Value, name string) T { return v.FieldByName(name).Interface().(T) }

func readTree(tt *ui.Tester) (Tree, error) {
	tt.Frame()
	eng, err := engineOf(tt)
	if err != nil {
		return Tree{}, err
	}
	tree, err := treeOf(tt, eng)
	if err != nil {
		return Tree{}, err
	}
	var out Tree
	out.FocusID = field[uint64](tree, "Focus")
	nodes := tree.FieldByName("Nodes")
	for i := range nodes.Len() {
		v := nodes.Index(i)
		id, role := field[uint64](v, "ID"), field[ui.AccessRole](v, "Role")
		// A list box is a list to the platform and an option a list item;
		// the element's own role is what the app asked for.
		if r, ok := eng.role(id); ok && r >= ui.RoleOption {
			role = r
		}
		out.Nodes = append(out.Nodes, Node{
			Index:       i,
			Parent:      field[int](v, "Parent"),
			ID:          id,
			Role:        role,
			Label:       field[string](v, "Label"),
			Value:       field[string](v, "Value"),
			Description: field[string](v, "Description"),
			States:      State(v.FieldByName("States").Uint()),
			Actions:     Action(v.FieldByName("Actions").Uint()),
			Level:       field[int](v, "Level"),
			PosInSet:    field[int](v, "PosInSet"),
			SetSize:     field[int](v, "SetSize"),
			RowCount:    field[int](v, "RowCount"),
			ColCount:    field[int](v, "ColCount"),
			RowIndex:    field[int](v, "RowIndex"),
			ColIndex:    field[int](v, "ColIndex"),
			Min:         field[float64](v, "Min"),
			Max:         field[float64](v, "Max"),
			Now:         field[float64](v, "Now"),
			Current:     field[ui.AccessCurrent](v, "Current"),
			HasPopup:    field[ui.Popup](v, "HasPopup"),
			Controls:    field[[]uint64](v, "Controls"),
		})
	}
	if out.FocusID != 0 {
		for i := range out.Nodes {
			if out.Nodes[i].ID == out.FocusID {
				out.Focus = &out.Nodes[i]
			}
		}
	}
	out.Announcements = field[[]string](tree, "Announcements")
	return out, nil
}

// engine reads the unexported engine of a ui.Tester by field name.
type engine struct{ v reflect.Value }

func engineOf(tt *ui.Tester) (engine, error) {
	e := reflect.ValueOf(tt).Elem().FieldByName("e")
	if !e.IsValid() || e.Kind() != reflect.Pointer || e.IsNil() {
		return engine{}, fmt.Errorf("ui.Tester has no engine e any more")
	}
	e = e.Elem()
	for _, f := range []string{"nodes", "ext", "styles", "texts", "focused", "root"} {
		if !e.FieldByName(f).IsValid() {
			return engine{}, fmt.Errorf("the engine has no field %s any more", f)
		}
	}
	return engine{e}, nil
}

// node is the engine's record of element id (its fields flags, kind,
// parent, first, next, rstyle), the zero Value when there is none.
func (e engine) node(id uint64) reflect.Value {
	nodes := e.v.FieldByName("nodes")
	if id == 0 || id >= uint64(nodes.Len()) {
		return reflect.Value{}
	}
	return nodes.Index(int(id))
}

// ext is the side record of element id (nodeExt: label, role, ignore,
// accessHidden), the zero Value when it has none.
func (e engine) ext(id uint64) reflect.Value {
	ext := e.v.FieldByName("ext")
	if id == 0 || id >= uint64(ext.Len()) || ext.Index(int(id)).IsNil() {
		return reflect.Value{}
	}
	return ext.Index(int(id)).Elem()
}

// role is the role the app gave element id.
func (e engine) role(id uint64) (ui.AccessRole, bool) {
	x := e.ext(id)
	if !x.IsValid() {
		return 0, false
	}
	return ui.AccessRole(x.FieldByName("role").Uint()), true
}

// invisible reports whether the style of element id hides it (Invisible).
func (e engine) invisible(id uint64) bool {
	n := e.node(id)
	if !n.IsValid() {
		return false
	}
	list := e.v.FieldByName("styles").FieldByName("list")
	slot := int(n.FieldByName("rstyle").Uint() & styleSlotMask)
	return slot < list.Len() && list.Index(slot).FieldByName("Invisible").Bool()
}

// unseen reports whether assistive technology skips element id: it is hidden
// or going, invisible, or hidden from it.
func (e engine) unseen(id uint64) bool {
	n := e.node(id)
	if !n.IsValid() {
		return true
	}
	if n.FieldByName("flags").Uint()&(flagHidden|flagRemoved|flagExiting) != 0 || e.invisible(id) {
		return true
	}
	x := e.ext(id)
	return x.IsValid() && x.FieldByName("accessHidden").Bool()
}

func (e engine) kind(id uint64) uint64 { return e.node(id).FieldByName("kind").Uint() }

// children are the ids of the elements directly below id.
func (e engine) children(id uint64) []uint64 {
	var out []uint64
	for c := e.node(id).FieldByName("first").Uint(); c != 0; c = e.node(c).FieldByName("next").Uint() {
		out = append(out, c)
	}
	return out
}

// Find is the first node of role whose label is exactly label.
func (tr Tree) Find(role ui.AccessRole, label string) (Node, bool) {
	for _, n := range tr.Nodes {
		if n.Role == role && n.Label == label {
			return n, true
		}
	}
	return Node{}, false
}

// FindAll are the nodes of role whose label is exactly label.
func (tr Tree) FindAll(role ui.AccessRole, label string) []Node {
	var out []Node
	for _, n := range tr.Nodes {
		if n.Role == role && n.Label == label {
			out = append(out, n)
		}
	}
	return out
}

// Labelled are the nodes of role whose label starts with prefix.
func (tr Tree) Labelled(role ui.AccessRole, prefix string) []Node {
	var out []Node
	for _, n := range tr.Nodes {
		if n.Role == role && strings.HasPrefix(n.Label, prefix) {
			out = append(out, n)
		}
	}
	return out
}

// ControlledBy are the nodes n controls (aria-controls), in its order.
func (tr Tree) ControlledBy(n Node) []Node {
	var out []Node
	for _, id := range n.Controls {
		for _, m := range tr.Nodes {
			if m.ID == id {
				out = append(out, m)
				break
			}
		}
	}
	return out
}

// Roles are the nodes of role.
func (tr Tree) Roles(role ui.AccessRole) []Node {
	var out []Node
	for _, n := range tr.Nodes {
		if n.Role == role {
			out = append(out, n)
		}
	}
	return out
}

// Children are the nodes directly below n.
func (tr Tree) Children(n Node) []Node {
	var out []Node
	for _, c := range tr.Nodes[n.Index+1:] {
		if c.Parent == n.Index {
			out = append(out, c)
		}
	}
	return out
}

// Ancestors are the nodes above n, nearest first.
func (tr Tree) Ancestors(n Node) []Node {
	var out []Node
	for p := n.Parent; p >= 0; p = tr.Nodes[p].Parent {
		out = append(out, tr.Nodes[p])
	}
	return out
}

// Within reports whether n has an ancestor of role.
func (tr Tree) Within(n Node, role ui.AccessRole) bool {
	return slices.ContainsFunc(tr.Ancestors(n), func(a Node) bool { return a.Role == role })
}

// Dump is the tree as indented "role label [states]" lines.
func (tr Tree) Dump() string {
	var b strings.Builder
	depth := make([]int, len(tr.Nodes))
	for i, n := range tr.Nodes {
		if n.Parent >= 0 {
			depth[i] = depth[n.Parent] + 1
		}
		fmt.Fprintf(&b, "%s%s", strings.Repeat("  ", depth[i]), n)
		if n.States != 0 {
			fmt.Fprintf(&b, " %s", n.States)
		}
		if n.Value != "" {
			fmt.Fprintf(&b, " value=%q", n.Value)
		}
		if n.Description != "" {
			fmt.Fprintf(&b, " description=%q", n.Description)
		}
		if n.Level != 0 {
			fmt.Fprintf(&b, " level=%d", n.Level)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (s State) String() string {
	names := []string{"focusable", "disabled", "checked", "mixed", "selected", "expanded", "multiline", "password", "readonly", "selectable", "offscreen", "multiselectable", "segment", "search", "invalid", "ascending", "descending", "expandable", "vertical", "busy", "sorted", "horizontal"}
	var on []string
	for i, n := range names {
		if s&(1<<i) != 0 {
			on = append(on, n)
		}
	}
	return "[" + strings.Join(on, " ") + "]"
}

func roleName(r ui.AccessRole) string {
	names := map[ui.AccessRole]string{
		ui.RoleGroup: "group", ui.RoleText: "text", ui.RoleButton: "button", ui.RoleLink: "link",
		ui.RoleCheckBox: "checkbox", ui.RoleRadio: "radio", ui.RoleSwitch: "switch", ui.RoleSlider: "slider",
		ui.RoleProgress: "progress", ui.RoleTextField: "textfield", ui.RoleImage: "image", ui.RoleList: "list",
		ui.RoleScroll: "scroll", ui.RoleDialog: "dialog", ui.RolePopup: "popup", ui.RoleTooltip: "tooltip",
		ui.RolePopUpButton: "popupbutton", ui.RoleTabList: "tablist", ui.RoleTab: "tab", ui.RoleSplitter: "splitter",
		ui.RoleStatus: "status", ui.RoleTable: "table", ui.RoleRow: "row", ui.RoleCell: "cell",
		ui.RoleColumnHeader: "columnheader", ui.RoleTree: "tree", ui.RoleTreeItem: "treeitem", ui.RoleListItem: "listitem",
		ui.RoleMenuButton: "menubutton", ui.RoleToolbar: "toolbar", ui.RoleRadioGroup: "radiogroup",
		ui.RoleToggleButton: "togglebutton", ui.RoleComboBox: "combobox", ui.RoleDisclosure: "disclosure",
		ui.RoleMeter: "meter", ui.RoleStepper: "stepper", ui.RoleColorWell: "colorwell", ui.RoleAlertDialog: "alertdialog",
		ui.RoleMenu: "menu", ui.RoleMenuBar: "menubar", ui.RoleMenuItem: "menuitem",
		ui.RoleMenuItemCheckBox: "menuitemcheckbox", ui.RoleMenuItemRadio: "menuitemradio", ui.RoleHeading: "heading",
		ui.RoleRegion: "region", ui.RoleLog: "log", ui.RoleTimer: "timer", ui.RoleAlert: "alert",
		ui.RoleSeparator: "separator", ui.RoleRowHeader: "rowheader", ui.RoleSearch: "search", ui.RoleArticle: "article",
		ui.RoleNavigation: "navigation", ui.RoleGrid: "grid", ui.RoleTreeGrid: "treegrid", ui.RoleListBox: "listbox",
		ui.RoleOption: "option", ui.RoleDeletion: "deletion", ui.RoleInsertion: "insertion",
		ui.RoleTabPanel: "tabpanel", ui.RoleMain: "main", ui.RoleBanner: "banner", ui.RoleContentInfo: "contentinfo",
		ui.RoleComplementary: "complementary", ui.RoleForm: "form",
	}
	if n, ok := names[r]; ok {
		return n
	}
	return fmt.Sprintf("role%d", r)
}

// Stop is a Tab stop.
type Stop struct {
	Node Node
	// Seen is false when the focused element is not on the tree assistive
	// technology reads: a control nested inside a button or a link.
	Seen bool
}

// TabWalk presses Tab from where the focus is, up to limit times, and returns
// the stops in order until the focus comes back to a stop it has seen. It
// fails the test when a stop is not on the tree (assistive technology
// cannot reach it: a control nested inside a button or a link), and when
// the walk never comes back (a trap, or more stops than limit).
func TabWalk(t testing.TB, tt *ui.Tester, limit int) []Stop {
	t.Helper()
	tt.SetFocused(true)
	var stops []Stop
	seen := map[uint64]bool{}
	for range limit {
		tt.Key(0, ui.KeyTab)
		tr := Read(t, tt)
		id := focusedID(tt)
		if seen[id] {
			return stops
		}
		seen[id] = true
		st := stop(tr)
		if !st.Seen {
			t.Errorf("Tab stop %d is not on the accessibility tree (inside a button or a link, or the window has no focus): %s; stops so far %q", len(stops)+1, where(tt), labels(stops))
		}
		stops = append(stops, st)
	}
	t.Errorf("Tab never came back to a stop it had seen in %d presses: %q", limit, labels(stops))
	return stops
}

// focusedID is the ID of the element with the keyboard focus, 0 for none.
func focusedID(tt *ui.Tester) uint64 {
	eng, err := engineOf(tt)
	if err != nil {
		return 0
	}
	return eng.v.FieldByName("focused").Uint()
}

func stop(tr Tree) Stop {
	if tr.Focus == nil {
		return Stop{}
	}
	return Stop{Node: *tr.Focus, Seen: true}
}

func labels(stops []Stop) []string {
	out := make([]string, len(stops))
	for i, s := range stops {
		out[i] = s.Node.String()
	}
	return out
}

// Nested is a control that assistive technology cannot reach: it sits
// inside an element MyGo reads as one piece (a button, a link, a text, any
// leaf role), so it is not on the tree although it takes clicks or the
// focus. Every control is a sibling of the opener, never inside it.
type Nested struct {
	// Opener is the leaf the control is inside, Inner the control.
	Opener, Inner string
}

func (n Nested) String() string { return fmt.Sprintf("%s inside %s", n.Inner, n.Opener) }

// Flags and kinds of MyGo's nodes (ui/node.go), which Nested reads off the
// engine's nodes: TestReadSeesTheTree breaks first when a bump moves them.
const (
	flagFocusable uint64 = 1 << iota
	flagClickable
	flagHidden
	flagRemoved
	flagHovers
	flagTextInput
	flagDisabled
	flagTip
	flagVirtual
	flagMoving
	flagEntering
	flagExiting
)

const kindText = 2

// styleSlotMask is ui's mask of a style id into its table (style.go).
const styleSlotMask = 1<<22 - 1

// NestedControls reads the elements of the last frame and returns the
// controls that are inside a leaf of the accessibility tree.
func NestedControls(t testing.TB, tt *ui.Tester) []Nested {
	t.Helper()
	tr := Read(t, tt)
	eng, err := engineOf(tt)
	if err != nil {
		t.Fatalf("access.NestedControls: %v", err)
	}
	var out []Nested
	visited := 0
	for _, n := range tr.Nodes {
		// MyGo puts a text's inline links on the tree (accessInline).
		if !presentational(n.Role) || !eng.node(n.ID).IsValid() || eng.kind(n.ID) == kindText {
			continue
		}
		opener := fmt.Sprintf("%s %q", roleName(n.Role), n.Label)
		for _, ch := range eng.children(n.ID) {
			findControls(eng, ch, opener, &out, &visited)
		}
	}
	t.Logf("nested-control check read %d elements", visited)
	return out
}

// presentational says whether MyGo reads an element of role r as one piece,
// its children presentational (ui/accessprops.go).
func presentational(r ui.AccessRole) bool {
	switch r {
	case ui.RoleButton, ui.RoleCheckBox, ui.RoleRadio, ui.RoleSwitch,
		ui.RoleSlider, ui.RoleProgress, ui.RoleImage,
		ui.RolePopUpButton, ui.RoleTab, ui.RoleMenuButton, ui.RoleToggleButton,
		ui.RoleDisclosure, ui.RoleMeter, ui.RoleStepper, ui.RoleColorWell,
		ui.RoleMenuItem, ui.RoleMenuItemCheckBox, ui.RoleMenuItemRadio, ui.RoleSeparator,
		ui.RoleText, ui.RoleTreeItem:
		return true
	}
	return false
}

// findControls collects the controls at or below id, inside the leaf opener.
func findControls(eng engine, id uint64, opener string, out *[]Nested, visited *int) {
	*visited++
	if eng.unseen(id) {
		return
	}
	if x := eng.ext(id); x.IsValid() && x.FieldByName("ignore").Bool() {
		return
	}
	if eng.node(id).FieldByName("flags").Uint()&(flagClickable|flagFocusable) != 0 {
		*out = append(*out, Nested{Opener: opener, Inner: nameOf(eng, id)})
	}
	for _, ch := range eng.children(id) {
		findControls(eng, ch, opener, out, visited)
	}
}

// nameOf is an element's label, or the first text inside it.
func nameOf(eng engine, id uint64) string {
	if x := eng.ext(id); x.IsValid() {
		if l := x.FieldByName("label").String(); l != "" {
			return l
		}
	}
	if eng.kind(id) == kindText {
		return eng.v.FieldByName("texts").Index(int(id)).String()
	}
	for _, ch := range eng.children(id) {
		if s := nameOf(eng, ch); s != "" {
			return s
		}
	}
	return ""
}

// NoNestedControls fails the test for every control inside a leaf.
func NoNestedControls(t testing.TB, tt *ui.Tester) {
	t.Helper()
	for _, n := range NestedControls(t, tt) {
		t.Errorf("not on the accessibility tree: %s", n)
	}
}

// where describes the element with the keyboard focus by the elements it is
// inside, for the failure message of a stop that is not on the tree.
func where(tt *ui.Tester) string {
	eng, err := engineOf(tt)
	focused := focusedID(tt)
	if err != nil || focused == 0 || !eng.node(focused).IsValid() {
		return "no focused element"
	}
	var path []string
	for id := focused; id != 0; id = eng.node(id).FieldByName("parent").Uint() {
		role, _ := eng.role(id)
		path = append(path, fmt.Sprintf("%s %q", roleName(role), nameOf(eng, id)))
	}
	slices.Reverse(path)
	return strings.Join(path[max(0, len(path)-4):], " > ")
}

// InOrder fails the test unless want is a subsequence of got: the Tab stops
// reached, in order, with others between them allowed.
func InOrder(t testing.TB, got []string, want ...string) {
	t.Helper()
	at := 0
	for _, g := range got {
		if at < len(want) && g == want[at] {
			at++
		}
	}
	if at < len(want) {
		t.Errorf("Tab reached %q, which lacks %q after %q", got, want[at], want[:at])
	}
}

// StopLabels are the labels of the stops of a Tab walk.
func StopLabels(stops []Stop) []string {
	out := make([]string, len(stops))
	for i, s := range stops {
		out[i] = s.Node.Label
	}
	return out
}

// MustFind is Find, failing the test with the tree when there is no such
// node.
func (tr Tree) MustFind(t testing.TB, role ui.AccessRole, label string) Node {
	t.Helper()
	n, ok := tr.Find(role, label)
	if !ok {
		t.Fatalf("no %v %q on the tree:\n%s", role, label, tr.Dump())
	}
	return n
}
