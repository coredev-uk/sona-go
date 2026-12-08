package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// RatingAction is what a click on RatingButtons asks for: the same names as
// the library service's rating verbs.
type RatingAction string

// The rating actions; RateNone is no click.
const (
	RateNone            RatingAction = ""
	RateFavorite        RatingAction = "favorite"
	RateUnfavorite      RatingAction = "unfavorite"
	RateSuggestLess     RatingAction = "suggest-less"
	RateUndoSuggestLess RatingAction = "undo-suggest-less"
)

// RatingOpts are the options of RatingButtons.
type RatingOpts struct {
	// Name is the item's name, in the buttons' labels (a string, or a
	// function, signal or memo giving one).
	Name any
	// Rating is the item's state: 1 Favourite, -1 Suggest Less, 0 none.
	Rating func() int
	// Pending (a bool) disables both while the item's state loads or a
	// rating is being saved.
	Pending any
	// Compact uses 24px icon buttons (bars and rows), else 32px.
	Compact bool
	// HideSuggestLess shows Favourite alone (the now-playing bar).
	HideSuggestLess bool
}

// RatingButtons are Favourite (a star, filled when the rating is 1) and
// Suggest Less (a thumb down, with an active fill when it is -1) for an
// item's header, built into the current parent. The caller owns the state
// and the service call: on is told the action each click asks for, and the
// buttons show whatever Rating says afterwards. It returns the Favourite
// button.
// (shared/components/RatingButtons.tsx)
func RatingButtons(o RatingOpts, on func(RatingAction)) ui.Element {
	rating := o.Rating
	if rating == nil {
		rating = func() int { return 0 }
	}
	favourite := func() bool { return rating() == 1 }
	less := func() bool { return rating() == -1 }
	size := SizeSM
	if o.Compact {
		size = SizeXS
	}
	nameOf := getter[string](o.Name)
	fav := Button("", ButtonOpts{
		Variant: Ghost, Size: size, Icon: "star", Filled: favourite, Muted: true, Quiet: true,
		Pressed: favourite, Disabled: o.Pending,
		A11yLabel: func() string {
			if favourite() {
				return i18n.T("Undo favourite for {name}", "name", nameOf())
			}
			return i18n.T("Favourite {name}", "name", nameOf())
		},
		Tip: func() string {
			if favourite() {
				return i18n.T("Undo favourite")
			}
			return i18n.T("Favourite")
		},
	}).Key("favourite")
	fav.OnClick(func() {
		action := RateFavorite
		if favourite() {
			action = RateUnfavorite
		}
		if on != nil {
			on(action)
		}
	})
	if o.HideSuggestLess {
		return fav
	}
	Button("", ButtonOpts{
		Variant: Ghost, Size: size, Icon: "thumbs-down", Filled: less, Muted: true,
		Pressed: less, Disabled: o.Pending,
		A11yLabel: func() string {
			if less() {
				return i18n.T("Undo suggest less for {name}", "name", nameOf())
			}
			return i18n.T("Suggest less like {name}", "name", nameOf())
		},
		Tip: func() string {
			if less() {
				return i18n.T("Undo suggest less")
			}
			return i18n.T("Suggest less")
		},
	}).Key("less").OnClick(func() {
		action := RateSuggestLess
		if less() {
			action = RateUndoSuggestLess
		}
		if on != nil {
			on(action)
		}
	})
	return fav
}

// LibraryAction is what a click on LibraryButton asks for.
type LibraryAction int

// The library actions; LibraryNone is no click.
const (
	LibraryNone LibraryAction = iota
	LibraryAdd
	// LibraryRemove asks to delete the item from the library: the caller
	// confirms first.
	LibraryRemove
)

// LibraryOpts are the options of LibraryButton.
type LibraryOpts struct {
	// Name is the item's name, in the Remove button's label (a string, or a
	// function, signal or memo giving one).
	Name any
	// InLibrary (a bool) is the item's membership: from the batched item
	// state, or its source being the library before that resolves.
	InLibrary any
	// Pending (a bool) disables the Add button while the state loads or a
	// change is being saved.
	Pending any
	// AddLabel replaces "Add" ("Pre-add" for an album not out yet).
	AddLabel string
	// DoneLabel replaces "In library" ("Pre-added" for an album not out yet).
	DoneLabel string
	// Lead makes the Add button the page's one primary action (ink-filled)
	// instead of an outline: nothing else on the row leads.
	Lead bool
	// Playlist is a playlist: once in the library it shows a plain "In
	// library" label, since the playlist editor owns deletion.
	Playlist bool
}

// LibraryButton is a header's library control: an outline "Add" button
// (with a plus) for an item outside the library, an outline "In library"
// check button that asks to remove it once inside, or for a library
// playlist a non-interactive "In library" label. on is told what a click
// asks for. It builds into the current parent and returns a row holding
// the control, which follows InLibrary.
// (shared/components/LibraryButton.tsx)
func LibraryButton(o LibraryOpts, on func(LibraryAction)) ui.Element {
	in := getter[bool](o.InLibrary)
	nameOf := getter[string](o.Name)
	tell := func(a LibraryAction) func() {
		return func() {
			if on != nil {
				on(a)
			}
		}
	}
	return ui.Row().Style(s.Align(s.Center), s.NoShrink(true)).Children(func() {
		keptShow(func() bool { return !in() }, func() {
			label := o.AddLabel
			if label == "" {
				label = i18n.T("Add")
			}
			variant := Outline
			if o.Lead {
				variant = Default
			}
			Button(label, ButtonOpts{Variant: variant, Size: SizeSM, Icon: "plus", Disabled: o.Pending}).OnClick(tell(LibraryAdd))
		}, func() {
			if o.Playlist {
				ui.Row().Style(s.Height(32), s.Padding(0, 8, 0, 8), s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Icon(theme.Icon("check")).Style(s.FontSize(16), s.TextColor(theme.C("ink-muted")))
					theme.Text(i18n.T("In library"), "body").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true))
				})
				return
			}
			label := i18n.T("In library")
			a11y := func() string { return i18n.T("In library. Delete “{name}” from your library", "name", nameOf()) }
			if o.DoneLabel != "" {
				label = o.DoneLabel
				a11y = func() string {
					return i18n.T("{state}. Delete “{name}” from your library", "state", o.DoneLabel, "name", nameOf())
				}
			}
			Button(label, ButtonOpts{
				Variant: Outline, Size: SizeSM, Icon: "check",
				A11yLabel: a11y,
				Tip:       i18n.T("Delete from library"),
			}).OnClick(tell(LibraryRemove))
		})
	})
}
