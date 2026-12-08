package kit

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// DialogOpts shapes a Dialog (v0.2.0's shared/ui/dialog.tsx).
type DialogOpts struct {
	// Title names the dialog for assistive technology and, unless
	// HideHeader, heads it (18 semibold). Description is the muted 14 line
	// under it, read as the dialog's description.
	Title, Description string
	// HideHeader keeps Title and Description for assistive technology only
	// (the command palette's sr-only title).
	HideHeader bool
	// MaxWidth caps the panel; 0 is 32 rem (512). It is never wider than
	// the window less 2 rem.
	MaxWidth float32
	// Padding is the panel's inset (24 by default) and Gap the space
	// between its children (16).
	Padding, Gap float32
	// HideClose drops the top-right X button.
	HideClose bool
	// Alert makes it an alertdialog (ConfirmDialog).
	Alert bool
	// Bare drops the padding and the gap and clips the corners (the
	// command palette lays out its own rows).
	Bare bool
	// Raised paints the panel on the raised tone (the palette), not the ground.
	Raised bool
	// HeadingTitle sets the title in the page heading style (16/22
	// semibold) instead of 18 (v0.2.0's `text-heading` DialogTitle).
	HeadingTitle bool
	// Compact is the confirm dialog's header: 16 semibold ink title, 14
	// muted body, 6 apart.
	Compact bool
	// Top places the panel that far from the top instead of centring it
	// (the command palette: 14 vh).
	Top float32
	// Panel, when set, runs as the panel is made, to give it key handlers
	// or observe its input.
	Panel func(panel ui.Element)
}

// Dialog shows a modal dialog over the window while open is true: a scrim
// (black at 50 % in light, 70 % in dark; never blurred), the panel centred
// (max 32 rem, rounded 8, 1 px border, the float shadow, fading and
// zooming in over 200 ms unless motion is reduced) with a top-right X
// "Close" button, and build for its content, made each time it opens.
// Escape or a click on the scrim sets open to false, as does the X. The
// page behind is inert, Tab stays inside, and closing gives the focus back
// to the element that had it.
//
//	kit.Dialog(renaming, kit.DialogOpts{Title: i18n.T("Rename playlist")}, func() {…})
func Dialog(open *ui.Signal[bool], o DialogOpts, build func()) {
	DialogFunc(open, func() DialogOpts { return o }, build)
}

// DialogFunc is Dialog with options read as the dialog opens: for a dialog
// whose title follows what it shows.
func DialogFunc(open *ui.Signal[bool], opts func() DialogOpts, build func()) {
	c := ui.Current()
	dialogCounted(c, open)
	ui.DialogBase(open, func(back, p ui.Element) {
		o := opts()
		tk := theme.Current()
		maxW := o.MaxWidth
		if maxW == 0 {
			maxW = 512
		}
		pad, gap := o.Padding, o.Gap
		if pad == 0 && !o.Bare {
			pad = 24
		}
		if gap == 0 && !o.Bare {
			gap = 16
		}
		surface := theme.C("background")
		if o.Raised {
			surface = theme.C("raised")
		}
		size := c.Size()
		back.Style(s.Background(theme.C("scrim")))
		if o.Top > 0 {
			back.Style(s.Align(s.Center), s.Justify(s.Start), s.Padding(o.Top, 0, 0, 0))
		}
		sh := tk.Shadow["float"]
		p.Style(
			s.Width(func() float32 { return min(maxW, max(size.Get().Width-32, 0)) }),
			s.Padding(pad), s.Gap(gap), s.Radius(tk.Radius["lg"]), s.Background(surface),
			s.BorderWidth(1), s.BorderColor(theme.C("border")),
			s.Shadow(s.BoxShadow{X: sh.X, Y: sh.Y, Blur: sh.Blur, Spread: sh.Spread, Color: sh.Color}),
		)
		p.Label(o.Title).Description(o.Description)
		if o.Bare {
			p.Style(s.Overflow(s.Clip))
		}
		if o.Alert {
			p.Role(ui.RoleAlertDialog)
		}
		if !theme.ReducedMotion() {
			m := tk.Motion["float"]
			p.Style(ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: m.Ease}}),
				s.Enter(s.Opacity(0), s.Scale(0.95)))
		}
		if o.Panel != nil {
			o.Panel(p)
		}
		p.Children(func() {
			if !o.HideHeader && (o.Title != "" || o.Description != "") {
				dialogHeader(o.Title, o.Description, o.Compact, o.HeadingTitle)
			}
			build()
			if !o.HideClose {
				closeButton().OnClick(func() { open.Set(false) })
			}
		})
	})
}

// dialogsOpen counts the dialogs open now and dialogsVersion is what
// DialogShown follows. Main thread only, like every view.
var (
	dialogsOpen    int
	dialogsVersion store.Version
)

