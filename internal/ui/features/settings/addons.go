package settings

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/collate"

	"github.com/coredev-uk/sona-go/internal/addons"
	"github.com/coredev-uk/sona-go/internal/cli"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Settings → Add-ons (site/src/content/docs/reference/addons.md, docs/design.md "Settings"): a roster.
// Sona's own add-ons come first, as status only (their accounts and switches
// are in Connections); then the installed ones, one ledger row each with its
// state in words and its switch. A row opens its permissions, settings and
// log under it, one add-on at a time. Sona draws every word: the manifest's
// labels are plain text, cleaned by the service and again here.

// addonsAPI is what the section asks of AddonsService.
type addonsAPI interface {
	List() []services.AddonInfo
	Contributions(locale string) []services.AddonContribution
	Enable(id string, approve []string) error
	Disable(id string) error
	Revoke(id, permission string) error
	Log(id string) ([]string, error)
	SetValue(id, row, value string) error
	SetSecret(id, row, value string) error
	OpenFolder() error
}

// Query keys of the add-ons: the list (kept by addons:changed) and the rows
// with their values (read again when it changes or a value is saved).
var (
	keyAddons    = store.Key{"addons", "list"}
	keyAddonRows = store.Key{"addons", "rows"}
)

// addonsStale is how long the list counts as fresh when the page is built
// again: a folder put in the add-ons directory shows when the person comes
// back to it, without an event (Sona doesn't watch the folder).
const addonsStale = 2 * time.Second

// addonList is the add-ons as Go lists them.
func (s *settings) addonList() store.Result[[]services.AddonInfo] {
	return store.Use(s.env.Queries, keyAddons, func(context.Context) ([]services.AddonInfo, error) {
		if s.addons == nil {
			return nil, nil
		}
		return s.addons.List(), nil
	}, store.Options{Stale: addonsStale})
}

// addonRows is every valid add-on's settings rows, in this language.
func (s *settings) addonRows() store.Result[[]services.AddonContribution] {
	return store.Use(s.env.Queries, keyAddonRows, func(context.Context) ([]services.AddonContribution, error) {
		if s.addons == nil {
			return nil, nil
		}
		return s.addons.Contributions(i18n.Locale()), nil
	}, store.Options{Stale: addonsStale})
}

// addonsUI is the section's state that outlives it.
type addonsUI struct {
	// open is the add-on whose details are open under its row ("" none);
	// reveal the one just opened, scrolled into view once its details show;
	// approving the one whose approval panel is open.
	open      *ui.Signal[string]
	reveal    string
	approving *ui.Signal[string]
	// busy is the add-ons with a call in flight; errs the last failure of
	// each, in words.
	busy map[string]*ui.Signal[bool]
	errs map[string]*ui.Signal[string]
	// logOpen and logs are the logs shown and what they last read.
	logOpen map[string]*ui.Signal[bool]
	logs    map[string]*ui.Signal[addonLog]
	// drafts are the text of a row's field (or the value a switch or select
	// was just set to), by "<add-on>/<row>"; they follow the row's value as
	// it changes elsewhere.
	drafts map[string]*ui.Signal[string]
	// folderBusy: Open add-ons folder is in flight.
	folderBusy *ui.Signal[bool]
}

type addonLog struct {
	lines   []string
	loading bool
	err     bool
}

func (u *addonsUI) init() {
	if u.busy == nil {
		u.open, u.approving, u.folderBusy = ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(false)
		u.busy, u.errs, u.logOpen = map[string]*ui.Signal[bool]{}, map[string]*ui.Signal[string]{}, map[string]*ui.Signal[bool]{}
		u.logs, u.drafts = map[string]*ui.Signal[addonLog]{}, map[string]*ui.Signal[string]{}
	}
}

func sigOf[T any](m map[string]*ui.Signal[T], id string, zero T, equal func(a, b T) bool) *ui.Signal[T] {
	if s, ok := m[id]; ok {
		return s
	}
	s := ui.NewSignalFunc(zero, equal)
	m[id] = s
	return s
}

func (u *addonsUI) busyOf(id string) *ui.Signal[bool] {
	return sigOf(u.busy, id, false, func(a, b bool) bool { return a == b })
}

func (u *addonsUI) errOf(id string) *ui.Signal[string] {
	return sigOf(u.errs, id, "", func(a, b string) bool { return a == b })
}

func (u *addonsUI) logOpenOf(id string) *ui.Signal[bool] {
	return sigOf(u.logOpen, id, false, func(a, b bool) bool { return a == b })
}

func (u *addonsUI) logOf(id string) *ui.Signal[addonLog] {
	return sigOf(u.logs, id, addonLog{}, nil)
}

// draft is the text of a row's field: what the row holds, until the person
// types over it. It takes the row's value again when that changes.
func (u *addonsUI) draft(key string, value func() string) *ui.Signal[string] {
	d := sigOf(u.drafts, key, ui.Untrack(value), func(a, b string) bool { return a == b })
	ui.Watch(value, func(v, _ string) { d.Set(v) })
	return d
}

// permissionText is what a permission is called and what it allows.
func permissionText(p string) (name, allows string) {
	switch p {
	case cli.PermPlaybackRead:
		return i18n.T("Playback state"), i18n.T("Sees which song plays, its progress, whether it is paused, and whether it is a favourite or in your library.")
	case cli.PermPlaybackControl:
		return i18n.T("Playback controls"), i18n.T("Can play, pause, skip, go back and seek, play an Apple Music link, and change shuffle, repeat and crossfade.")
	case cli.PermQueueRead:
		return i18n.T("The queue"), i18n.T("Can read the songs that are queued.")
	case cli.PermQueueControl:
		return i18n.T("Queue controls"), i18n.T("Can jump to a song in the queue and clear the queue.")
	case cli.PermLyricsRead:
		return i18n.T("Lyrics"), i18n.T("Can read the lyrics of the song that plays.")
	case cli.PermSearch:
		return i18n.T("Search"), i18n.T("Can search Apple Music's catalogue.")
	case cli.PermOpen:
		return i18n.T("Open Apple Music links"), i18n.T("Can ask Sona to open an Apple Music page.")
	case cli.PermVolume:
		return i18n.T("Volume"), i18n.T("Can read and change the volume.")
	case cli.PermLike:
		return i18n.T("Likes"), i18n.T("Can love or unlove the song that plays, or rate it Suggest Less.")
	case cli.PermLibrary:
		return i18n.T("Your library"), i18n.T("Can add the song that plays to your library or remove it, and list your library's playlists and albums.")
	case cli.PermPrivateRead:
		return i18n.T("Private listening, read only"), i18n.T("Can see whether private listening is on. It never hears a private listen and can't change the setting.")
	case cli.PermNetwork:
		return i18n.T("Reach the internet"), i18n.T("Can connect to any address on the network: web sites, your home network and this computer's own services.")
	}
	return addons.Sanitize(p, 40), ""
}

