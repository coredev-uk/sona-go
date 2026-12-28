package kit

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The option fields marked "any" in this package (ButtonOpts.Disabled,
// InputOpts.Invalid, the labels and the texts) take what a property of MyGo
// does: a plain value, a function returning it, or a *ui.Signal or *ui.Memo
// of it. Which one is chosen where the control is made; a value of the wrong
// type panics, as MyGo's own would not compile.

// split reports v, a T or a function, signal or memo of T (nil is T's zero),
// as the value and, when it changes, the function that gives it (nil for a
// constant).
func split[T comparable](v any) (value T, fn func() T) {
	switch x := v.(type) {
	case nil:
	case T:
		value = x
	case func() T:
		fn = x
	case *ui.Signal[T]:
		fn = x.Get
	case *ui.Memo[T]:
		fn = x.Get
	default:
		// A number given as an int or a float32 where a float64 is wanted.
		var f float64
		switch n := v.(type) {
		case int:
			f = float64(n)
		case float32:
			f = float64(n)
		default:
			panic(fmt.Sprintf("kit: %T given where a %T, or a function, signal or memo of one, is wanted", v, value))
		}
		num, ok := any(f).(T)
		if !ok {
			panic(fmt.Sprintf("kit: %T given where a %T, or a function, signal or memo of one, is wanted", v, value))
		}
		value = num
	}
	return value, fn
}

// getter is v as a function giving T, constant or not.
func getter[T comparable](v any) func() T {
	value, fn := split[T](v)
	if fn != nil {
		return fn
	}
	return func() T { return value }
}

// setDisabled gives e the disabled state v says.
func setDisabled(e ui.Element, v any) {
	if on, fn := split[bool](v); fn != nil {
		e.Disabled(fn)
	} else if on {
		e.Disabled(true)
	}
}

// setLabel names e as v says; "" names nothing.
func setLabel(e ui.Element, v any) {
	if str, fn := split[string](v); fn != nil {
		e.Label(fn)
	} else if str != "" {
		e.Label(str)
	}
}

// setDescription describes e as v says; "" describes nothing.
func setDescription(e ui.Element, v any) {
	if str, fn := split[string](v); fn != nil {
		e.Description(fn)
	} else if str != "" {
		e.Description(str)
	}
}

// setChecked marks e checked as v says.
func setChecked(e ui.Element, v any) {
	if on, fn := split[bool](v); fn != nil {
		e.Checked(fn)
	} else {
		e.Checked(on)
	}
}

// textOf is theme.Text of v, a string or a function, signal or memo of one.
func textOf(v any, style string) ui.Element {
	if str, fn := split[string](v); fn != nil {
		return theme.Text(fn, style)
	} else {
		return theme.Text(str, style)
	}
}

// plainText is ui.Text of v as textOf is theme.Text.
func plainText(v any) ui.Element {
	if str, fn := split[string](v); fn != nil {
		return ui.Text(fn)
	} else {
		return ui.Text(str)
	}
}

// Const is a function giving v, for an option that takes one where a value
// does not change.
func Const[T any](v T) func() T { return func() T { return v } }

// controlsRadius is a radius token of the current theme.
func controlsRadius(name string) float32 { return theme.Current().Radius[name] }

// controlsWatchWidth is e's width as the last frame laid it out, followed:
// what is laid out from a measured width settles as the width does (the
// clamp of Notes, the slots of an empty page). Call it where e is made.
func controlsWatchWidth(e ui.Element) func() float32 {
	size := e.Size()
	return ui.NewMemo(func() float32 { return size.Get().Width }).Get
}
