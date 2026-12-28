package kit

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Sona's one drag-and-drop mechanism for lists (v0.2.0's shared/dnd/drag.ts),
// over MyGo's value drag: a source is an element that Drag()s a payload, a
// target an element that takes it (OnDrop, OnDragOver, OnDragMove). MyGo does
// the press tracking (a press that moves dragDistance is a drag, no click;
// Escape gives the drag up; the scroll container under the pointer scrolls as
// it nears its edge; a source scrolled out of view stays made while it
// drags). The kit adds what Sona's lists need on top:
//
//   - a card (artwork, title, and a caption saying what a drop here does)
//     follows the pointer while it is over a target, in an Overlay, besides
//     MyGo's translucent copy of the source;
//   - targets say what they accept and describe the drop; the innermost
//     accepting one takes it, and an inner target that declines lets the
//     nearest one around it take the drop; positional targets are told
//     where the pointer is.
//
// The engine is per process and main-thread only (one drag at a time), like
// theme.Current.

// dragDistance is how far the pointer pressing a source moves, in DIPs,
// before it drags: more than MyGo's 4, as every source is also clicked and a
// press that slips a little is still a click (docs/design.md, "Frame and
// sidebar").
const dragDistance = 6

// DragOrigin says a drag reorders inside one list: the list's id and the
// dragged row's position.
type DragOrigin struct {
	List  string
	Index int
}

// DragPayload is what is being dragged.
type DragPayload struct {
	// Items are the items, in order. A queue row carries its song too (with
	// Origin set), so a sidebar playlist takes it while the queue's own drop
	// only reorders.
	Items []Item
	// Origin is set for a reorder inside one list.
	Origin *DragOrigin
	// Label is the card's title ("Airbag", "12 songs") and Art its
	// artwork URL (shown at 32 DIPs; "" for none).
	Label string
	Art   string
}

// DragPoint is where the pointer is, in window DIPs and in the target's box.
type DragPoint struct {
	X, Y           float32
	LocalX, LocalY float32
}

// DropTarget describes what a drop target takes and does.
type DropTarget struct {
	// Accepts reports whether the payload may be dropped here; nil accepts
	// everything.
	Accepts func(p *DragPayload) bool
	// Describe is what a drop does, under the card's title: Add to
	// “Road trip”.
	Describe func(p *DragPayload) string
	// Hover is told where the pointer is over the target, as it moves
	// (positional targets: a queue's drop line), and nil once it left or the
	// drag ended.
	Hover func(p *DragPayload, at *DragPoint)
	// Drop runs when the pointer lets go over the target.
	Drop func(p *DragPayload, at DragPoint)
}

func (t *DropTarget) accepts(p *DragPayload) bool { return t.Accepts == nil || t.Accepts(p) }

type dragTarget struct {
	t  DropTarget
	el ui.Element
}

// dragID identifies a drag source: keys repeat across lists (the same album
// in two shelves), so the list is part of it.
type dragID struct{ scope, key any }

// dragEngine is the state of the one drag in progress.
type dragEngine struct {
	// payload is what is dragged (nil: no drag), owner the source dragging,
	// over the target the drop would go to ("" for none) and caption what
	// it says the drop does, at where the pointer is over it. They are
	// signals: DragActive, the card and the targets' looks follow them.
	payload *ui.Signal[*DragPayload]
	owner   *ui.Signal[dragID]
	over    *ui.Signal[string]
	caption *ui.Signal[string]
	at      *ui.Signal[ui.Point]

	targets map[string]*dragTarget

	// native is the target MyGo reports under the pointer, and where.
	native   string
	nativeAt DragPoint
	hovered  string // the target last told its Hover
}

var drag = newDragEngine()

func newDragEngine() dragEngine {
	return dragEngine{
		payload: ui.NewSignal[*DragPayload](nil),
		owner:   ui.NewSignal(dragID{}),
		over:    ui.NewSignal(""),
		caption: ui.NewSignal(""),
		at:      ui.NewSignal(ui.Point{}),
		targets: map[string]*dragTarget{},
	}
}