// addonProblemText says why Sona won't run an add-on's folder.
func addonProblemText(code string) string {
	switch code {
	case addons.ProblemUnreadable:
		return i18n.T("Sona can't read the folder or its addon.json.")
	case addons.ProblemTooLarge:
		return i18n.T("Its addon.json is larger than 64 KiB.")
	case addons.ProblemManifest:
		return i18n.T("Its addon.json isn't valid: it isn't JSON, has a field Sona doesn't know or one of the wrong type.")
	case addons.ProblemID, addons.ProblemIDMismatch:
		return i18n.T("Its ID isn't the folder's name, or isn't a valid ID.")
	case addons.ProblemReservedID:
		return i18n.T("Its ID is kept for Sona's own add-ons.")
	case addons.ProblemName:
		return i18n.T("Its name isn't plain text of 1 to 60 characters.")
	case addons.ProblemVersion:
		return i18n.T("Its version isn't a semantic version such as 1.2.0.")
	case addons.ProblemCommand:
		return i18n.T("Its command isn't a plain path inside the folder (a .wasm file, for a WebAssembly add-on).")
	case addons.ProblemRuntime:
		return i18n.T("Its runtime isn't \"native\" or \"wasm\".")
	case addons.ProblemPermission:
		return i18n.T("It asks for a permission Sona doesn't have.")
	case addons.ProblemContribution:
		return i18n.T("What it adds to Sona's menus, palette or settings isn't valid.")
	case addons.ProblemStrings:
		return i18n.T("Its translated labels don't match what it adds.")
	case addons.ProblemNoExecutable:
		return i18n.T("Its command isn't a program Sona can run: it is missing, not a regular file or not executable (for a WebAssembly add-on, not a WebAssembly module).")
	case addons.ProblemEscapes:
		return i18n.T("Its command leads out of its folder.")
	case addons.ProblemUnsafe:
		return i18n.T("The folder or the program isn't yours alone: it belongs to someone else or others may change it.")
	case addons.ProblemTooMany:
		return i18n.T("Sona reads at most 100 add-on folders.")
	}
	return i18n.T("Sona won't run it.")
}

// sandboxText says why the OS sandbox can't be set up, so that the add-on does
// not run. Sona never runs one without it.
func sandboxText(code string) string {
	switch code {
	case addons.SandboxUserNamespaceRestricted:
		return i18n.T("It doesn't run: this computer's security settings (AppArmor) stop Sona from creating the isolated space its sandbox needs. Sona never runs an add-on without the sandbox.")
	case addons.SandboxNoUserNamespace:
		return i18n.T("It doesn't run: this system doesn't let Sona create the isolated space (a user namespace) its sandbox needs. A Flatpak, a container or a kernel setting can cause that. Sona never runs an add-on without the sandbox.")
	case addons.SandboxNoSeccomp:
		return i18n.T("It doesn't run: the sandbox's system-call filter can't be set up on this computer. Sona never runs an add-on without the sandbox.")
	case addons.SandboxNoSeatbelt:
		return i18n.T("It doesn't run: macOS's sandbox tool is missing or refused Sona's rules. Sona never runs an add-on without the sandbox.")
	case addons.SandboxNoAppContainer:
		return i18n.T("It doesn't run: Windows couldn't create the AppContainer that sandboxes it. Sona never runs an add-on without the sandbox.")
	case addons.SandboxUnsupported:
		return i18n.T("It doesn't run: this system has no sandbox for add-ons, and Sona never runs an add-on without it.")
	}
	return i18n.T("It doesn't run: Sona couldn't set up its sandbox, and never runs an add-on without it. The add-on's log has the details.")
}

// unisolatedText is the muted line under one of Sona's own add-ons that runs
// without the sandbox, with the reason in plain words.
func unisolatedText(code string) string {
	switch code {
	case addons.SandboxUserNamespaceRestricted:
		return i18n.T("Running without isolation: this computer's security settings (AppArmor) stop Sona from creating the isolated space its sandbox needs. This add-on is part of Sona and has the same access Sona has.")
	case addons.SandboxNoUserNamespace:
		return i18n.T("Running without isolation: this system doesn't let Sona create the isolated space (a user namespace) its sandbox needs. A Flatpak, a container or a kernel setting can cause that. This add-on is part of Sona and has the same access Sona has.")
	case addons.SandboxNoSeccomp:
		return i18n.T("Running without isolation: the sandbox's system-call filter can't be set up on this computer. This add-on is part of Sona and has the same access Sona has.")
	case addons.SandboxNoSeatbelt:
		return i18n.T("Running without isolation: macOS's sandbox tool is missing or refused Sona's rules. This add-on is part of Sona and has the same access Sona has.")
	case addons.SandboxNoAppContainer:
		return i18n.T("Running without isolation: Windows couldn't create the AppContainer that sandboxes it. This add-on is part of Sona and has the same access Sona has.")
	case addons.SandboxUnsupported:
		return i18n.T("Running without isolation: this system has no sandbox for add-ons. This add-on is part of Sona and has the same access Sona has.")
	}
	return i18n.T("Running without isolation: Sona couldn't set up its sandbox. This add-on is part of Sona and has the same access Sona has. The add-on's log has the details.")
}

// tone is the colour of a row's state dot; the state is always also said in
// words beside it.
type tone int

const (
	toneOff tone = iota
	toneOK
	toneAttention
)

