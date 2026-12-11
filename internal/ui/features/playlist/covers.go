package playlist

import (
	"context"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The cover picker's geometry, in DIPs: four tiles across the dialog's
// content (480 less its padding and border), in as many rows as the options
// need; the rows scroll when the window is too short for them.
const (
	coverTileW   = 92
	coverFrame   = 4 // the ring a chosen tile draws around its cover, and the room for it
	coverGapPx   = 16
	coverColumns = 4
	// coverChrome is what the dialog holds besides the grid: header, notice, upload
	// row and limits, footer and padding.
	coverChrome = 330
	// coverRing is the room the scroll area leaves round the grid for the focus ring.
	coverRing = 3
	// coverDialogW is the dialog's widest.
	coverDialogW = 480
)

// keyCovers is a library playlist's cover picker; it sits under the
// playlist's own key, so whatever refreshes the playlist (a track edit moves
// its colours) refreshes it too.
func keyCovers(id string) store.Key { return append(keyDetail(id), "covers") }

// covers is a library playlist's cover options, from SQLite and the artwork
// cache.
func (p *playlists) covers(id string) store.Result[services.PlaylistCovers] {
	return store.Use(p.env.Queries, keyCovers(id), func(ctx context.Context) (services.PlaylistCovers, error) {
		return p.api.CoverOptions(ctx, id)
	}, store.Options{Stale: store.Forever})
}

// changeCover opens the cover picker of library playlist id.
func (p *playlists) changeCover(id, name string) {
	p.dialogs.show(dialogState{kind: dialogCover, id: id, name: name})
}

// coverLabel is the words for a cover option.
func coverLabel(o services.CoverOption) string {
	switch o.Kind {
	case "auto":
		// translators: A choice of playlist cover: the one Sona picks by itself (Apple's artwork, or the playlist's albums as a mosaic).
		return i18n.TC("playlist cover", "Automatic")
	case "none":
		// translators: A choice of playlist cover: no picture, the plain placeholder.
		return i18n.TC("playlist cover", "None")
	case "upload":
		// translators: A choice of playlist cover: the picture the user chose from a file.
		return i18n.T("Your image")
	}
	switch o.ID {
	case "PDCXS11":
		// translators: Name of one of Apple Music's playlist cover designs: a diagonal gradient of the playlist's colours.
		return i18n.T("Gradient")
	case "PDCXS12":
		// translators: Name of one of Apple Music's playlist cover designs: a tilted disc on a dark ground.
		return i18n.T("Disc")
	case "PDCXS13":
		// translators: Name of one of Apple Music's playlist cover designs: two gradients side by side.
		return i18n.T("Split")
	case "PDCXS14":
		// translators: Name of one of Apple Music's playlist cover designs: bars rising like a level meter.
		return i18n.T("Bars")
	case "PDCXS15":
		// translators: Name of one of Apple Music's playlist cover designs: two shaded cones meeting on a diagonal.
		return i18n.T("Fold")
	case "PDCXS16":
		// translators: Name of one of Apple Music's playlist cover designs: a bright disc inside a dark ring.
		return i18n.T("Eclipse")
	case "PDCXS17":
		// translators: Name of one of Apple Music's playlist cover designs: rings spreading from a corner.
		return i18n.T("Arcs")
	case "PDCXS18":
		// translators: Name of one of Apple Music's playlist cover designs: a grid of large circles.
		return i18n.T("Dots")
	case "PDCXS19":
		// translators: Name of one of Apple Music's playlist cover designs: a soft burst of light.
		return i18n.T("Haze")
	}
	return i18n.T("Cover")
}

// coverHint is the line under a cover choice for assistive technology.
func coverHint(o services.CoverOption) string {
	switch o.Kind {
	case "auto":
		return i18n.T("Apple Music's cover, or the playlist's albums as a mosaic")
	case "none":
		return i18n.T("No picture")
	case "upload":
		return i18n.T("The image you chose")
	}
	return i18n.T("Apple Music's design, with the playlist's name")
}

// coverDialog is the picker of a library playlist's cover: automatic, none,
// the user's image and Apple Music's designs of the cover it made for the
// playlist, then the choice of a new image. A choice applies at once, on
// every surface that shows the playlist, so the dialog has no Save: Done
// closes it.
func (p *playlists) coverDialog() {
	p.dialog(slotCover, func() kit.DialogOpts {
		return kit.DialogOpts{
			Title: i18n.T("Playlist Cover"), Description: coverNoticeText(), HideHeader: true, MaxWidth: coverDialogW, Padding: 24, Gap: 20,
		}
	}, p.coverContent)
}

// coverNoticeText says where the cover lives, which is part of the choice: a
// notice says it before the tiles, and the dialog is described by it, so a
// screen reader hears it on arrival.
func coverNoticeText() string {
	// translators: Notice at the top of the playlist cover picker: the chosen cover is kept on this computer only; Apple Music and the user's other devices do not get it.
	return i18n.T("Only in Sona: Apple Music can't keep covers set here.")
}

// coverPhase is what the picker shows of the covers it asked for.
type coverPhase int

const (
	coverLoading coverPhase = iota
	coverFailed
	coverReady
)

func (p *playlists) coverContent() {
	d := &p.dialogs
	id := d.s.id
	q := ui.NewMemoFunc(func() store.Result[services.PlaylistCovers] { return p.covers(id) }, nil)
	phase := ui.NewMemo(func() coverPhase {
		switch r := q.Get(); {
		case r.HasData:
			return coverReady
		case r.Err != nil:
			return coverFailed
		}
		return coverLoading
	})
	dialogHeader(i18n.T("Playlist Cover"), "", false)
	kit.InfoLine(coverNoticeText())
	ui.DynamicOn(phase.Get, func(ph coverPhase) {
		switch ph {
		case coverReady:
			p.coverChoices(q)
			p.coverUpload(q)
		case coverFailed:
			ui.Column().Key("failed").Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Start)).Children(func() {
				theme.Text(func() string {
					return i18n.T("Couldn't load the covers. {reason}", "reason", i18n.ErrorText(services.CodeOf(q.Get().Err)))
				}, "secondary").Key("message").Style(style.TextColor(theme.C("ink-muted"))).Role(ui.RoleStatus)
				kit.Button(i18n.T("Try again"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM}).Key("retry").OnClick(func() {
					p.env.Queries.Invalidate(keyCovers(id))
				})
			})
		default:
			theme.Text(i18n.T("Loading covers…"), "secondary").Key("loading").Style(style.TextColor(theme.C("ink-muted"))).Role(ui.RoleStatus)
		}
	})
	kit.DialogFooter(d.opens[slotCover], false, func() {
		kit.Button(i18n.T("Done"), kit.ButtonOpts{}).Key("done").OnClick(d.closeAll)
	})
}