// resetDrag forgets any drag; tests start from here.
func resetDrag() { drag = newDragEngine() }

// DragActive reports whether a drag that accepts would take is in progress:
// for targets that exist only while something is dragged (the sidebar's "New
// playlist" zone). It is followed: read it in a binding or a Show.
func DragActive(accepts func(p *DragPayload) bool) bool {
	p := drag.payload.Get()
	return p != nil && (accepts == nil || accepts(p))
}

// DropIndex is where a row dragged from `from` lands when dropped into gap
// `slot` (0…n) of its list: slot-1 when slot is after it, else slot.
func DropIndex(from, slot int) int {
	if slot > from {
		return slot - 1
	}
	return slot
}

// DropOn makes e a drop target while the component that calls it lasts. id
// names it for the engine and must be unique among the targets of the window.
// It returns a reader that reports whether the drag in progress is over e and
// e would take it, for the target to show it (an outline, a drop line): read
// it in a binding.
func DropOn(e ui.Element, id string, t DropTarget) (over func() bool) {
	d := &drag
	mine := &dragTarget{t: t, el: e}
	d.targets[id] = mine
	// A target that exists only while something is dragged goes as the drag
	// ends, before MyGo delivers the drop: it leaves the engine after the
	// events being handled have run.
	c := ui.Current()
	ui.OnCleanup(func() {
		c.Post(func() {
			if d.targets[id] == mine {
				delete(d.targets, id)
			}
		})
	})
	e.OnDragMove(func(p *DragPayload, at ui.Point) {
		x, y, _ := e.WindowToLocal(at.X, at.Y)
		d.native, d.nativeAt = id, DragPoint{X: at.X, Y: at.Y, LocalX: x, LocalY: y}
		d.step(p)
	})
	e.OnDragOver(func(p *DragPayload, over bool) {
		if !over && d.native == id {
			d.native = ""
			d.step(p)
		}
	})
	e.OnDrop(func(p *DragPayload, at ui.Point) {
		x, y, _ := e.WindowToLocal(at.X, at.Y)
		d.drop(id, p, DragPoint{X: at.X, Y: at.Y, LocalX: x, LocalY: y})
	})
	return func() bool { return d.payload.Get() != nil && d.over.Get() == id }
}

// resolve is the target a drop landing on `native` goes to: native itself
// when it accepts p, else the innermost target around it that does.
func (d *dragEngine) resolve(native string, p *DragPayload) string {
	n := d.targets[native]
	if n == nil {
		return ""
	}
	if n.t.accepts(p) {
		return native
	}
	nb := n.el.Bounds()
	best, bestArea := "", float32(math.MaxFloat32)
	for id, o := range d.targets {
		if id == native || !o.t.accepts(p) {
			continue
		}
		ob := o.el.Bounds()
		if !containsRect(ob, nb) {
			continue
		}
		if a := ob.W * ob.H; a < bestArea || a == bestArea && id < best {
			best, bestArea = id, a
		}
	}
	return best
}

func containsRect(outer, inner ui.Rect) bool {
	return outer.W > 0 && outer.H > 0 &&
		inner.X >= outer.X && inner.Y >= outer.Y &&
		inner.X+inner.W <= outer.X+outer.W && inner.Y+inner.H <= outer.Y+outer.H
}

// step follows the pointer moving over a target (or leaving it): which
// target a drop would go to, the Hover calls and the caption.
func (d *dragEngine) step(p *DragPayload) {
	over := ""
	if d.native != "" {
		over = d.resolve(d.native, p)
	}
	if d.hovered != "" && d.hovered != over {
		if t := d.targets[d.hovered]; t != nil && t.t.Hover != nil {
			t.t.Hover(p, nil)
		}
	}
	d.hovered = over
	d.over.Set(over)
	caption := ""
	if t := d.targets[over]; t != nil {
		if t.t.Describe != nil {
			caption = t.t.Describe(p)
		}
		at := d.nativeAt
		if over != d.native {
			at.LocalX, at.LocalY = 0, 0
			if x, y, ok := t.el.WindowToLocal(at.X, at.Y); ok {
				at.LocalX, at.LocalY = x, y
			}
		}
		d.at.Set(ui.Point{X: at.X, Y: at.Y})
		if t.t.Hover != nil {
			t.t.Hover(p, &at)
		}
	}
	d.caption.Set(caption)
}