// addonState is where an add-on is: a word or two for its row, the tone of
// its dot, and, when the word alone doesn't say what to do, a sentence under
// it.
func addonState(a services.AddonInfo) (word string, t tone, reason string) {
	switch a.State {
	case services.AddonRunning:
		// Running without the sandbox is said on the row as "Not isolated"
		// (addonRunsAs) and in full in its details, so a healthy row stays one
		// line.
		return i18n.T("Running"), toneOK, ""
	case services.AddonStarting:
		if a.Reason != "" { // tried again after a run that ended
			return i18n.T("Starting again"), toneAttention, endedText(a.Reason) + " " + i18n.T("Sona is trying again.")
		}
		return i18n.T("Starting"), toneOK, ""
	case services.AddonIdle:
		return i18n.T("On"), toneOK, i18n.T("It starts when Sona has something for it to do.")
	case services.AddonRestarting:
		return i18n.T("Restarting"), toneAttention, endedText(a.Reason) + " " + i18n.T("Sona starts it again in a moment.")
	case services.AddonCrashed:
		return i18n.T("Switched off"), toneAttention, endedText(a.Reason) + " " + i18n.T("That happened too many times in a row. Turn it on to try again.")
	case services.AddonNeedsApproval:
		return i18n.T("Needs your approval"), toneAttention, i18n.T("It asks for a permission you haven't approved. It doesn't run until you do.")
	case services.AddonInvalid:
		return i18n.T("Won't run"), toneAttention, addonProblemText(a.Problem)
	case services.AddonNoSandbox:
		return i18n.T("Can't run"), toneAttention, sandboxText(a.Sandbox)
	}
	if a.Bundled {
		return i18n.T("Not in use"), toneOff, ""
	}
	return i18n.T("Off"), toneOff, ""
}

// endedText is how an add-on's last run ended (AddonInfo.Reason), in a
// sentence. Its log has the program's own words.
func endedText(r services.AddonReason) string {
	switch r {
	case services.AddonReasonStartFailed:
		return i18n.T("Sona couldn't start its program.")
	case services.AddonReasonEndedAtStart:
		return i18n.T("Its program ended before it said hello. Its log may say why.")
	case services.AddonReasonNoHello:
		return i18n.T("Its program didn't say hello in time.")
	}
	return i18n.T("It stopped on its own.")
}

// needsYou reports an add-on whose row asks for the person: one that can't
// run, was switched off, or waits for an approval.
func needsYou(a services.AddonInfo) bool {
	_, t, _ := addonState(a)
	return t == toneAttention
}

// addonsSection is Settings → Add-ons.
func (s *settings) addonsSection() {
	s.section(3, func(caps services.Capabilities) {
		if !caps.Addons {
			s.stack(func() {
				s.group("addons-installed", i18n.T("Installed"), "", func() {
					s.unavailableRow("addons-folder", i18n.T("Add-ons folder"), "")
				})
			})
			return
		}
		u := stateOf[addonsUI](s, "addons")
		u.init()
		list := ui.NewMemoFunc(s.addonList, nil)
		rows := ui.NewMemoFunc(s.addonRows, nil)
		info := func(id string) func() services.AddonInfo {
			return func() services.AddonInfo {
				for _, a := range list.Get().Data {
					if a.ID == id {
						return a
					}
				}
				return services.AddonInfo{ID: id}
			}
		}
		rowsFor := func(id string) func() []services.AddonRow {
			return func() []services.AddonRow {
				r := rows.Get()
				return rowsOf(r.Data, id)
			}
		}
		ids := func(bundled bool) func() []string {
			return func() []string {
				var picked []services.AddonInfo
				for _, a := range list.Get().Data {
					if a.Bundled == bundled {
						picked = append(picked, a)
					}
				}
				if !bundled {
					// By the name people see, not the folder's.
					coll := i18n.Collator(collate.Numeric)
					slices.SortStableFunc(picked, func(x, y services.AddonInfo) int {
						return coll.CompareString(addonName(x), addonName(y))
					})
				}
				out := make([]string, len(picked))
				for i, a := range picked {
					out[i] = a.ID
				}
				return out
			}
		}
		own := ui.NewMemoFunc(ids(true), slices.Equal)
		installed := ui.NewMemoFunc(ids(false), slices.Equal)
		key := func(id string) string { return id }
		s.stack(func() {
			ui.Show(func() bool { return len(own.Get()) > 0 }, func() {
				s.group("addons-own", i18n.T("Sona's Own"), i18n.T("Part of Sona. Their accounts are in Connections."), func() {
					ui.For(own, key, func(id string) { s.addonEntry(u, id, info(id), rowsFor(id)) })
				})
			})
			s.group("addons-installed", i18n.T("Installed"),
				i18n.T("Programs you add. Each runs in a sandbox with only what you approve, so turn on only add-ons you trust."), func() {
					ui.Show(func() bool { return !list.Get().HasData }, s.addonsLoading)
					ui.Show(func() bool { r := list.Get(); return r.HasData && r.Err != nil }, func() {
						ui.Column().Key("addons-error").Style(style.Width(style.Fill), style.Padding(rowPadY, 0)).Children(func() {
							kit.AlertLine(func() string {
								return i18n.T("Couldn't read the add-ons: {statusError}", "statusError", i18n.ErrorMessage(list.Get().Err))
							})
						})
					})
					ui.Show(func() bool { r := list.Get(); return r.HasData && r.Err == nil && len(installed.Get()) == 0 }, func() {
						ui.Column().Key("addons-none").Style(style.Width(style.Fill), style.Padding(rowPadY, 0)).Children(func() {
							kit.EmptyState(i18n.T("No add-ons installed"),
								i18n.T("Add-ons you install show here, each with its switch."), kit.EmptyOpts{})
						})
					})
					ui.For(installed, key, func(id string) { s.addonEntry(u, id, info(id), rowsFor(id)) })
					s.addonsFolderRow(u)
				})
		})
	})
}