// dialogCounted keeps open in the count of dialogs open while it is true.
func dialogCounted(c *ui.Context, open *ui.Signal[bool]) {
	counted := false
	ui.Watch(open.Get, func(on, _ bool) {
		if on != counted {
			counted = on
			if on {
				dialogsOpen++
			} else {
				dialogsOpen--
			}
			dialogsVersion.Bump()
		}
	})
	ui.OnCleanup(func() {
		// The dialog's component went with it open.
		if counted {
			counted = false
			dialogsOpen--
			c.Post(dialogsVersion.Bump)
		}
	})
}

// DialogsOpen is how many dialogs (Dialog, ConfirmHost, the palette) are
// open now. Followed.
func DialogsOpen() int { dialogsVersion.Track(); return dialogsOpen }

// DialogShown reports whether a dialog is open: what a dialog that waits for
// the window to be idle (What's New) asks before it opens, and what the
// shell asks to know a modal covers the page. Followed.
func DialogShown() bool { return DialogsOpen() > 0 }

// closeButton is the dialog's top-right X, named "Close", with the focus
// ring; it sits in the corner whatever the content does.
func closeButton() ui.Element {
	b := ui.ButtonBase().Key("dialog:close").Label(i18n.T("Close")).Style(
		s.Position(s.Absolute), s.Top(16), s.Right(16), s.Radius(theme.Current().Radius["sm"]), s.Opacity(0.7),
		s.Hover(s.Opacity(1)), s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center),
		s.TextColor(theme.C("muted-foreground")))
	b.Children(func() {
		theme.Glyph("x", 16, theme.GlyphOpts{Color: theme.C("muted-foreground"), Inherit: true})
	})
	return b
}

func dialogHeader(title, description string, compact, heading bool) {
	gap, fg := float32(8), theme.C("muted-foreground")
	if compact {
		gap, fg = 6, theme.C("ink-muted")
	}
	ui.Column().Key("dialog:header").Style(s.Gap(gap)).Children(func() {
		if title != "" {
			t := theme.Text(title, "heading").Style(s.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(2)
			if !compact && !heading {
				t.Style(s.FontSize(18), s.FixedLineHeight(18), s.FontWeight(600))
			}
		}
		if description != "" {
			theme.Text(description, "body").Style(s.TextColor(fg))
		}
	})
}

// DialogFooter lays out a dialog's buttons right-aligned, 8 apart. With
// showClose it ends in an outline "Close" button that sets open to false.
func DialogFooter(open *ui.Signal[bool], showClose bool, build func()) {
	ui.Row().Key("dialog:footer").Style(s.Gap(8), s.Justify(s.End), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
		build()
		if showClose {
			Button(i18n.T("Close"), ButtonOpts{Variant: Outline}).OnClick(func() { open.Set(false) })
		}
	})
}

// ConfirmOptions is a question for Confirm.
type ConfirmOptions struct {
	// Title is a question naming the item: "Delete “OK Computer” from your
	// library?"
	Title string
	// Body is one sentence on what else happens.
	Body string
	// ConfirmLabel is the verb on the confirming button: "Delete".
	ConfirmLabel string
	// Destructive styles the confirming button as destructive (outline in
	// --danger).
	Destructive bool
	// CancelLabel words the cancelling button; "" is "Cancel".
	CancelLabel string
	// Hold keeps the question up once it is confirmed, busy: done(true) runs,
	// the confirming button shows BusyLabel with a spinner and takes no
	// click, Cancel is disabled and Escape does nothing, until the caller
	// ends it with ConfirmClose (it worked) or ConfirmRelease (it failed:
	// the same question is asked again).
	Hold bool
	// BusyLabel is the confirming button's label while held: "Signing out…".
	BusyLabel string
}

type confirmRequest struct {
	ConfirmOptions
	done func(bool)
	// busy: confirmed and held, done has been told.
	busy *ui.Signal[bool]
}

// pendingConfirm is the question ConfirmHost shows, and confirmVersion what
// ConfirmHost and ConfirmPending follow. Main thread only, like every view
// and callback.
var (
	pendingConfirm *confirmRequest
	confirmVersion store.Version
)

// setConfirm replaces the pending question.
func setConfirm(p *confirmRequest) {
	pendingConfirm = p
	confirmVersion.Bump()
}

// Confirm asks the user to confirm an action that cannot be undone from
// Sona and calls done with true when they confirm, false when they cancel,
// press Escape or close the dialog. Asking again settles the pending
// question false. It needs a mounted ConfirmHost (the shell mounts one in
// OverlayLayer). Main thread only.
func Confirm(o ConfirmOptions, done func(ok bool)) {
	if p := pendingConfirm; p != nil {
		setConfirm(nil)
		if p.done != nil && !p.busy.Peek() {
			p.done(false)
		}
	}
	setConfirm(&confirmRequest{ConfirmOptions: o, done: done, busy: ui.NewSignal(false)})
}

// settleConfirm answers the pending question. A confirmed Hold question
// stays up, busy.
func settleConfirm(ok bool) {
	p := pendingConfirm
	if p == nil || p.busy.Peek() {
		return
	}
	if ok && p.Hold {
		p.busy.Set(true)
		if p.done != nil {
			p.done(true)
		}
		return
	}
	setConfirm(nil)
	if p.done != nil {
		p.done(ok)
	}
}