// drop runs the drop that MyGo delivered to `native`.
func (d *dragEngine) drop(native string, p *DragPayload, at DragPoint) {
	id := d.resolve(native, p)
	t := d.targets[id]
	if t == nil || t.t.Drop == nil {
		return
	}
	if id != native {
		at.LocalX, at.LocalY = 0, 0
		if x, y, ok := t.el.WindowToLocal(at.X, at.Y); ok {
			at.LocalX, at.LocalY = x, y
		}
	}
	t.t.Drop(p, at)
}

// begin starts the drag of payload p from the source id.
func (d *dragEngine) begin(p *DragPayload, id dragID) {
	d.native, d.hovered = "", ""
	d.owner.Set(id)
	d.payload.Set(p)
}

// end finishes the drag: the target under the pointer hears it left.
func (d *dragEngine) end() {
	if p := d.payload.Peek(); p != nil {
		if t := d.targets[d.hovered]; t != nil && t.t.Hover != nil {
			t.t.Hover(p, nil)
		}
	}
	d.native, d.hovered = "", ""
	d.over.Set("")
	d.caption.Set("")
	d.owner.Set(dragID{})
	d.payload.Set(nil)
}

// DragOpts are the options of DragItem.
type DragOpts struct {
	// Key identifies the item among those dragging (any comparable value).
	Key any
	// Scope says which list the item is in: keys repeat across lists.
	Scope any
	// Payload builds the payload when a drag starts; nil makes the item
	// not draggable, and returning nil does too (a keyless row).
	Payload func() *DragPayload
	// Art decodes the card's artwork; nil shows none.
	Art *ArtLoader
	// Row lays the item's children out in a row (else a column).
	Row bool
	// Button makes the source a button (Enter and Space activate it);
	// else a plain focusable box.
	Button bool
	// Outer styles the wrapper that holds the item: its size and look. It
	// runs once, as the item is made.
	Outer func(w ui.Element)
	// Source styles the element that takes the press and holds the content:
	// padding, gap, focus, label. It runs once, as the item is made.
	Source func(s ui.Element)
	// After builds more children of the wrapper, after the source: controls
	// that must be elements of their own for assistive technology (a button
	// or a link is a leaf on its tree, so a control inside the source is
	// unreachable there). Typically absolute, over the source.
	After func(w, s ui.Element)
}

// DragItem builds one draggable item: a wrapper (Outer) holding the source
// element s (Source) that holds the content. It returns the wrapper and the
// source, for the caller to give clicks, focus and hover handlers. Controls
// beside the source (After) are not dragged by a press on them.
func DragItem(o DragOpts, content func(w, s ui.Element)) (w, s ui.Element) {
	w = ui.Box()
	if o.Row {
		w.Style(style.Direction(style.Horizontal))
	}
	if o.Outer != nil {
		o.Outer(w)
	}
	w.Children(func() {
		if o.Button {
			s = ui.ButtonBase()
		} else {
			s = ui.Box()
		}
		s.Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0))
		if o.Row {
			s.Style(style.Direction(style.Horizontal), style.Align(style.Center))
		} else {
			s.Style(style.Direction(style.Vertical), style.Align(style.Stretch), style.Justify(style.Start))
		}
		if o.Source != nil {
			o.Source(s)
		}
		DragFrom(s, o)
		s.Children(func() { content(w, s) })
		if o.After != nil {
			o.After(w, s)
		}
	})
	return w, s
}