// addonsLoading is the roster's rows in their shape while the list loads.
func (s *settings) addonsLoading() {
	ui.Column().Key("addons-loading").Style(style.Width(style.Fill)).Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
		for range 2 {
			ui.Column().Style(style.Width(style.Fill)).Children(func() {
				s.line()
				ui.Column().Style(style.Gap(8), style.Padding(rowPadY, 0)).Children(func() {
					kit.Bar(160, 14)
					kit.Bar(220, 12)
				})
			})
		}
	})
}

// rowsOf is the settings rows of one add-on.
func rowsOf(list []services.AddonContribution, id string) []services.AddonRow {
	for _, c := range list {
		if c.ID == id {
			return c.Rows
		}
	}
	return nil
}

// addonsFolderRow is Open add-ons folder: how an add-on is installed.
func (s *settings) addonsFolderRow(u *addonsUI) {
	var open ui.Element
	s.row(rowOpts{
		ID: "addons-folder", Title: i18n.T("Add-ons folder"),
		Desc:  i18n.T("Put an add-on's folder here to install it. Sona doesn't run it until you turn it on."),
		Focus: &open,
	}, func() ui.Element {
		open = kit.Button(i18n.T("Open add-ons folder"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "folder-open", Disabled: u.folderBusy}).OnClick(func() {
			u.folderBusy.Set(true)
			calls := s.addons
			go func() {
				err := calls.OpenFolder()
				s.env.Post(func() {
					u.folderBusy.Set(false)
					if err != nil {
						kit.ToastFailure(i18n.T("Couldn't open the add-ons folder"), err)
					}
				})
			}()
		})
		kit.Button(i18n.T("Look again"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, A11yLabel: i18n.T("Look in the add-ons folder again")}).OnClick(func() {
			s.env.Queries.Invalidate(keyAddons, keyAddonRows)
		})
		return open
	})
}

// addonName is what the add-on is called on its row.
func addonName(a services.AddonInfo) string {
	if name := clean(a.Name, 60); name != "" {
		return name
	}
	return clean(a.ID, 60)
}

// addonAbout is an add-on's version and description, in one meta line.
func addonAbout(a services.AddonInfo) string {
	about := clean(a.Description, 300)
	if a.Version != "" && !a.Bundled {
		about = i18n.Meta(i18n.T("Version {version}", "version", clean(a.Version, 40)), about)
	}
	return about
}

// addonEntry is one add-on's row in the roster: its name and its state in
// words, and at the right its switch (an installed one) or the way to
// Connections (one of Sona's own). The row is a disclosure where there is
// something to open; while open, the row and its details are one block on
// --raised. Under it, the approval panel and a failed call. The row is made
// once for the add-on and follows its info.
func (s *settings) addonEntry(u *addonsUI, id string, info func() services.AddonInfo, rows func() []services.AddonRow) {
	name := func() string { return addonName(info()) }
	// A refused add-on whose manifest couldn't be read has nothing to show
	// but its reason, which its row already says.
	expandable := func() bool { a := info(); return a.State != services.AddonInvalid || addonAbout(a) != "" }
	open := func() bool { return expandable() && u.open.Get() == id }
	s.tell(func() string {
		word, _, _ := addonState(info())
		return i18n.Meta(name(), word)
	})
	tk := theme.Current()
	ui.Column().Key("addon:" + id).Style(style.Width(style.Fill)).Children(func() {
		s.line()
		// The block reaches rowWashInset past the text column on both sides,
		// as a Settings row's wash does, so the row's wash and its details
		// share their edges.
		ui.Column().Key("block").Style(style.AlignSelf(style.Stretch), style.Radius(tk.Radius["lg"]), style.Dynamic(func() style.Attr {
			if open() {
				return style.Of(style.Background(theme.C("raised")), style.Margin(0, -rowWashInset, rowPadY, -rowWashInset))
			}
			return style.Margin(0, -rowWashInset)
		})).Children(func() {
			// The control sits level with the name line (a 20 DIP line),
			// however many lines the state takes under it.
			head := ui.Row().Key("head").Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(rowGap), style.Padding(rowPadY-6, rowWashInset), style.Radius(tk.Radius["md"]),
				style.Hover(style.Background(theme.C("hover"))), theme.FadeStyle("feedback"))
			head.Children(func() {
				s.addonHead(u, id, info, name, expandable, open)
				ui.Show(func() bool { return info().Bundled }, func() { s.connectionsLink(name()) })
				ui.Show(func() bool { a := info(); return !a.Bundled && a.State != services.AddonInvalid }, func() { s.addonSwitch(u, id, info, name()) })
			})
			ui.Watch(open, func(now, _ bool) {
				if now && u.reveal == id {
					// Opening a row closes the one above it: keep this one in view.
					u.reveal = ""
					head.ScrollIntoView(ui.ScrollIntoViewOptions{})
				}
			})
			ui.Show(open, func() { s.addonDetails(u, id, info, name(), rows) })
		})
		ui.Show(func() bool { return u.approving.Get() == id }, func() { s.addonApproval(u, id, info, name()) })
		ui.Show(func() bool { return u.errOf(id).Get() != "" }, func() {
			ui.Column().Key("err").Style(style.Width(style.Fill), style.Padding(0, 0, rowPadY, 0)).Children(func() { kit.AlertLine(u.errOf(id)) })
		})
	})
}

