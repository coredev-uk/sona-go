package home

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Geometry of the index lines (v0.2.0's ShelfIndex), in DIPs.
const (
	// thumb is a thumbnail's edge, thumbGap the gap between thumbnails.
	thumb    = 32
	thumbGap = 6
	// indexH is a line's height; indexPad its side padding; indexChevron
	// the chevron's width.
	indexH       = 52
	indexPad     = 8
	indexChevron = 16
	indexGap     = 12
	// The title column is 28% of the line, between these.
	indexColShare            = 0.28
	indexColMin, indexColMax = 160, 280
	// indexHolds is the column of what a shelf holds, from indexWide DIPs of
	// line; narrower, it sits under the title.
	indexHolds = 176
	indexWide  = 640
)

// indexLine is the state of one index line: whether it is open, its width
// and its cover row (selection, navigation, menu).
type indexLine struct {
	open  *ui.Signal[bool]
	width kit.WidthTracker
	row   kit.CoverState
	menus *kit.ActionMenus
	cap   captioned
}

func (h *home) indexState(id string) *indexLine {
	ln := kit.Entry(&h.index, id)
	if ln.open == nil {
		ln.open = ui.NewSignal(false)
	}
	kit.MenusIn(&ln.menus, h.env.Actions, &ln.row.Sel)
	return ln
}

// shelfIndex is the rest of Apple's shelves (genres, "more like", fans also
// like), one line each: the title, what it holds, and a strip of its covers. A
// line opens its shelf in place. Twelve shelves take one screen instead of
// four, and their full-size covers load only when asked for.
func (h *home) shelfIndex(sections []services.Section, ctx kit.ItemsCtx) {
	kit.RuledShelf(kit.RuledOpts{Title: i18n.T("More for You")}, func() {
		ui.Column().Key("list").Role(ui.RoleList).Children(func() {
			for i := range sections {
				h.indexLine(sections[i], ctx)
			}
		})
	})
}

// indexLayout is how an index line sets its parts for its width: the title's
// column, whether what the shelf holds sits beside it, and how many
// thumbnails fit.
type indexLayout struct {
	beside bool
	col    float32
	thumbs int
}

func (h *home) indexLine(sec services.Section, ctx kit.ItemsCtx) {
	tk := theme.Current()
	ln := h.indexState(sec.ID)
	summary := holds(sec.Items)
	ui.Column().Key(sec.ID).Role(ui.RoleListItem).Children(func() {
		name := sec.Title
		if summary != "" {
			name += ", " + summary
		}
		btn := ui.ButtonBase().Key("line").Style(s.Height(indexH), s.Width(s.Fill), s.Gap(indexGap), s.Padding(0, indexPad, 0, indexPad), s.Radius(tk.Radius["md"]),
			s.Background(s.Transparent), s.Hover(s.Background(theme.C("hover"))), theme.FadeStyle("press")).
			Role(ui.RoleDisclosure).Expanded(ln.open).Label(name)
		width := ln.width.Track(btn)
		// A ledger line: the title, what it holds in a column of its own and
		// the covers at the far end; narrow, what it holds sits under the
		// title.
		lay := ui.NewMemo(func() indexLayout {
			inner := width() - 2*indexPad
			beside := inner >= indexWide
			col := min(max(indexColShare*inner, indexColMin), indexColMax)
			taken := indexChevron + col + 2*indexGap
			if beside {
				taken += indexHolds + indexGap
			}
			thumbs := max(0, int((inner-taken+thumbGap)/(thumb+thumbGap)))
			return indexLayout{beside: beside, col: col, thumbs: min(len(sec.Items), thumbs)}
		})
		btn.Children(func() {
			ic := theme.Glyph("chevron-right", indexChevron, theme.GlyphOpts{Color: theme.C("ink-muted")}).Style(s.NoShrink(true))
			ic.Style(s.Rotate(func() float32 {
				if ln.open.Get() {
					return 90
				}
				return 0
			}))
			if !theme.ReducedMotion() {
				m := tk.Motion["press"]
				ic.Style(ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: m.Duration, Ease: m.Ease}}))
			}
			ui.Column().Key("title").Style(s.Width(func() float32 { return lay.Get().col }), s.NoShrink(true), s.MinWidth(0)).Children(func() {
				theme.Text(sec.Title, "heading").Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.TextAlign(s.Start))
				if summary != "" {
					ui.Show(func() bool { return !lay.Get().beside }, func() {
						theme.Figures(summary, "meta").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.TextAlign(s.Start))
					})
				}
			})
			if summary != "" {
				ui.Show(func() bool { return lay.Get().beside }, func() {
					theme.Figures(summary, "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.Width(indexHolds), s.NoShrink(true), s.TextAlign(s.Start))
				})
			}
			// Open, the shelf's own covers are right below: no strip.
			ui.Row().Key("strip").Style(s.Grow(1), s.MinWidth(0), s.Gap(thumbGap), s.Justify(s.End), s.Overflow(s.ClipX)).Role(ui.RoleNone).Children(func() {
				ui.DynamicOn(func() int {
					if ln.open.Get() {
						return 0
					}
					return lay.Get().thumbs
				}, func(n int) {
					for i := range n {
						it := &sec.Items[i]
						art := it.Art.Small
						if art == "" {
							art = it.Art.Medium
						}
						ui.Box().Style(s.NoShrink(true)).Children(func() {
							kit.Artwork(h.env.Art, art, thumb, kit.ArtOpts{Round: kit.ItemRound(*it)})
						})
					}
				})
			})
		})
		btn.OnClick(func() { ln.open.Set(!ln.open.Peek()) })
		ui.Show(ln.open.Get, func() { btn.Controls(h.indexPanel(ln, sec, ctx)) })
		ui.Box().Key("rule").Style(s.Width(s.Fill), s.Height(1), s.Background(kit.Hairline()))
	})
}