// coverChoices is the radio group of options: a grid of covers, each with
// its name under it and a ring and a check on the chosen one (more than the
// ring's colour says it). Where Apple made the playlist no cover, a line
// says why its designs are not there.
func (p *playlists) coverChoices(q *ui.Memo[store.Result[services.PlaylistCovers]]) {
	d := &p.dialogs
	win := ui.Current().Size()
	options := ui.NewMemoFunc(func() []services.CoverOption {
		o := q.Get().Data.Options
		d.nav.Count, d.nav.Columns = len(o), coverColumnsIn(win.Get().Width)
		return o
	}, nil)
	// current is the cover in force: the one just chosen until its answer
	// comes, else the one the playlist has.
	current := func() string {
		if pick := d.coverPick.Get(); pick != "" {
			return pick
		}
		return q.Get().Data.Current
	}
	currentNow := func() string {
		if pick := d.coverPick.Peek(); pick != "" {
			return pick
		}
		return q.Peek().Data.Current
	}
	hasDesigns := ui.NewMemo(func() bool {
		for _, o := range q.Get().Data.Options {
			if o.Kind == "pattern" {
				return true
			}
		}
		return false
	})
	ui.ScrollView().Key("scroll").Style(style.Width(style.Fill), style.MaxHeight(listMaxHeight(720, coverChrome))).Children(func() {
		ui.Row().Key("covers").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(coverGapPx), style.Padding(coverRing)).Role(ui.RoleRadioGroup).Label(i18n.T("Cover")).Children(func() {
			ui.For(options, func(o services.CoverOption) string { return o.ID }, func(o services.CoverOption) {
				p.coverTile(o, options, current, currentNow)
			})
		})
	})
	ui.Show(func() bool { return !hasDesigns.Get() }, func() {
		theme.Text(i18n.T("Apple Music's designs show once it makes this playlist's cover: when the playlist has songs and no photo of its own."), "secondary").Key("no-designs").
			Style(style.TextColor(theme.C("ink-muted")))
	})
}

