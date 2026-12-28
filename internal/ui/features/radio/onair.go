package radio

import (
	"context"
	"math"
	"net/url"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The board's geometry, in DIPs. A row is the station column (art, name,
// control) and a track that follows it; the board reaches boardBleed past its
// parent on the left so the art lines up with the page's edge, and so does
// the rail the bands below hang their headings in (railW).
const (
	whoW       = 232 // the station column, with its left padding
	whoGap     = 12  // between it and the track
	boardBleed = 8
	rowH       = 72 // a lane: the art 56 with 8 above and below
	rowArt     = 56
	laneH      = 56 // a programme's box, as tall as the art
	rowControl = 32
	rulerH     = 44 // the time ruler: the now flag, the hours' labels and ticks
	flagH      = 18
	// railW is where the content of a band starts: the track's left edge.
	railW = whoW - boardBleed + whoGap
)

// board is the state of the on-air board: the width its track follows.
type board struct {
	width kit.WidthTracker
}

// stationURL is a station's page.
func stationURL(id string) string { return "/station/" + url.PathEscape(id) }

// onAirBoard is Apple Music's live stations as a programme guide: a time
// ruler across the top, one lane per station with its programmes placed by
// their real start and end, and one line down all of them at now. The
// schedules are the stations' own pages (shared with them), read every 30
// seconds, never a ticking counter. ctx says what plays; menus is the page's,
// whose popup the page draws.
func (r *radio) onAirBoard(b *board, stations []services.Station, ctx kit.ItemsCtx, menus *kit.ActionMenus) {
	now := r.newClock()
	root := ui.Column().Key("board").Style(s.Width(s.Fill), s.Margin(0, 0, 0, -boardBleed))
	width := b.width.Track(root)
	trackW := func() float32 { return width() - whoW - whoGap }
	// The guide is taken again as the clock or the width moves, never per frame.
	g := ui.NewMemoFunc(func() guide { return newGuide(now.Get(), trackW()) }, nil)
	root.Children(func() {
		// The first frame measures; the next builds the lanes.
		ui.Show(func() bool { return trackW() >= 120 }, func() {
			r.ruler(g, i18n.T("Live Now"))
			ui.Column().Key("lanes").Style(s.Width(s.Fill)).Role(ui.RoleList).Label(i18n.T("Live Now")).Children(func() {
				for _, st := range stations {
					r.lane(st, g, ctx, menus)
				}
			})
			// The one line down every lane, over the programmes. It has no input.
			ui.Box().Key("now").Style(s.Position(s.Absolute), s.Left(func() float32 { return whoW + whoGap + g.Get().nowX - 1 }),
				s.Top(flagH), s.Bottom(0), s.Width(2), s.Background(theme.C("ink"))).IgnoreInput(true)
		}, func() {
			r.ruler(nil, i18n.T("Live Now"))
		})
	})
}

// ruler is the top of the board: the heading in the station column and, over
// the track, the flag at now, the clock time of every half hour and the
// ticks. g is nil before the first frame knows the width.
func (r *radio) ruler(g *ui.Memo[guide], title string) {
	ink := theme.C("ink")
	ui.Row().Key("ruler").Style(s.Width(s.Fill), s.Height(rulerH), s.Gap(whoGap)).Children(func() {
		ui.Row().Key("title").Style(s.Width(whoW), s.NoShrink(true), s.Padding(0, 0, 4, boardBleed), s.Align(s.End)).Children(func() {
			theme.Text(title, "page").Style(s.TextColor(ink), s.SingleLine(true)).Role(ui.RoleHeading).Level(2)
		})
		scale := ui.Box().Key("scale").Style(s.Grow(1), s.MinWidth(0), s.Height(rulerH))
		if g == nil {
			return
		}
		faint, muted := theme.C("ink-faint"), theme.C("ink-muted")
		line := theme.C("control-line")
		scale.Draw(func(p *ui.Painter, rc ui.Rect) {
			gd := g.Peek()
			for _, t := range gd.ticks {
				h := float32(4)
				if t.hour {
					h = 8
				}
				x := float32(math.Round(float64(rc.X + gd.win.x(t.ms, rc.W))))
				p.Fill(ui.Rect{X: x, Y: rc.Y + rc.H - h, W: 1, H: h}, line, 0)
			}
		})
		ui.Effect(func() {
			g.Get()
			scale.Repaint()
		})
		scale.Children(func() {
			ui.Dynamic(func() {
				gd := g.Get()
				for _, t := range gd.ticks {
					x := gd.win.x(t.ms, gd.trackW)
					// A label gives way to the flag, and stays off the track's edges.
					if x < 40 || x > gd.trackW-40 || math.Abs(float64(x-gd.nowX)) < 52 {
						continue
					}
					col := faint
					if t.hour {
						col = muted
					}
					theme.Figures(clockAt(t.ms), "meta").Style(s.TextColor(col), s.SingleLine(true),
						s.Position(s.Absolute), s.Left(x-40), s.Width(80), s.Top(flagH+4), s.TextAlign(s.Center))
				}
				theme.Figures(clockAt(gd.now), "meta").Style(s.FontWeight(s.Weight(600)), s.SingleLine(true),
					s.TextColor(theme.C("ground")), s.Background(ink), s.Radius(theme.Current().Radius["sm"]), s.Padding(1, 6),
					s.Position(s.Absolute), s.Left(gd.nowX-1), s.Top(0))
			})
		})
	})
}

// laneShape is what a lane's structure depends on of what is known of its
// station: whether it has a page, and whether its programmes link to it.
type laneShape struct {
	page, linked bool
}

// lane is one station of the board. The station column is the station's link
// (or, for a station with no page, the whole lane is its play button): that
// button lies under the column's texts, which let the pointer through, and
// the column's own control (the play button, the equaliser, the menu) lies
// over it. A programme's box links to the station's page too, but is no Tab
// stop of its own.
func (r *radio) lane(st services.Station, g *ui.Memo[guide], ctx kit.ItemsCtx, menus *kit.ActionMenus) {
	// tuned: the queue is on this station; playing: and it plays.
	tuned := ui.NewMemo(func() bool {
		cur := ctxCurrent(ctx)
		return cur != nil && cur.ID == st.ID
	})
	playing := func() bool { return tuned.Get() && ctx.Playing != nil && ctx.Playing() }
	// A live station with no schedule has nothing to open: it plays. The
	// station's own page decides (its schedule), over the list's guess.
	detail := ui.NewMemoFunc(func() *services.StationDetail {
		if res := r.station(st.ID); res.HasData {
			d := res.Data
			return &d
		}
		return nil
	}, nil)
	page := ui.NewMemo(func() bool {
		if d := detail.Get(); d != nil {
			return d.Station.HasPage
		}
		return st.HasPage
	})
	cells := ui.NewMemoFunc(func() []cell {
		var schedule []services.StationEvent
		if d := detail.Get(); d != nil {
			schedule = d.Schedule
		}
		return cellsFor(st, schedule, g.Get())
	}, nil)
	// The programmes' boxes are links to the page; a lane that only says
	// something (the tagline, why Sona can't play) has none, so the lane's
	// button runs under the whole row.
	shape := ui.NewMemo(func() laneShape {
		c := cells.Get()
		pg := page.Get()
		return laneShape{page: pg, linked: pg && len(c) > 0 && !c[0].info}
	})
	row := ui.Row().Key(st.ID).Style(s.Width(s.Fill), s.Height(rowH), s.Gap(whoGap), s.Radius(theme.Current().Radius["md"])).Role(ui.RoleListItem)
	row.Children(func() {
		ui.DynamicOn(shape.Get, func(sh laneShape) { r.laneHead(row, st, sh, tuned, playing, ctx, menus) })

		track := ui.Box().Key("track").Style(s.Grow(1), s.MinWidth(0), s.Height(rowH))
		track.Draw(func(p *ui.Painter, rc ui.Rect) { hourLines(g.Peek())(p, rc) })
		ui.Effect(func() {
			g.Get()
			track.Repaint()
		})
		track.Children(func() {
			ui.For(cells, func(cl cell) string { return cl.key }, func(cl cell) {
				var link func()
				if shape.Peek().linked {
					link = func() { r.env.Nav.Push(stationURL(st.ID)) }
				}
				r.cell(cl, link)
			})
			// The progress of the programme on air reads outside its link,
			// as a bar along the foot of its box up to the now line.
			ui.For(cells, func(cl cell) string { return cl.key }, func(cl cell) {
				if p := cl.progress; p != nil {
					r.progress(cl, p, func() s.Color {
						if playing() {
							return theme.C("play")
						}
						return theme.C("ink-muted")
					})
				}
			})
		})
	})
}

// laneHead is the station column of a lane, its button and its control.
func (r *radio) laneHead(row ui.Element, st services.Station, sh laneShape, tuned *ui.Memo[bool], playing func() bool, ctx kit.ItemsCtx, menus *kit.ActionMenus) {
	tk := theme.Current()
	page, whole := sh.page, !sh.linked
	hit := ui.ButtonBase().Key("hit").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Bottom(0), s.Radius(tk.Radius["md"]))
	if whole {
		hit.Style(s.Right(0))
	} else {
		hit.Style(s.Width(whoW))
	}
	if page {
		hit.Role(ui.RoleLink).Label(st.Name)
	} else {
		// Named by its text, with the action after it.
		hit.Role(ui.RoleButton).Label(func() string {
			action := i18n.T("Play")
			if playing() {
				action = i18n.T("Pause")
			}
			return st.Name + " " + action
		})
		if !st.Playable {
			hit.Disabled(true)
		}
	}
	hovered := kit.RowHover(hit)
	hot := func() bool { return hovered() || row.FocusWithin() }
	// The row (the whole lane) or the station column lights while the button is hot.
	lit := func(on bool) func() s.Color {
		return func() s.Color {
			if on && hot() {
				return theme.C("hover")
			}
			return s.Transparent
		}
	}
	row.Style(s.Background(lit(whole)), theme.FadeStyle("feedback"))

	who := ui.Row().Key("who").Style(s.Width(whoW), s.NoShrink(true), s.Padding(8, 8, 8, boardBleed), s.Gap(12), s.Align(s.Center), s.Radius(tk.Radius["md"]),
		s.Background(lit(!whole)), theme.FadeStyle("feedback"))
	who.Children(func() {
		kit.Artwork(r.env.Art, st.Art.Medium, rowArt, kit.ArtOpts{Edge: true}).IgnoreInput(true)
		ui.Column().Key("name").Style(s.Grow(1), s.MinWidth(0)).IgnoreInput(true).Children(func() {
			theme.Text(st.Name, "label").Style(s.MaxLines(2), s.TextAlign(s.Start), s.TextColor(func() s.Color {
				if tuned.Get() {
					return theme.C("play-ink")
				}
				return theme.C("ink")
			}))
		})
		// The spacer keeps the name clear of the control.
		ui.Box().Key("control-room").Style(s.Width(rowControl), s.Height(rowControl), s.NoShrink(true))
	})
	// The control sits over the column's button: a positioned box built
	// after it paints over it.
	ui.Row().Key("control").Style(s.Position(s.Absolute), s.Top((rowH-rowControl)/2), s.Left(whoW-8-rowControl), s.Width(rowControl), s.Height(rowControl), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		target := kit.ActionTarget{Item: kit.StationItem(st), Name: st.Name}
		switch {
		case !page && !st.Playable && menus != nil:
			// The station can't play: its menu button, which wires the
			// right-click and the keys of the row's button too.
			menus.Trigger(hit, target, kit.TriggerOpts{Visible: hot})
		default:
			ui.Dynamic(func() {
				switch {
				case tuned.Get():
					kit.EqualiserBars(playing, ctx.Motion)
				case st.Playable && !page:
					// A station with no page plays from its one button, the row's
					// hit area: this is its mark, not a second control.
					kit.StationCue(false, hot)
				case st.Playable:
					play := kit.Button("", kit.ButtonOpts{
						Variant: kit.Ghost, Size: kit.SizeSM, Icon: "play", Filled: true,
						A11yLabel: i18n.T("Play {name}", "name", st.Name),
					}).Key("play").Style(s.Radius(tk.Radius["full"]))
					play.OnClick(func() {
						// The equaliser replaces this button once the station
						// plays: focus stays in the row, on the station's link.
						hit.Focus()
						r.playStation(st.ID, nil)
					})
				}
			})
			if !page && menus != nil {
				// No more button (the play control or the equaliser is there): the
				// right-click, Shift+F10 and the Menu key on the row's button open the
				// same menu, as on every list row.
				menus.Row(hit, target)
			}
		}
	})

	kit.ClickOnce(hit, func() {
		switch {
		case page:
			r.env.Nav.Push(stationURL(st.ID))
		case tuned.Peek():
			r.toggle()
		default:
			r.playStation(st.ID, nil)
		}
	})
}

