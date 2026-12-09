package access

import (
	"os"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestReadSeesTheTree is the seam's own check: if a MyGo bump moves the
// fields Read reads, this fails first. It also pins what the helpers
// report: a control beside an opener is on the tree, one inside it is not.
func TestReadSeesTheTree(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Padding(8), s.Gap(8)).Children(func() {
			ui.Button("Beside").Key("beside").OnClick(func() {})
			ui.Row().Key("row").Children(func() {
				opener := ui.ButtonBase().Key("opener").Label("Opener")
				opener.Children(func() {
					ui.Button("Inner").Key("inner").OnClick(func() {})
				})
			})
			ui.Link("A link", "https://example.org").Key("link").OnClick(func() {})
			ui.Text("Title").Key("title").Role(ui.RoleHeading).Level(2)
			// Roles the platform's do not follow in order (a list box is a
			// list to it, an option a list item), and one after them.
			ui.Column().Key("choices").Role(ui.RoleListBox).Label("Choices").Children(func() {
				ui.Row().Key("one").Role(ui.RoleOption).Label("One").Checked(true)
			})
			ui.Text("Gone").Key("gone").Role(ui.RoleDeletion)
		})
	}, 320, 240)
	tr := Read(t, tt)
	for _, w := range []struct {
		role  ui.AccessRole
		label string
	}{{ui.RoleButton, "Beside"}, {ui.RoleButton, "Opener"}, {ui.RoleLink, "A link"}, {ui.RoleHeading, "Title"}, {ui.RoleListBox, "Choices"}, {ui.RoleOption, "One"}, {ui.RoleDeletion, "Gone"}} {
		if _, ok := tr.Find(w.role, w.label); !ok {
			t.Errorf("no %s %q on the tree:\n%s", roleName(w.role), w.label, tr.Dump())
		}
	}
	if _, ok := tr.Find(ui.RoleButton, "Inner"); ok {
		t.Errorf("a button inside a button is on the tree; MyGo's roles changed:\n%s", tr.Dump())
	}
	if h, _ := tr.Find(ui.RoleHeading, "Title"); h.Level != 2 {
		t.Errorf("heading level %d", h.Level)
	}
	nested := NestedControls(t, tt)
	if len(nested) != 1 || nested[0].Inner != "Inner" || nested[0].Opener != `button "Opener"` {
		t.Errorf("nested controls %v, want the Inner button inside Opener", nested)
	}
}

func TestTabWalkListsTheStopsAndFlagsWhatTheTreeHides(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Padding(8), s.Gap(8)).Children(func() {
			ui.Button("First").Key("a").OnClick(func() {})
			ui.ButtonBase().Key("opener").Label("Opener").Children(func() {
				ui.Button("Inner").Key("inner").OnClick(func() {})
			})
		})
	}, 320, 240)
	ft := &fakeT{TB: t}
	stops := TabWalk(ft, tt, 10)
	if !ft.failed {
		t.Fatalf("a Tab stop inside an opener was not flagged: %q", labels(stops))
	}
	if len(stops) < 2 || stops[0].Node.Label != "First" || stops[1].Node.Label != "Opener" {
		t.Errorf("stops %q", labels(stops))
	}
}

// fakeT records a failure instead of failing the test.
type fakeT struct {
	testing.TB
	failed bool
}

func (f *fakeT) Errorf(string, ...any) { f.failed = true }

// TestPinnedMyGo fails when MyGo is bumped: the helper mirrors constants of
// MyGo's ui/node.go (flag bits and kinds), ui/accessprops.go (the roles read
// as one piece) and internal/platform/access.go (states, actions), which a bump
// may move.
// Re-check them against the new version, then update this pin.
func TestPinnedMyGo(t *testing.T) {
	mod, err := os.ReadFile("../../../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mod), "github.com/egoist/mygo v1.0.0-beta.10\n") {
		t.Fatal("MyGo is not v1.0.0-beta.10 any more: re-check the constants of internal/ui/uitest/access/access.go against ui/element.go, ui/access.go and internal/platform/access.go, then update this pin")
	}
}