// indexPanel is an open line's shelf: its covers in place, and "See all" when
// the section has a page of its own.
func (h *home) indexPanel(ln *indexLine, sec services.Section, ctx kit.ItemsCtx) ui.Element {
	items := ln.cap.of(sec.Items)
	label := sec.Title
	if label == "" {
		label = i18n.T("Items")
	}
	return ui.Column().Key("panel").Style(s.Padding(8, indexPad, 32, indexPad)).Role(ui.RoleGroup).Label(label).Children(func() {
		tiles := make([]kit.CoverItem, len(items))
		for i := range items {
			tiles[i] = kit.CoverItemOf(items[i], ctx, i)
		}
		kit.CoverRow(&ln.row, tiles, kit.CoverRowOpts{
			CoverOpts: kit.CoverOpts{
				Label: label, Video: kit.RowAspect(items) == kit.AspectVideo, Art: h.env.Art, Motion: h.env.Motion,
				Menus: ln.menus, Restricted: ctx.Restricted,
			},
			Rows: -1,
		})
		if more := shelfMore(sec); more != "" {
			ui.Row().Key("more").Style(s.Margin(16, 0, 0, 0)).Children(func() {
				kit.ShelfSeeAll("see-all", func() {
					if ctx.Nav != nil {
						ctx.Nav(more)
					}
				})
			})
		}
	})
}

// holds is what a shelf holds, by kind: "8 albums · 4 playlists".
func holds(items []services.Item) string {
	var kinds []string
	count := map[string]int{}
	for i := range items {
		k := items[i].Kind
		if count[k] == 0 {
			kinds = append(kinds, k)
		}
		count[k]++
	}
	parts := make([]string, 0, len(kinds))
	for _, k := range kinds {
		n := count[k]
		switch k {
		case services.ItemAlbum:
			parts = append(parts, i18n.T("{n, plural, one {# album} other {# albums}}", "n", n))
		case services.ItemPlaylist:
			parts = append(parts, i18n.T("{n, plural, one {# playlist} other {# playlists}}", "n", n))
		case services.ItemStation:
			parts = append(parts, i18n.T("{n, plural, one {# station} other {# stations}}", "n", n))
		case services.ItemArtist:
			parts = append(parts, i18n.T("{n, plural, one {# artist} other {# artists}}", "n", n))
		case services.ItemSong:
			parts = append(parts, i18n.T("{n, plural, one {# song} other {# songs}}", "n", n))
		}
	}
	return strings.Join(parts, " · ")
}