// addonHead is the row's text: the chevron and the name, then the state dot,
// the state in words and how it runs, and the sentence under it when there
// is one. Where there is something to open it is one button, a disclosure;
// otherwise plain text, the name still where a chevron would put it.
func (s *settings) addonHead(u *addonsUI, id string, info func() services.AddonInfo, name func() string, expandable, open func() bool) {
	tk := theme.Current()
	state := func() (line, reason string, t tone) {
		a := info()
		word, t, reason := addonState(a)
		line = word
		if a.Restarts > 0 && a.State != services.AddonCrashed {
			line = i18n.Meta(line, i18n.T("{n, plural, one {stopped once} other {stopped # times}}", "n", a.Restarts))
		}
		if how := addonRunsAs(a); how != "" {
			line = i18n.Meta(line, how)
		}
		return line, reason, t
	}
	text := func(withChevron bool) {
		ui.Column().Key("text").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Align(style.Start)).Children(func() {
			ui.Row().Key("name").Style(style.Align(style.Center), style.Gap(6)).Children(func() {
				if withChevron {
					ic := theme.Glyph("chevron-right", 14, theme.GlyphOpts{Color: theme.C("ink-muted")})
					target := func() float32 {
						if open() {
							return 90
						}
						return 0
					}
					if theme.ReducedMotion() {
						ic.Style(style.Dynamic(func() style.Attr { return style.Rotate(target()) }))
					} else {
						turn := ui.AnimateTo(target, ui.Animation{Duration: tk.Motion["press"].Duration})
						ic.Style(style.Dynamic(func() style.Attr { return style.Rotate(turn.Get()) }))
					}
				} else {
					ui.Box().Key("slot").Style(style.Width(14), style.Height(14), style.NoShrink(true))
				}
				theme.Text(name, "label").Style(style.TextColor(theme.C("ink")), style.Shrink(1), style.MinWidth(0))
			})
			ui.Row().Key("state").Style(style.Align(style.Center), style.Gap(8), style.Margin(2, 0, 0, 20)).Children(func() {
				dot := theme.C("ink-faint")
				ui.Box().Key("dot").Style(style.Width(7), style.Height(7), style.NoShrink(true), style.Radius(tk.Radius["full"]), style.Dynamic(func() style.Attr {
					switch _, _, t := state(); t {
					case toneOK:
						return style.Background(theme.C("positive"))
					case toneAttention:
						return style.Background(theme.C("danger"))
					}
					return style.Background(dot)
				}))
				theme.Text(func() string { l, _, _ := state(); return l }, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.Shrink(1), style.MinWidth(0))
			})
			ui.Show(func() bool { _, r, _ := state(); return r != "" }, func() {
				theme.Text(func() string { _, r, _ := state(); return r }, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.MaxWidth(rowTextWidth), style.Margin(2, 0, 0, 35))
			})
		})
	}
	ui.Show(func() bool { return !expandable() }, func() {
		ui.Column().Key("plain").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Role(ui.RoleGroup).Label(name).Children(func() { text(false) })
	})
	ui.Show(expandable, func() {
		ui.ButtonBase().Key("open").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Role(ui.RoleDisclosure).Expanded(open).
			Label(name).Description(func() string { l, r, _ := state(); return strings.TrimSpace(l + ". " + r) }).
			Children(func() { text(true) }).
			OnClick(func() {
				if open() {
					u.open.Set("")
				} else {
					u.open.Set(id)
					u.reveal = id
				}
			})
	})
}

// addonRunsAs is how an add-on runs, in a word or two: inside Sona as
// WebAssembly, or in its sandbox, with the internet when that is approved.
// Sona's own say only when they run without the sandbox: they are part of
// Sona.
func addonRunsAs(a services.AddonInfo) string {
	if a.Bundled {
		if a.Unsandboxed != "" && a.State == services.AddonRunning {
			return i18n.T("Not isolated")
		}
		return ""
	}
	if a.State == services.AddonInvalid {
		return ""
	}
	if a.Runtime == addons.RuntimeWasm {
		return i18n.T("WebAssembly")
	}
	if slices.Contains(a.Granted, cli.PermNetwork) {
		return i18n.Meta(i18n.T("Sandboxed"), i18n.T("Internet"))
	}
	return i18n.T("Sandboxed")
}

// connectionsLink is the way from one of Sona's own add-ons to where its
// account and switch are.
func (s *settings) connectionsLink(name string) {
	tk := theme.Current()
	ink, muted := theme.C("ink"), theme.C("ink-muted")
	ui.ButtonBase().Key("connections").Role(ui.RoleLink).Label(i18n.T("Manage {name} in Connections", "name", name)).
		Style(style.Height(28), style.Padding(0, 8, 0, 8), style.Gap(2), style.Radius(tk.Radius["md"]), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Margin(2, 0, 0, 0),
			style.TextColor(muted), style.Hover(style.Background(theme.C("hover")), style.TextColor(ink)), theme.FadeStyle("feedback")).
		Children(func() {
			theme.Text(i18n.T("Connections"), "secondary").Style(style.SingleLine(true))
			theme.Glyph("chevron-right", 14, theme.GlyphOpts{Color: muted, Inherit: true})
		}).
		OnClick(func() {
			s.env.Nav.Replace(settingsPath + "?section=" + secConnections)
		})
}

// clean is plain text of at most n bytes; the service cleans it already.
func clean(text string, n int) string { return strings.TrimSpace(addons.Sanitize(text, n)) }

// addonSwitch is the on/off switch at the right of an installed add-on's row.
// Turning it on asks first, in a panel under the row, naming each permission;
// turning it off stops the add-on at once.
func (s *settings) addonSwitch(u *addonsUI, id string, info func() services.AddonInfo, name string) {
	on := bound(func() bool {
		a := info()
		return a.Enabled && a.State != services.AddonNeedsApproval || u.approving.Get() == id
	})
	kit.Switch(on, kit.SwitchOpts{A11yLabel: i18n.T("Turn on {name}", "name", name), Disabled: u.busyOf(id)}).Style(style.NoShrink(true), style.Margin(7, 0, 0, 0)).OnChange(func() {
		switch {
		case on.Peek():
			// Never on without the person seeing what it asks for.
			u.approving.Set(id)
			u.errOf(id).Set("")
		case u.approving.Peek() == id:
			u.approving.Set("")
		default:
			s.addonCall(u, id, func() error { return s.addons.Disable(id) })
		}
	})
	// Closing the panel (Cancel, Escape) puts the switch back as the add-on is.
	ui.Watch(func() string { return u.approving.Get() }, func(now, prev string) {
		if prev == id && now != id {
			on.Set(ui.Untrack(func() bool { a := info(); return a.Enabled && a.State != services.AddonNeedsApproval }))
		}
	})
}