// ctxCurrent is the queue's current item (nil: none).
func ctxCurrent(ctx kit.ItemsCtx) *services.QueueItem {
	if ctx.Current == nil {
		return nil
	}
	return ctx.Current()
}

// progress is the programme on air's bar: a 2 DIP line along the foot of its
// box from the box's left (past the rounded corner) to the now line, a
// progress indicator for assistive technology that reads how far through the
// whole programme it is and what is left.
func (r *radio) progress(cl cell, p *cellProgress, fill func() s.Color) {
	x0 := cl.x0 + 1 + 3
	w := cl.x0 + 1 + (cl.x1-cl.x0-2)*float32(min(max(p.drawn, 0), 1)) - x0
	e := ui.Box().Key("bar").Style(s.Position(s.Absolute), s.Left(x0), s.Top((rowH+laneH)/2-2), s.Width(max(w, 0)), s.Height(2), s.Background(fill)).
		Role(ui.RoleProgress).Label(i18n.T("Time through this programme")).IgnoreInput(true)
	e.Range(0, 100, float64(int(p.value*100+0.5)))
	e.Value(p.text)
}

// hourLines paints a hairline at every hour behind a track's boxes.
func hourLines(g guide) func(*ui.Painter, ui.Rect) {
	line := theme.C("line")
	return func(p *ui.Painter, rc ui.Rect) {
		for _, t := range g.ticks {
			if t.hour {
				x := float32(math.Round(float64(rc.X + g.win.x(t.ms, rc.W))))
				p.Fill(ui.Rect{X: x, Y: rc.Y, W: 1, H: rc.H}, line, 0)
			}
		}
	}
}