// coverTile is the radio button of cover option o among options.
func (p *playlists) coverTile(o services.CoverOption, options *ui.Memo[[]services.CoverOption], current, now func() string) {
	d := &p.dialogs
	tk := theme.Current()
	label := coverLabel(o)
	chosen := func() bool { return current() == o.ID }
	at := func() int {
		return slices.IndexFunc(options.Get(), func(x services.CoverOption) bool { return x.ID == o.ID })
	}
	hovered := ui.NewSignal(false)
	tile := ui.ButtonBase().Key("option:"+o.ID).Style(style.Direction(style.Vertical), style.Width(coverTileW), style.Gap(6), style.Align(style.Center),
		style.Radius(tk.Radius["md"]), style.Cursor(style.CursorPointer)).Role(ui.RoleRadio).Checked(chosen).Label(label).Description(coverHint(o))
	tile.OnHover(func(in bool) { hovered.Set(in) })
	// The first stop is the chosen cover, once the dialog is in.
	if !d.focused && now() == o.ID {
		d.focused = true
		tile.AutoFocus()
	}
	tile.Children(func() {
		ink, line := theme.C("ink"), theme.C("control-line")
		ui.Box().Key("frame").Style(style.Width(coverTileW), style.Height(coverTileW), style.Padding(coverFrame-2), style.Radius(tk.Radius["lg"]), style.BorderWidth(2),
			style.BorderColor(func() style.Color {
				switch {
				case chosen():
					return ink
				case hovered.Get():
					return line
				}
				return style.Transparent
			})).Children(func() {
			kit.Artwork(p.env.Art, o.Art.Medium, coverTileW-2*coverFrame, kit.ArtOpts{Edge: true}).Key("art")
		})
		ui.Row().Key("name").Style(style.Gap(4), style.Align(style.Center), style.MaxWidth(coverTileW)).Children(func() {
			ui.Show(chosen, func() {
				ui.Icon(theme.Icon("check")).Key("check").Style(style.FontSize(14), style.TextColor(ink), style.NoShrink(true))
			})
			t := tk.Type["secondary"]
			ui.Text(label).Key("label").Style(style.FontSize(t.Size), style.FixedLineHeight(t.LineHeight), style.SingleLine(true),
				style.Dynamic(func() style.Attr {
					if chosen() {
						return style.Of(style.FontWeight(600), style.TextColor(ink))
					}
					return style.Of(style.FontWeight(int(t.Weight)), style.TextColor(theme.C("ink-muted")))
				}))
		})
	})
	d.nav.Claim(tile, at)
	tile.OnClick(func() {
		if !d.busy.Get() {
			p.chooseCover(o, label)
		}
	})
	d.nav.Keys(tile, at, nil)
}

// coverColumnsIn is how many tiles fit across the dialog's content in a
// window w wide: four unless the window is narrower than the dialog.
func coverColumnsIn(w float32) int {
	inner := min(coverDialogW, max(w-32, 0)) - 2*24 - 2*coverRing - 2
	return max(1, min(coverColumns, int((inner+coverGapPx)/(coverTileW+coverGapPx))))
}

// coverUpload is the choice of an image from a file, with the limits it
// has to meet beside it, and the way to delete the one kept. Where the
// platform has no file chooser it says so instead of showing a dead button.
func (p *playlists) coverUpload(q *ui.Memo[store.Result[services.PlaylistCovers]]) {
	d := &p.dialogs
	canUpload := ui.NewMemo(func() bool { return q.Get().Data.CanUpload })
	hasUpload := ui.NewMemo(func() bool {
		for _, o := range q.Get().Data.Options {
			if o.Kind == "upload" {
				return true
			}
		}
		return false
	})
	limits := ui.NewMemo(func() string {
		data := q.Get().Data
		return i18n.T("JPEG or PNG, up to {maxMiB} MB and {maxMpx} megapixels, at least {minEdge} px wide and tall. Sona crops it to a square from the centre.",
			"maxMiB", data.Limits.MaxBytes>>20, "maxMpx", data.Limits.MaxMpx, "minEdge", data.Limits.MinEdge)
	})
	ui.Column().Key("upload").Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Start)).Children(func() {
		ui.Show(canUpload, func() {
			ui.Row().Key("buttons").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
				label := func() string {
					if d.busy.Get() {
						return i18n.T("Preparing your image…")
					}
					return i18n.T("Choose an image…")
				}
				choose := kit.Button(label, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "upload", Disabled: d.busy})
				choose.Key("choose").Description(limits).OnClick(p.uploadCover)
				ui.Show(hasUpload, func() {
					kit.Button(i18n.T("Remove my image"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Icon: "trash", Disabled: d.busy}).
						Key("remove").OnClick(p.removeCoverImage)
				})
			})
			// The limits stay in view beside the button, not behind a failure.
			theme.Text(limits, "meta").Key("limits").Style(style.TextColor(theme.C("ink-faint")))
			p.coverError()
		}, func() {
			theme.Text(i18n.T("Choosing an image needs a file chooser, and this system has none."), "secondary").Key("unavailable").
				Style(style.TextColor(theme.C("ink-muted")))
			p.coverError()
		})
	})
}