// addonApproval is the panel under the row: what the add-on asks for and
// what that is worth, then Turn on or Cancel (Escape cancels). The permissions
// approved are the ones shown.
func (s *settings) addonApproval(u *addonsUI, id string, info func() services.AddonInfo, name string) {
	a := ui.Untrack(info)
	title := i18n.T("Turn on {name}?", "name", name)
	kit.AnnounceMounted(title)
	ui.Column().Key("approve").Style(style.Width(style.Fill), style.Gap(10), style.Padding(14, 16), style.Margin(0, 0, rowPadY, 0), style.Radius(theme.Current().Radius["lg"]), style.Background(theme.C("raised")), style.BorderWidth(1), style.BorderColor(theme.C("control-line"))).
		Role(ui.RoleGroup).Label(title).OnShortcut(0, ui.KeyEscape, func() { u.approving.Set("") }).Children(func() {
		theme.Text(title, "label").Style(style.TextColor(theme.C("ink")))
		if len(a.Permissions) == 0 {
			theme.Text(i18n.T("It asks for no permissions."), "secondary").Style(style.TextColor(theme.C("ink-muted")))
		} else {
			theme.Text(i18n.T("It asks for these permissions:"), "secondary").Style(style.TextColor(theme.C("ink-muted")))
			s.permissionList(name, a.Permissions, nil)
		}
		note := i18n.T("It runs in a sandbox: it reads only its own folder, writes only its own data folder and reaches the internet only if you approve that.")
		if a.Runtime == addons.RuntimeWasm {
			note = i18n.T("It runs inside Sona as a WebAssembly module. It can use only its own data folder and can't reach the network: permissions limit what Sona gives it.")
		}
		theme.Text(note, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.MaxWidth(rowTextWidth))
		ui.Row().Key("buttons").Style(style.Gap(8)).Children(func() {
			kit.Button(i18n.T("Turn on"), kit.ButtonOpts{Size: kit.SizeSM, Disabled: u.busyOf(id), A11yLabel: i18n.T("Turn on {name}", "name", name)}).OnClick(func() {
				approve := slices.Clone(a.Permissions)
				u.approving.Set("")
				s.addonCall(u, id, func() error { return s.addons.Enable(id, approve) })
			})
			// The focus starts on Cancel, so Escape and Enter act on the
			// panel and the switch stays where it was.
			kit.Button(i18n.T("Cancel"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).AutoFocus().OnClick(func() { u.approving.Set("") })
		})
	})
}

// facetWidth is the column an add-on's details name their parts in.
const facetWidth = 104

// addonDetails is an add-on's opened row: why it runs without isolation
// (one of Sona's own, where the sandbox can't be set up), its version and
// description, then its permissions, its settings rows and its log, each
// named in a column of its own, in the row's --raised block.
func (s *settings) addonDetails(u *addonsUI, id string, info func() services.AddonInfo, name string, rows func() []services.AddonRow) {
	facet := func(key, title string, body func()) {
		ui.Row().Key("facet:"+key).Style(style.Width(style.Fill), style.Gap(16), style.Align(style.Start), style.Padding(12, 0)).Children(func() {
			theme.Text(title, "secondary").Style(style.FontWeight(600), style.TextColor(theme.C("ink")), style.Width(facetWidth), style.NoShrink(true), style.Margin(1, 0, 0, 0))
			ui.Column().Key("body").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(12)).Children(body)
		})
	}
	// The label column lines up with the name above it: rowWashInset into
	// the block, then the chevron's 20 DIP.
	ui.Column().Key("details").Style(style.Width(style.Fill), style.Padding(2, rowWashInset, 10, rowWashInset+20)).Role(ui.RoleGroup).Label(name).Children(func() {
		ui.Show(func() bool { a := info(); return a.Unsandboxed != "" && a.State == services.AddonRunning }, func() {
			facet("isolation", i18n.T("Isolation"), func() {
				theme.Text(func() string { return unisolatedText(info().Unsandboxed) }, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.MaxWidth(rowTextWidth))
			})
		})
		ui.Show(func() bool { return addonAbout(info()) != "" }, func() {
			facet("about", i18n.T("About"), func() {
				theme.Text(func() string { return addonAbout(info()) }, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.MaxWidth(rowTextWidth))
			})
		})
		// Nothing runs for an invalid add-on: no permissions to show, no
		// rows, no log.
		ui.Show(func() bool { return info().State != services.AddonInvalid }, func() {
			facet("permissions", i18n.T("Permissions"), func() { s.addonPermissions(u, id, info, name) })
			ui.Show(func() bool { return len(rows()) > 0 }, func() {
				facet("settings", i18n.T("Settings"), func() {
					ids := ui.NewMemoFunc(func() []string {
						var ids []string
						for _, r := range rows() {
							ids = append(ids, r.ID)
						}
						return ids
					}, slices.Equal)
					ui.For(ids, func(rid string) string { return rid }, func(rid string) {
						s.addonRow(u, id, name, rid, func() (services.AddonRow, bool) {
							for _, r := range rows() {
								if r.ID == rid {
									return r, true
								}
							}
							return services.AddonRow{}, false
						})
					})
				})
			})
			facet("log", i18n.T("Log"), func() { s.addonLog(u, id, name) })
		})
	})
}

// permissionList is the permissions as a list: each one's name and what it
// allows, and, with granted given, whether it is approved and a Revoke
// button. granted is followed.
func (s *settings) permissionList(addon string, asked []string, granted func(string) (bool, func())) {
	ui.Column().Key("perms").Style(style.Width(style.Fill), style.Gap(8)).Role(ui.RoleList).Label(i18n.T("Permissions")).Children(func() {
		for _, p := range asked {
			name, allows := permissionText(p)
			ui.Row().Key("perm:"+p).Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Start)).Role(ui.RoleListItem).Children(func() {
				ui.Column().Key("t").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.MaxWidth(rowTextWidth)).Children(func() {
					theme.Text(name, "label").Style(style.TextColor(theme.C("ink")))
					if allows != "" {
						theme.Text(allows, "secondary").Style(style.TextColor(theme.C("ink-muted")))
					}
				})
				if granted != nil {
					// The state of the permission is made again as it changes.
					ui.Dynamic(func() {
						ok, revoke := granted(p)
						if !ok {
							theme.Text(i18n.T("Not approved"), "meta").Style(style.TextColor(theme.C("ink-muted")), style.NoShrink(true))
						} else if revoke != nil {
							kit.Button(i18n.T("Revoke"), kit.ButtonOpts{
								Variant: kit.Ghost, Size: kit.SizeSM, A11yLabel: i18n.T("Revoke {permission}", "permission", name+" · "+addon),
							}).OnClick(revoke)
						}
					})
				}
			})
		}
	})
}