// routed is a page of a router, as the features' pages are.
func routed(r *ui.Router, page func()) {
	r.View(func(rt *ui.Route) {
		switch {
		case rt.Match("/a"), rt.Match("/b"):
			page()
		}
	})
}

// TestNestedControlsAreFoundInRoutedPages is the canary of the nested-control
// check: it once skipped every routed page (the wrong bit for "inert").
func TestNestedControlsAreFoundInRoutedPages(t *testing.T) {
	r := ui.NewRouter("/a")
	tt := ui.NewTester(func() {
		routed(r, func() {
			ui.ButtonBase().Key("opener").Label("Opener").Children(func() {
				ui.Button("Inner").Key("inner").OnClick(func() {})
			})
			// A clickable that takes no focus is found too.
			ui.ButtonBase().Key("second").Label("Second").Children(func() {
				ui.Row().Key("quiet").Label("Quiet").OnClick(func() {})
			})
		})
	}, 320, 240)
	got := NestedControls(t, tt)
	if len(got) != 2 || got[0].Inner != "Inner" || got[1].Inner != "Quiet" {
		t.Errorf("nested controls %v, want Inner and Quiet", got)
	}
}

// TestALeavingPageIsNotChecked: a page going away is inert, off the tree.
func TestALeavingPageIsNotChecked(t *testing.T) {
	r := ui.NewRouter("/a")
	tt := ui.NewTester(func() {
		routed(r, func() {
			if r.Path() == "/a" {
				ui.ButtonBase().Key("old").Label("Old").Children(func() {
					ui.Button("In old").Key("x").OnClick(func() {})
				})
				return
			}
			ui.Button("Fresh").Key("fresh").OnClick(func() {})
		})
	}, 320, 240)
	r.Push("/b")
	tt.Frame() // the old page fades out, inert, beside the new one
	if got := NestedControls(t, tt); len(got) != 0 {
		t.Errorf("a leaving page was checked: %v", got)
	}
	if tr := Read(t, tt); len(tr.FindAll(ui.RoleButton, "Fresh")) != 1 {
		t.Errorf("the new page is not on the tree:\n%s", tr.Dump())
	}
}

func TestInvisibleHiddenAndIgnoredInputAreHandledAsMyGoDoes(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.ButtonBase().Key("a").Label("A").Children(func() {
				ui.Button("Hidden").Key("hidden").Hidden(true).OnClick(func() {})
				ui.Button("Invisible").Key("invisible").Style(s.Invisible(true)).OnClick(func() {})
			})
			// Ignoring the pointer and Tab still leaves the control on the
			// tree as a sibling.
			ui.Button("Ignored").Key("ignored").IgnoreInput(true).Style(s.Opacity(0)).OnClick(func() {})
		})
	}, 320, 240)
	if got := NestedControls(t, tt); len(got) != 0 {
		t.Errorf("hidden and invisible elements were reported: %v", got)
	}
	tr := Read(t, tt)
	n, ok := tr.Find(ui.RoleButton, "Ignored")
	if !ok || !n.Can(Press) || n.Has(Focusable) {
		t.Errorf("an ignored-input button: %+v (want on the tree, pressable, not focusable)", n)
	}
}