// CancelConfirm settles the pending question false (the window it was asked
// in is going away). A held question is dropped; it was answered already.
func CancelConfirm() {
	if p := pendingConfirm; p != nil && p.busy.Peek() {
		setConfirm(nil)
		return
	}
	settleConfirm(false)
}

// ConfirmCancel settles the pending question as cancelled, as Escape would:
// for a question that is no longer being asked (its time ran out). A held
// question that is busy is left to its caller.
func ConfirmCancel() { settleConfirm(false) }

// ConfirmClose ends a held question that worked: the dialog closes.
func ConfirmClose() {
	if p := pendingConfirm; p != nil && p.busy.Peek() {
		setConfirm(nil)
	}
}

// ConfirmRelease ends the busy state of a held question that failed: the
// question is asked again, enabled, and answers through the same callback.
func ConfirmRelease() {
	if p := pendingConfirm; p != nil && p.busy.Peek() {
		p.busy.Set(false)
	}
}

// ConfirmPending reports whether a question is waiting for an answer.
// Followed.
func ConfirmPending() bool { confirmVersion.Track(); return pendingConfirm != nil }

// ConfirmHost shows the pending Confirm question as an alertdialog (no X
// button, max 420 DIPs): its title and body, an outline "Cancel" and the
// confirming button, which has the focus. Mount it once, in the shell.
func ConfirmHost() {
	ui.DynamicOn(func() *confirmRequest { confirmVersion.Track(); return pendingConfirm }, func(p *confirmRequest) {
		if p == nil {
			return
		}
		open := ui.NewSignal(true)
		ui.Watch(open.Get, func(on, _ bool) {
			if on || pendingConfirm != p {
				return
			}
			if p.busy.Peek() {
				open.Set(true) // a busy question ignores Escape and the scrim
				return
			}
			settleConfirm(false)
		})
		Dialog(open, DialogOpts{
			Title: p.Title, Description: p.Body, MaxWidth: 420, Padding: 20, Gap: 20, HideClose: true, Alert: true, Compact: true,
		}, func() {
			ui.Row().Key("confirm:buttons").Style(s.Gap(8), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
				// The buttons are made again as the question turns busy or is
				// released: the confirming button takes the focus each time it
				// is asked.
				ui.Dynamic(func() {
					busy := p.busy.Get()
					cancel := p.CancelLabel
					if cancel == "" {
						cancel = i18n.T("Cancel")
					}
					Button(cancel, ButtonOpts{Variant: Outline, Size: SizeSM, Disabled: busy}).OnClick(func() {
						settleConfirm(false)
					})
					v := Default
					if p.Destructive {
						v = Destructive
					}
					label, icon := p.ConfirmLabel, ""
					if busy {
						label, icon = p.BusyLabel, "loader-circle"
						if label == "" {
							label = p.ConfirmLabel
						}
					}
					ok := Button(label, ButtonOpts{Variant: v, Size: SizeSM, Icon: icon, Spin: busy, Disabled: busy})
					if !busy {
						ok.AutoFocus()
					}
					ok.OnClick(func() { settleConfirm(true) })
				})
			})
		})
	})
}

// PopoverOpts shapes a Popover.
type PopoverOpts struct {
	// Width of the panel; 0 is 288 (w-72).
	Width float32
	// Padding inside it; 0 is 16.
	Padding float32
	// End lines the panel's end up with the anchor's end, for an anchor at
	// the window's trailing edge (the notification centre's bell); the
	// start edges otherwise.
	End bool
}

// Popover shows a panel below anchor while open is true (above it where
// there is no room): popover colours, 1 px border, radius 8, the float
// shadow, 4 DIPs from the anchor, fading in; build makes its content each
// time it opens. A press outside it or Escape sets open to false; the press
// goes on to what is under the pointer, and closing gives the focus back.
func Popover(anchor ui.Element, open *ui.Signal[bool], o PopoverOpts, build func()) {
	tk := theme.Current()
	w, pad := o.Width, o.Padding
	if w == 0 {
		w = 288
	}
	if pad == 0 {
		pad = 16
	}
	place := ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4}
	if o.End {
		place.Align = s.End
	}
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		sh := tk.Shadow["float"]
		panel.Style(s.Width(w), s.Padding(pad), s.Radius(tk.Radius["lg"]), s.Background(theme.C("popover")),
			s.BorderWidth(1), s.BorderColor(theme.C("border")), s.TextColor(theme.C("popover-foreground")),
			s.Shadow(s.BoxShadow{X: sh.X, Y: sh.Y, Blur: sh.Blur, Spread: sh.Spread, Color: sh.Color}))
		if !theme.ReducedMotion() {
			m := tk.Motion["float"]
			panel.Style(ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Duration: m.Duration, Ease: m.Ease}}),
				s.Enter(s.Opacity(0), s.Scale(0.95)))
		}
		build()
	}, place)
}