// cell draws one box of a lane at its place on the track. link, when not nil,
// makes it a link (named for its programme and slot) that is not a Tab stop:
// the station column's link is the one keyboard users reach.
func (r *radio) cell(cl cell, link func()) {
	tk := theme.Current()
	var el ui.Element
	if link != nil {
		el = ui.ButtonBase().Key(cl.key).Role(ui.RoleLink).Label(cl.name).TabStop(false)
	} else {
		el = ui.Row().Key(cl.key)
	}
	el.Style(s.Position(s.Absolute), s.Left(cl.x0+1), s.Top((rowH-laneH)/2), s.Width(cl.x1-cl.x0-2), s.Height(laneH),
		s.Radius(tk.Radius["md"]), s.Overflow(s.Clip), s.Justify(s.Start), s.Align(s.Center))
	hoverOf := func(bg s.Color) s.Attr {
		if link == nil {
			return s.Attr{}
		}
		return s.Hover(s.Background(bg))
	}
	titleStyle, titleInk, weight := "label", theme.C("ink"), s.Weight(0)
	switch cl.look {
	case lookCurrent:
		el.Style(s.Background(theme.C("active")))
		weight = 600
	case lookNamed:
		el.Style(s.Background(theme.C("hover")), hoverOf(theme.C("active")))
	default:
		el.Style(s.BorderWidth(1), s.BorderColor(theme.C("line")), hoverOf(theme.C("hover")))
		titleStyle, titleInk = "sub", theme.C("ink-muted")
	}
	theme.Fade(el, "feedback")
	muted := theme.C("ink-muted")
	el.Children(func() {
		if cl.from != "" {
			ui.Row().Key("from").Style(s.Position(s.Absolute), s.Left(8), s.Top(0), s.Bottom(0), s.Gap(2), s.Align(s.Center), s.TextColor(muted)).IgnoreInput(true).Children(func() {
				theme.Glyph("chevron-left", 12, theme.GlyphOpts{Color: muted, Inherit: true})
				theme.Figures(cl.from, "meta").Style(s.SingleLine(true))
			})
		}
		if cl.text.w >= 72 && (cl.title != "" || cl.off) {
			pad := cl.text.x0 - (cl.x0 + 1)
			ui.Column().Key("text").Style(s.Margin(0, 0, 0, pad), s.Width(cl.text.w), s.NoShrink(true), s.MinWidth(0)).IgnoreInput(true).Children(func() {
				switch {
				case cl.off:
					ui.Row().Key("off").Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0), s.TextColor(muted)).Children(func() {
						ui.Icon(theme.Icon("circle-slash")).Style(s.FontSize(14), s.NoShrink(true))
						theme.Text(cl.title, "meta").Style(s.MaxLines(2), s.Shrink(1), s.MinWidth(0))
					})
				default:
					title := theme.Text(cl.title, titleStyle).Style(s.TextColor(titleInk), s.SingleLine(true))
					if weight > 0 {
						title.Style(s.FontWeight(weight))
					}
					if cl.sub != "" || cl.left != "" {
						ui.Row().Key("sub").Style(s.Gap(4), s.MinWidth(0), s.TextColor(muted)).Children(func() {
							if cl.left != "" {
								theme.Figures(cl.left, "meta").Style(s.SingleLine(true), s.NoShrink(true))
								if cl.sub != "" {
									theme.Text("·", "meta").Role(ui.RoleNone).Style(s.NoShrink(true))
								}
							}
							if cl.sub != "" {
								theme.Figures(cl.sub, "meta").Style(s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
							}
						})
					}
				}
			})
		}
		if cl.more {
			ui.Row().Key("more").Style(s.Position(s.Absolute), s.Right(4), s.Top(0), s.Bottom(0), s.Align(s.Center)).IgnoreInput(true).Children(func() {
				theme.Glyph("chevron-right", 12, theme.GlyphOpts{Color: theme.C("ink-faint"), Inherit: true})
			})
		}
	})
	if link != nil {
		kit.ClickOnce(el, link)
	}
}

