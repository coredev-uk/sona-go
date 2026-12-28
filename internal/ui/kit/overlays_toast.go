package kit

import (
	"strconv"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// ToastKind picks a toast's icon (sonner's types).
type ToastKind string

const (
	ToastPlain   ToastKind = ""
	ToastSuccess ToastKind = "success" // circle-check
	ToastInfo    ToastKind = "info"
	ToastWarning ToastKind = "warning" // triangle-alert
	ToastError   ToastKind = "error"   // octagon-x
	ToastLoading ToastKind = "loading" // a spinning loader
)

// ToastSpec is one toast (sonner's toast(title, {description, id…})).
type ToastSpec struct {
	// ID names the toast: showing one with the ID of a toast on screen
	// replaces it (a held key never stacks messages). Made up when empty.
	ID string
	// Title and Description are what it says; screen readers read both,
	// politely, as it shows.
	Title, Description string
	Kind               ToastKind
	// Duration is how long it shows: 4 s when zero, until closed when
	// negative.
	Duration time.Duration
	// Action labels a button that runs OnAction and closes the toast.
	Action   string
	OnAction func()
}

// The toast queue: ShowToast and CloseToast may be called from any
// goroutine; they queue, and the Toaster mounted in the window adds the toasts
// to it on the main thread, through the Poster (SetToastPoster).
var toasts struct {
	mu     sync.Mutex
	queue  []ui.Toast
	closed []string
	next   int
	post   store.Poster
	// drain moves the queue into the window: set by the newest Toaster, run
	// on the main thread. owner is that Toaster: when the content that holds
	// it is made again, the old one's cleanup may run after the new one is
	// mounted and must leave what the new one took.
	drain func()
	owner *toaster
	// shown are the titles of the toasts the window shows, by ID, as the
	// Toaster added them; a toast leaves it as it closes.
	shown map[string]string
}

// toaster identifies a mounted Toaster (the window's context alone cannot:
// a window's content made again mounts a new one in the same window).
type toaster struct{ c *ui.Context }

// SetToastPoster sets how a toast raised off the main thread reaches the
// window's thread (the shell's Poster). Without one, a toast is added at
// once, on the caller's thread: for the main thread alone.
func SetToastPoster(p store.Poster) {
	toasts.mu.Lock()
	toasts.post = p
	toasts.mu.Unlock()
}

// overlaysWake has the Toaster take what is queued, on the main thread.
func overlaysWake() {
	toasts.mu.Lock()
	p, drain := toasts.post, toasts.drain
	toasts.mu.Unlock()
	switch {
	case drain == nil:
	case p != nil:
		p(drain)
	default:
		drain()
	}
}

// ShowToast queues a toast and returns its ID. Safe from any goroutine; the
// Toaster shows it on the main thread.
func ShowToast(t ToastSpec) string {
	toasts.mu.Lock()
	if t.ID == "" {
		toasts.next++
		t.ID = "kit-toast-" + strconv.Itoa(toasts.next)
	}
	toasts.queue = append(toasts.queue, ui.Toast{
		ID: t.ID, Title: t.Title, Description: t.Description, Type: string(t.Kind), Timeout: t.Duration,
		Action: t.Action, OnAction: t.OnAction,
	})
	toasts.mu.Unlock()
	overlaysWake()
	return t.ID
}

// ToastSuccessf and its siblings are the common shapes: a title and an
// optional description.
func ToastSuccessf(title, description string) string {
	return ShowToast(ToastSpec{Title: title, Description: description, Kind: ToastSuccess})
}

// ToastErrorf shows an error toast: what failed, and why as the description.
func ToastErrorf(title, description string) string {
	return ShowToast(ToastSpec{Title: title, Description: description, Kind: ToastError})
}

// ToastFailure shows a failed command as an error toast: what it was, then
// the words for the error's code (never Go's own text).
func ToastFailure(what string, err error) string {
	return ToastErrorf(what, i18n.ErrorText(services.CodeOf(err)))
}

// CloseToast closes a toast by ID ("" closes every toast).
func CloseToast(id string) {
	toasts.mu.Lock()
	toasts.closed = append(toasts.closed, id)
	toasts.mu.Unlock()
	overlaysWake()
}

// Unavailable says why a command that does not apply right now did nothing
// ("Not available while listening to a live station"): one polite toast
// with a fixed ID, so a held key never stacks messages.
//
// A key held down asks again on every repeat, and MyGo announces each toast
// it is given: the reason is raised again only once the message is gone (or
// is another), so it is read once per hold.
func Unavailable(reason string) {
	const id = "command-unavailable"
	toasts.mu.Lock()
	// What a Toaster shows counts only while one is mounted.
	same := toasts.drain != nil && toasts.shown[id] == reason
	for _, q := range toasts.queue {
		same = same || q.ID == id && q.Title == reason
	}
	toasts.mu.Unlock()
	if same {
		return
	}
	ShowToast(ToastSpec{ID: id, Title: reason})
}

// Toaster makes the window's toasts: popover colours, the theme's radius
// and the kind's icon (check, info, warning, error octagon, spinning
// loader), at the bottom right, 16 from the right and 88 from the bottom
// (above the 72 DIP player bar). Mount it once, in the shell. The region is
// labelled "Notifications"; titles and descriptions are announced politely.
func Toaster() {
	c := ui.Current()
	me := &toaster{c}
	tk := theme.Current()
	flush := func() {
		toasts.mu.Lock()
		queue, closed := toasts.queue, toasts.closed
		toasts.queue, toasts.closed = nil, nil
		if toasts.shown == nil {
			toasts.shown = map[string]string{}
		}
		toasts.mu.Unlock()
		for _, id := range closed {
			c.CloseToast(id)
		}
		for _, t := range queue {
			id, title := t.ID, t.Title
			toasts.mu.Lock()
			toasts.shown[id] = title
			toasts.mu.Unlock()
			prev := t.OnClose
			t.OnClose = func() {
				toasts.mu.Lock()
				if toasts.shown[id] == title {
					delete(toasts.shown, id)
				}
				toasts.mu.Unlock()
				if prev != nil {
					prev()
				}
			}
			c.AddToast(t)
		}
	}
	// The queue is taken on the window's thread, as a posted function: of a
	// window that is gone it stays queued rather than vanish.
	mine := func() { c.Post(flush) }
	toasts.mu.Lock()
	toasts.drain, toasts.owner = mine, me
	clear(toasts.shown) // a new window shows none
	toasts.mu.Unlock()
	ui.OnCleanup(func() {
		toasts.mu.Lock()
		if toasts.owner == me { // a newer Toaster keeps what it took
			toasts.drain, toasts.owner = nil, nil
			clear(toasts.shown)
		}
		toasts.mu.Unlock()
	})
	flush()
	ui.ToastViewportBase(func(viewport ui.Element) {
		viewport.Key("toaster").Style(s.Position(s.Absolute), s.Right(0), s.Bottom(0), s.Padding(0, 16, 88, 16), s.Align(s.End), s.Gap(8))
		// The region is named while it holds a toast; MyGo announces each
		// one itself, so nothing has to exist before the message.
		viewport.Role(ui.RoleGroup).Label(i18n.T("Notifications"))
	}, func(t ui.ToastParts) {
		sh := tk.Shadow["float"]
		t.Root.Style(s.Direction(s.Horizontal), s.Width(356), s.Padding(16), s.Gap(6), s.Align(s.Start), s.Radius(tk.Radius["lg"]),
			s.Background(theme.C("popover")), s.BorderWidth(1), s.BorderColor(theme.C("border")), s.TextColor(theme.C("popover-foreground")),
			s.Shadow(s.BoxShadow{X: sh.X, Y: sh.Y, Blur: sh.Blur, Spread: sh.Spread, Color: sh.Color}))
		if !theme.ReducedMotion() {
			m := tk.Motion["float"]
			t.Root.Style(ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Duration: m.Duration, Ease: m.Ease}}),
				s.Enter(s.Opacity(0), s.Y(8)), s.Exit(s.Opacity(0)))
		}
		toastIcon(ToastKind(t.Type))
		ui.Column().Key("txt").Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			theme.Text(t.Title, "secondary").Style(s.FontWeight(500), s.TextColor(theme.C("popover-foreground")))
			if t.Description != "" {
				theme.Text(t.Description, "secondary").Style(s.TextColor(theme.C("muted-foreground")))
			}
		})
		if t.Action != "" {
			t.ActionButton().Style(s.Padding(0, 8), s.Height(24), s.Radius(tk.Radius["md"]), s.Background(theme.C("primary")),
				s.TextColor(theme.C("primary-foreground")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				theme.Text(t.Action, "meta").Style(s.FontWeight(500))
			})
		}
	})
}

// toastIcon is the icon of a toast kind: 16 DIPs, in the text colour; the
// loader spins.
func toastIcon(k ToastKind) {
	name := ""
	switch k {
	case ToastSuccess:
		name = "circle-check"
	case ToastInfo:
		name = "info"
	case ToastWarning:
		name = "triangle-alert"
	case ToastError:
		name = "octagon-x"
	case ToastLoading:
		name = "loader-circle"
	}
	if name == "" {
		return
	}
	SpinIcon(theme.Icon(name), 16, theme.C("popover-foreground"), k == ToastLoading).Style(s.Margin(2, 0, 0, 0))
}