// addonPermissions is what an add-on asks for, whether each is approved, and
// Revoke on the approved ones (it takes effect on the add-on's very next
// call). Sona's own have nothing to revoke: they are part of Sona.
func (s *settings) addonPermissions(u *addonsUI, id string, info func() services.AddonInfo, name string) {
	ui.Dynamic(func() {
		a := info()
		if len(a.Permissions) == 0 {
			theme.Text(i18n.T("It asks for no permissions."), "secondary").Style(style.TextColor(theme.C("ink-muted")))
			return
		}
		s.permissionList(name, a.Permissions, func(p string) (bool, func()) {
			if !slices.Contains(info().Granted, p) {
				return false, nil
			}
			if a.Bundled {
				return true, nil
			}
			return true, func() { s.addonCall(u, id, func() error { return s.addons.Revoke(id, p) }) }
		})
	})
}

// addonCall runs one call off the main thread, then reads the add-ons and
// their rows again. A failure is a sentence under the add-on's switch.
func (s *settings) addonCall(u *addonsUI, id string, call func() error) {
	if u.busyOf(id).Peek() {
		return
	}
	u.busyOf(id).Set(true)
	u.errOf(id).Set("")
	calls := s.addons
	go func() {
		err := call()
		list := calls.List()
		s.env.Post(func() {
			u.busyOf(id).Set(false)
			if err != nil {
				u.errOf(id).Set(addonErrorText(err))
			}
			store.Set(s.env.Queries, keyAddons, list)
			s.env.Queries.Invalidate(keyAddonRows)
		})
	}()
}

// addonErrorText is what a failed call says.
func addonErrorText(err error) string {
	switch services.CodeOf(err) {
	case services.CodeNotFound:
		return i18n.T("That add-on isn't in the folder any more.")
	case services.CodeInvalidArgument:
		return i18n.T("Sona couldn't do that: the add-on changed since you looked. Check what it asks for and try again.")
	}
	return i18n.T("Sona couldn't do that: {why}", "why", i18n.ErrorMessage(err))
}

// panelRow is one line of an opened add-on's settings: its label and what it
// does, and its control at the right, or under it (wide), full width.
func panelRow(key, title string, desc func() string, below bool, control func()) (label ui.Element) {
	text := func() {
		ui.Column().Key("t").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.MaxWidth(rowTextWidth)).Children(func() {
			label = theme.Text(title, "label").Style(style.TextColor(theme.C("ink")))
			if desc != nil {
				theme.Text(desc, "secondary").Style(style.TextColor(theme.C("ink-muted")))
			}
		})
	}
	if below {
		ui.Column().Key("prow:"+key).Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			text()
			control()
		})
		return label
	}
	ui.Row().Key("prow:"+key).Style(style.Width(style.Fill), style.Gap(rowGap), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
		text()
		ui.Row().Key("c").Style(style.NoShrink(true), style.Align(style.Center), style.Gap(8)).Children(control)
	})
	return label
}

// addonRow is one settings row of an add-on, in its Settings: a switch, a
// field, a select, or a secret. Values save at once (a field with Save or
// Enter); a secret is kept in the keyring and never shown again. row gives
// the row as it is now.
func (s *settings) addonRow(u *addonsUI, aid, name, rid string, row func() (services.AddonRow, bool)) {
	r0, _ := row()
	label := clean(r0.Label, 60)
	if label == "" {
		return
	}
	cur := func() services.AddonRow { r, _ := row(); return r }
	// A row with no description has no line for it.
	var desc func() string
	if clean(r0.Description, 200) != "" {
		desc = func() string { return clean(cur().Description, 200) }
	}
	key := aid + "/" + rid
	busy := u.busyOf(aid)
	save := func(value string) {
		s.addonCall(u, aid, func() error { return s.addons.SetValue(aid, rid, value) })
	}
	switch r0.Kind {
	case "toggle":
		d := u.draft(key, func() string { return cur().Value })
		var sw ui.Element
		title := panelRow(rid, label, desc, false, func() {
			on := bound(func() bool { return d.Get() == "true" })
			sw = kit.Switch(on, kit.SwitchOpts{A11yLabel: label, Disabled: busy}).OnChange(func() {
				d.Set(map[bool]string{true: "true", false: "false"}[on.Peek()])
				save(d.Peek())
			})
		})
		// The title is the switch's label: a click on it flips the switch,
		// as a Settings row's does.
		title.OnClick(func() {
			if busy.Peek() {
				return
			}
			d.Set(map[bool]string{true: "false", false: "true"}[d.Peek() == "true"])
			save(d.Peek())
			sw.Focus()
		})
	case "choice":
		d := u.draft(key, func() string { return cur().Value })
		items := make([]kit.SelectItem, 0, len(r0.Options))
		for _, o := range r0.Options {
			items = append(items, kit.SelectItem{Value: o.Value, Label: clean(o.Label, 60)})
		}
		var sel ui.Element
		title := panelRow(rid, label, desc, false, func() {
			v := bound(d.Get)
			sel = kit.Select(v, items, kit.SelectOpts{Small: true, A11yLabel: label, Disabled: busy})
			sel.Style(style.Width(func() float32 { return selectWidthFor(items, v.Get()) }))
			sel.OnChange(func() {
				if n := v.Peek(); n != d.Peek() {
					d.Set(n)
					save(n)
				}
			})
		})
		title.OnClick(func() { sel.Focus() })
	case "text":
		d := u.draft(key, func() string { return cur().Value })
		var in *ui.TextInputElement
		title := panelRow(rid, label, desc, true, func() {
			ui.Row().Key("field:"+rid).Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				changed := func() bool { return d.Get() != cur().Value }
				submit := func() {
					if changed() && !busy.Peek() {
						save(d.Peek())
					}
				}
				field := kit.Input(d, kit.InputOpts{A11yLabel: label, Disabled: busy})
				field.OnSubmit(submit)
				field.Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(32))
				in = field
				kit.Button(i18n.T("Save"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Disabled: func() bool { return busy.Get() || !changed() }, A11yLabel: i18n.T("Save {label} · {name}", "label", label, "name", name)}).OnClick(submit)
			})
		})
		title.OnClick(func() { in.Focus() })
	case "secret":
		// A secret is never sent to the window: only that one is stored.
		d := sigOf(u.drafts, key, "", func(a, b string) bool { return a == b })
		note := func() string {
			if cur().Saved {
				return i18n.T("Saved in your system keyring. It isn't shown again.")
			}
			return i18n.T("Nothing is saved.")
		}
		var in *ui.TextInputElement
		title := panelRow(rid, label, func() string { return strings.TrimSpace(clean(cur().Description, 200) + " " + note()) }, true, func() {
			ui.Row().Key("field:"+rid).Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				ready := func() bool { return strings.TrimSpace(d.Get()) != "" }
				submit := func() {
					if ready() && !busy.Peek() {
						value := d.Peek()
						d.Set("")
						s.addonCall(u, aid, func() error { return s.addons.SetSecret(aid, rid, value) })
					}
				}
				field := kit.Input(d, kit.InputOpts{A11yLabel: label, Password: true, Placeholder: func() string {
					if cur().Saved {
						return i18n.T("Saved")
					}
					return ""
				}, Disabled: busy})
				field.OnSubmit(submit)
				field.Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(32))
				in = field
				kit.Button(i18n.T("Save"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Disabled: func() bool { return busy.Get() || !ready() }, A11yLabel: i18n.T("Save {label} · {name}", "label", label, "name", name)}).OnClick(submit)
				ui.Show(func() bool { return cur().Saved }, func() {
					kit.Button(i18n.T("Remove"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Disabled: busy, A11yLabel: i18n.T("Remove {label} · {name}", "label", label, "name", name)}).OnClick(func() {
						s.addonCall(u, aid, func() error { return s.addons.SetSecret(aid, rid, "") })
					})
				})
			})
		})
		title.OnClick(func() { in.Focus() })
	}
}