// TestLandmarksAndTabPanelsHoldControls: MyGo v0.9.0's landmarks and tab
// panels are not read as one piece, so a control inside is a node of its
// own, not a nested control, and the dump names them.
func TestLandmarksAndTabPanelsHoldControls(t *testing.T) {
	roles := []struct {
		role ui.AccessRole
		name string
	}{
		{ui.RoleTabPanel, "tabpanel"},
		{ui.RoleMain, "main"},
		{ui.RoleBanner, "banner"},
		{ui.RoleContentInfo, "contentinfo"},
		{ui.RoleComplementary, "complementary"},
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			for _, r := range roles {
				ui.Column().Key(r.name).Role(r.role).Label(r.name).Children(func() {
					ui.Button("In " + r.name).Key(r.name + "-button").OnClick(func() {})
				})
			}
		})
	}, 320, 400)
	if got := NestedControls(t, tt); len(got) != 0 {
		t.Errorf("controls inside landmarks were reported as nested: %v", got)
	}
	tr := Read(t, tt)
	for _, r := range roles {
		n, ok := tr.Find(r.role, r.name)
		if !ok {
			t.Errorf("no %s on the tree:\n%s", r.name, tr.Dump())
			continue
		}
		if n.String() != r.name+` "`+r.name+`"` {
			t.Errorf("%s is dumped as %s", r.name, n)
		}
		if _, ok := tr.Find(ui.RoleButton, "In "+r.name); !ok {
			t.Errorf("no button in the %s:\n%s", r.name, tr.Dump())
		}
	}
}

func TestStatesAndActionsAreReadInMyGosOrder(t *testing.T) {
	on, off, vol := ui.NewSignal(true), ui.NewSignal(false), ui.NewSignal(30.0)
	text := ui.NewSignal("x")
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Switch(on, "On").Key("on")
			ui.Switch(off, "Off").Key("off").Disabled(true)
			ui.Slider(vol, 0, 100).Key("slider").Label("Vol")
			ui.ButtonBase().Key("exp").Label("Menu").Expanded(true)
			ui.TextInput(text).Key("in").Label("Field").Error("bad")
			ui.ButtonBase().Key("here").Label("Here").Current(ui.CurrentPage)
			ui.ButtonBase().Key("held").Label("Held").AccessDisabled(true)
			ui.Column().Key("loading").Role(ui.RoleStatus).Label("Loading").Busy(true)
			ui.Text("News").Key("news").Role(ui.RoleAlert)
			region := ui.Column().Key("region").Role(ui.RoleRegion).Label("Region")
			ui.ButtonBase().Key("opens").Label("Opens").HasPopup(ui.PopupDialog).Controls(region)
		})
	}, 320, 400)
	tr := Read(t, tt)
	check := func(role ui.AccessRole, label string, has, not State) {
		t.Helper()
		n, ok := tr.Find(role, label)
		if !ok {
			t.Fatalf("no %q:\n%s", label, tr.Dump())
		}
		if !n.Has(has) || n.States&not != 0 {
			t.Errorf("%s: states %s, want %s and not %s", n, n.States, has, not)
		}
	}
	check(ui.RoleSwitch, "On", Checked|Focusable, Disabled)
	check(ui.RoleSwitch, "Off", Disabled, Checked|Focusable)
	check(ui.RoleButton, "Menu", Expanded|Focusable, 0)
	check(ui.RoleTextField, "Field", Invalid|Focusable, Disabled)
	if n, _ := tr.Find(ui.RoleSlider, "Vol"); !n.Can(Increment|Decrement|Focus) || n.Now != 30 {
		t.Errorf("slider: %+v", n)
	}
	// Told, not taken away: a held-back button is disabled and still focusable.
	check(ui.RoleButton, "Held", Disabled|Focusable, 0)
	check(ui.RoleStatus, "Loading", Busy, Disabled)
	if n, _ := tr.Find(ui.RoleButton, "Here"); n.Current != ui.CurrentPage {
		t.Errorf("current: %+v", n)
	}
	if _, ok := tr.Find(ui.RoleAlert, "News"); !ok {
		t.Errorf("no alert on the tree:\n%s", tr.Dump())
	}
	opens, _ := tr.Find(ui.RoleButton, "Opens")
	if region, ok := tr.Find(ui.RoleRegion, "Region"); opens.HasPopup != ui.PopupDialog || !ok || len(opens.Controls) != 1 || tr.ControlledBy(opens)[0].Index != region.Index {
		t.Errorf("popup and controls: %+v", opens)
	}
}