// toggle pauses or resumes playback, off the main thread.
func (r *radio) toggle() {
	go func() {
		if err := r.pb.Toggle(context.Background()); err != nil && r.env.Log != nil {
			r.env.Log.Warn("radio: toggle playback", "err", err)
		}
	}()
}

// onAirSkeleton is the board's frame while the live stations load: the
// ruler's heading and lanes at their real height, the art and the programmes
// as bars.
func (r *radio) onAirSkeleton(w *kit.WidthTracker) {
	hover := theme.C("hover")
	tk := theme.Current()
	root := ui.Column().Key("board-skeleton").Style(s.Width(s.Fill), s.Margin(0, 0, 0, -boardBleed)).Role(ui.RoleStatus).Label(i18n.T("Loading"))
	width := w.Track(root)
	trackW := func() float32 { return width() - whoW - whoGap }
	root.Children(func() {
		r.ruler(nil, i18n.T("Live Now"))
		ui.Show(func() bool { return trackW() >= 120 }, func() {
			// Programme bars as shares of the track, two to a lane.
			shares := [][2]float32{{0.46, 0.34}, {0.62, 0.28}, {0.3, 0.5}, {0.52, 0.3}, {0.4, 0.4}, {0.7, 0.2}}
			for i, sh := range shares {
				ui.Row().Key(i).Style(s.Width(s.Fill), s.Height(rowH), s.Gap(whoGap)).Children(func() {
					ui.Row().Key("who").Style(s.Width(whoW), s.NoShrink(true), s.Padding(8, 8, 8, boardBleed), s.Gap(12), s.Align(s.Center)).Children(func() {
						kit.Bar(rowArt, rowArt)
						kit.Bar(96, 14)
					})
					ui.Row().Key("track").Style(s.Grow(1), s.MinWidth(0), s.Height(rowH), s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Box().Key(0).Style(s.Width(func() float32 { return trackW() * sh[0] }), s.Height(laneH), s.Radius(tk.Radius["md"]), s.Background(hover))
						ui.Box().Key(1).Style(s.Width(func() float32 { return trackW() * sh[1] }), s.Height(laneH), s.Radius(tk.Radius["md"]), s.Background(hover))
					})
				})
			}
		})
	})
}