// DragFrom makes el a drag source of o.Payload (see DragOpts): once the
// pointer pressing it moves dragDistance the payload is made and dragged, and
// the card shows over a target. A press with Shift or Ctrl held selects, and
// never drags. Call it as el is made; it makes the card's overlay, which
// lasts as long as the component does.
func DragFrom(el ui.Element, o DragOpts) {
	if o.Payload == nil {
		return
	}
	d := &drag
	c := ui.Current()
	id := dragID{o.Scope, o.Key}
	var started *DragPayload
	el.DragFrom(func() any {
		if c.Modifiers() != 0 {
			return nil
		}
		p := o.Payload()
		if p == nil {
			return nil
		}
		started = p
		return p
	}).DragStartDistance(dragDistance).OnDragging(func(on bool) {
		if on && started != nil {
			d.begin(started, id)
		} else if !on {
			started = nil
			d.end()
		}
	})
	ui.Show(func() bool { return d.owner.Get() == id && d.over.Get() != "" }, func() { d.ghost(o) })
}

// ghostPlace is where the card of width w goes for a pointer at (x, y) in a
// window ww wide: 14 DIPs right of the pointer and 10 below, flipped to the
// pointer's left near the window's right edge.
func ghostPlace(x, y, w, ww float32) (left, top float32) {
	left = x + 14
	if left+w > ww {
		left = x - 14 - w
	}
	return left, y + 10
}

// ghost builds the drag card above the window while the drag is over a
// target: artwork, the payload's label and a caption saying what a drop
// does, 14 DIPs right of the pointer and 10 below, flipped to its left near
// the window's right edge.
func (d *dragEngine) ghost(o DragOpts) {
	c := ui.Current()
	p := d.payload.Peek()
	if p == nil {
		return
	}
	tk := theme.Current()
	title, caption := tk.Type["body"], tk.Type["meta"]
	const maxW, art, pad, gap = 288, 32, 6, 10
	withArt := p.Art != "" && o.Art != nil
	// The card's width: the wider of its two lines and what is around them.
	width := func() float32 {
		tw := ui.ShapeText(p.Label, style.FontSize(title.Size), math.MaxFloat32).Width
		cw := ui.ShapeText(d.caption.Get(), style.FontSize(caption.Size), math.MaxFloat32).Width
		w := pad + pad + gap + max(tw, cw) + 6 + 4 // the border and a little slack
		if withArt {
			w += art
		} else {
			w -= gap
		}
		return min(w, maxW)
	}
	winSize := c.Size() // one reader, followed by place
	place := func() (float32, float32, float32) {
		w := width()
		at := d.at.Get()
		left, top := ghostPlace(at.X, at.Y, w, winSize.Get().Width)
		return left, top, w
	}
	ui.Overlay(func() {
		card := ui.Row().Style(
			style.Position(style.Absolute),
			style.Left(func() float32 { l, _, _ := place(); return l }),
			style.Top(func() float32 { _, t, _ := place(); return t }),
			style.Width(func() float32 { _, _, w := place(); return w }),
			style.Padding(pad, 12, pad, pad), style.Gap(gap), style.Align(style.Center),
			style.Radius(tk.Radius["lg"]), style.Background(theme.C("raised")),
			style.BorderWidth(1), style.BorderColor(theme.C("line")),
		).IgnoreInput(true)
		if sh, ok := tk.Shadow["float"]; ok {
			card.Style(style.Shadow(style.BoxShadow{X: sh.X, Y: sh.Y, Blur: sh.Blur, Spread: sh.Spread, Color: sh.Color}))
		}
		card.Children(func() {
			if withArt {
				Artwork(o.Art, p.Art, art, ArtOpts{Radius: tk.Radius["sm"]})
			}
			ui.Column().Style(style.MinWidth(0), style.Grow(1)).Children(func() {
				ui.Text(p.Label).Style(style.FontSize(title.Size), style.FixedLineHeight(title.LineHeight), style.TextColor(theme.C("ink")), style.SingleLine(true))
				ui.Show(func() bool { return d.caption.Get() != "" }, func() {
					ui.Text(d.caption.Get).Style(style.FontSize(caption.Size), style.FixedLineHeight(caption.LineHeight), style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
				})
			})
		})
	})
}