// coverError is what the last change could not do, an alert beside the
// controls (where the limits it may have broken are).
func (p *playlists) coverError() {
	d := &p.dialogs
	ui.Show(func() bool { return d.coverErr.Get() != "" }, func() {
		theme.Text(d.coverErr, "secondary").Key("error").Style(style.TextColor(theme.C("ink"))).Role(ui.RoleAlert)
	})
}

// chooseCover applies option o as the open dialog's playlist's cover: the
// choice shows at once and is taken back, with the reason, when it fails.
func (p *playlists) chooseCover(o services.CoverOption, label string) {
	d := &p.dialogs
	id, gen := d.s.id, d.gen.Get()
	d.coverPick.Set(o.ID)
	d.coverErr.Set("")
	d.busy.Set(true)
	go func() {
		got, err := p.api.SetCover(context.Background(), id, o.ID)
		p.env.Post(func() {
			p.coverDone(gen, id, got, err, i18n.T("Couldn't change the cover"), i18n.T("Cover: {name}", "name", label))
		})
	}()
}

// uploadCover asks for an image (the desktop's file chooser) and makes it
// the open dialog's playlist's cover.
func (p *playlists) uploadCover() {
	d := &p.dialogs
	id, gen := d.s.id, d.gen.Get()
	prev, prevArt := "", ""
	if data, ok := store.Peek[services.PlaylistCovers](p.env.Queries, keyCovers(id)); ok {
		prev, prevArt = data.Current, uploadArt(data)
	}
	d.coverErr.Set("")
	d.busy.Set(true)
	go func() {
		got, err := p.api.UploadCover(context.Background(), id)
		p.env.Post(func() {
			said := ""
			// A cancelled chooser changes neither; a replaced image changes the
			// picture of the same option.
			if err == nil && (got.Current != prev || uploadArt(got) != prevArt) {
				said = i18n.T("Your image is now the cover")
			}
			p.coverDone(gen, id, got, err, "", said)
		})
	}()
}

// uploadArt is the picture of the user's image in covers ("" without one).
func uploadArt(c services.PlaylistCovers) string {
	for _, o := range c.Options {
		if o.Kind == "upload" {
			return o.Art.Large
		}
	}
	return ""
}

// removeCoverImage deletes the open dialog's playlist's kept image.
func (p *playlists) removeCoverImage() {
	d := &p.dialogs
	id, gen := d.s.id, d.gen.Get()
	d.coverErr.Set("")
	d.busy.Set(true)
	go func() {
		got, err := p.api.RemoveCoverUpload(context.Background(), id)
		p.env.Post(func() {
			p.coverDone(gen, id, got, err, "", i18n.T("Your image was removed"))
		})
	}()
}

// coverDone takes the answer of a cover call on the main thread: the new
// options replace the cached ones, or the reason shows beside the controls
// (in a toast when the dialog has gone and what names the step).
func (p *playlists) coverDone(gen int, id string, got services.PlaylistCovers, err error, what, said string) {
	d := &p.dialogs
	if err == nil {
		store.Set(p.env.Queries, keyCovers(id), got)
	} else {
		p.env.Queries.Invalidate(keyCovers(id))
	}
	if d.gen.Get() != gen {
		if err != nil && what != "" {
			kit.ToastFailure(what, err)
		}
		return
	}
	d.busy.Set(false)
	d.coverPick.Set("")
	switch {
	case err != nil && d.isOpen():
		d.coverErr.Set(i18n.ErrorText(services.CodeOf(err)))
	case err != nil && what != "":
		kit.ToastFailure(what, err)
	case err == nil && said != "" && d.ctx != nil:
		d.ctx.Announce(said)
	}
}