// addonLog is an opened add-on's Log: its last lines, read when the person
// asks (Show log) and again with Refresh. The lines are the add-on's own
// words, plain text, selectable as a block.
func (s *settings) addonLog(u *addonsUI, id, name string) {
	open := u.logOpenOf(id)
	l := u.logOf(id)
	panelRow("log", i18n.T("What it wrote to its standard error"), func() string { return i18n.T("The last 200 lines.") }, false, func() {
		label := func() string {
			if open.Get() {
				return i18n.T("Hide log")
			}
			return i18n.T("Show log")
		}
		ui.Show(open.Get, func() {
			kit.Button(i18n.T("Refresh"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Disabled: func() bool { return l.Get().loading }, A11yLabel: i18n.T("Refresh the log of {name}", "name", name)}).OnClick(func() {
				s.readLog(u, id)
			})
		})
		kit.Button(label, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, A11yLabel: func() string { return label() + " · " + name }}).OnClick(func() {
			was := open.Peek()
			open.Set(!was)
			if !was {
				s.readLog(u, id)
			}
		})
	})
	ui.Show(open.Get, func() { s.logLines(l) })
}

// readLog reads the log off the main thread.
func (s *settings) readLog(u *addonsUI, id string) {
	l := u.logOf(id)
	if l.Peek().loading {
		return
	}
	l.Update(func(v addonLog) addonLog { v.loading = true; return v })
	calls := s.addons
	go func() {
		lines, err := calls.Log(id)
		s.env.Post(func() { l.Set(addonLog{lines: lines, err: err != nil}) })
	}()
}

// logLines draws the lines in a scroll box, newest last.
func (s *settings) logLines(l *ui.Signal[addonLog]) {
	msg := func() string {
		v := l.Get()
		switch {
		case v.loading && len(v.lines) == 0:
			return i18n.T("Reading the log…")
		case v.err:
			return i18n.T("Couldn't read the log.")
		case len(v.lines) == 0:
			return i18n.T("Nothing logged yet.")
		}
		return ""
	}
	ui.Column().Key("lines").Style(style.Width(style.Fill), style.Padding(10, 12), style.Radius(theme.Current().Radius["md"]), style.Background(theme.C("raised")), style.BorderWidth(1), style.BorderColor(theme.C("control-line"))).Role(ui.RoleLog).Label(i18n.T("Log")).Children(func() {
		ui.Show(func() bool { return msg() != "" }, func() {
			theme.Text(msg, "secondary").Style(style.TextColor(theme.C("ink-muted")))
		}, func() {
			bars := ui.NewScrollState()
			ui.ScrollView().Key("scroll").TrackScroll(bars).Style(style.Width(style.Fill), style.MaxHeight(240), kit.BarRoom(0, bars)).Children(func() {
				ui.Column().Key("text").Style(style.Width(style.Fill)).Selectable().Children(func() {
					ui.Dynamic(func() {
						for _, line := range l.Get().lines {
							theme.Text(line, "secondary").Style(style.TextColor(theme.C("ink")))
						}
					})
				})
			})
		})
	})
}

// addonsSummary is the section's line in the list: how many add-ons are
// installed, and how many need the person (or how many are on).
func (s *settings) addonsSummary() string {
	list := s.addonList()
	if !list.HasData {
		return i18n.T("None installed")
	}
	installed, on, attention := 0, 0, 0
	for _, a := range list.Data {
		if needsYou(a) {
			attention++
		}
		if a.Bundled {
			continue
		}
		installed++
		if a.Enabled {
			on++
		}
	}
	first := i18n.T("None installed")
	if installed > 0 {
		first = i18n.T("{n, plural, one {# installed} other {# installed}}", "n", installed)
	}
	switch {
	case attention > 0:
		return i18n.Meta(first, i18n.T("{n, plural, one {# needs you} other {# need you}}", "n", attention))
	case installed > 0:
		return i18n.Meta(first, i18n.T("{n, plural, one {# on} other {# on}}", "n", on))
	}
	return first
}
