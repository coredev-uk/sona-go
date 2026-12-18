package player

import (
	"context"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// sleepUI is the sleep timer's state (v0.2.0's SleepTimer.tsx).
type sleepUI struct {
	menu kit.Menu
	// chosen is the minutes the user picked this session ("15"…): the radio
	// that shows while a timer they set runs.
	chosen string
}

// sleepChoice is a row of the timer's menu: minutes, or the end of the
// song or of the queue.
type sleepChoice struct {
	value string // "15", "track", "queue"
	label string
}

// sleepChoices are the timer choices, in the menu's order.
func sleepChoices() []sleepChoice {
	return []sleepChoice{
		{"15", i18n.T("In 15 minutes")},
		{"30", i18n.T("In 30 minutes")},
		{"45", i18n.T("In 45 minutes")},
		{"60", i18n.T("In 1 hour")},
		{"120", i18n.T("In 2 hours")},
		{"track", i18n.T("At the end of this song")},
		{"queue", i18n.T("At the end of the queue")},
	}
}

// minutesLeft is the minutes (rounded up) until endsAt (Unix ms).
func minutesLeft(endsAt int64, now time.Time) int {
	left := endsAt - now.UnixMilli()
	return int(max((left+59_999)/60_000, 0))
}

// setSleep sets the sleep timer: mode "after" (in minutes), "track" or
// "queue"; "" turns it off (v0.2.0's setSleep).
func (p *player) setSleep(mode string, minutes int) {
	p.run(func() string { return i18n.T("Couldn't set the sleep timer") }, func(context.Context) error {
		return p.svc.SetSleep(mode, minutes)
	})
}

// sleepButton is the moon in the bar and its menu: pauses playback after a
// while, or at the end of the song or the queue, fading out over the last
// 10 seconds. While it runs the moon is solid, and shows the minutes left.
func (p *player) sleepButton() {
	c := ui.Current()
	sleep := func() *services.SleepTimer { return p.state().Sleep }
	// minute counts the minute boundaries of a countdown: the minutes left
	// and the status are worked out again as each passes, not every second.
	minute := ui.NewSignal(0)
	var cancel func()
	type countdown struct {
		ends   int64
		minute int
	}
	ui.Watch(func() countdown {
		n := minute.Get()
		if sl := sleep(); sl != nil && sl.Mode == "after" {
			return countdown{sl.EndsAt, n}
		}
		return countdown{0, n}
	}, func(cd, _ countdown) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if left := cd.ends - p.now().UnixMilli(); cd.ends > 0 && left > 0 {
			// Tick on the minute boundary of the countdown, not every second.
			cancel = c.After(time.Duration(left%60_000+50)*time.Millisecond, func() { minute.Set(minute.Peek() + 1) })
		}
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	// left is the minutes (rounded up) of a running countdown; until its end.
	left := func() (minutes int, until string, ok bool) {
		minute.Get()
		sl := sleep()
		if sl == nil || sl.Mode != "after" {
			return 0, "", false
		}
		return minutesLeft(sl.EndsAt, p.now()), i18n.FormatClock(time.UnixMilli(sl.EndsAt)), true
	}
	status := func() string {
		sl := sleep()
		switch {
		case sl == nil:
			return i18n.T("Sleep timer")
		case sl.Mode == "after":
			minutes, until, _ := left()
			return i18n.T("Sleep timer: {minutes}m left, pauses at {until}", "minutes", minutes, "until", until)
		case sl.Mode == "track":
			return i18n.T("Sleep timer: pauses after this song")
		}
		return i18n.T("Sleep timer: pauses after the queue")
	}
	text := func() string {
		if minutes, _, ok := left(); ok {
			return i18n.T("{minutes}m", "minutes", minutes)
		}
		return ""
	}
	btn := kit.Button(text, kit.ButtonOpts{
		Variant: kit.Ghost, Size: kit.SizeSM, Icon: "moon", Filled: func() bool { return sleep() != nil }, Muted: func() bool { return sleep() == nil },
		Disabled: func() bool { return p.idle() && sleep() == nil }, A11yLabel: status, Tip: status,
	}).Key("sleep")
	p.sleep.menu.Show(kit.MenuOpts{ID: "sleep-menu", Label: i18n.T("Stop playing"), Width: 240}, btn, func() []kit.MenuItem {
		_, until, _ := left()
		return p.sleepItems(sleep(), until)
	})
	btn.Role(ui.RoleMenuButton).HasPopup(ui.PopupMenu).Expanded(p.sleep.menu.IsOpen) // it opens a menu
	btn.OnClick(func() { p.sleep.menu.OpenFrom(btn.FocusVisible()) })
}

// sleepItems are the menu's rows.
func (p *player) sleepItems(sleep *services.SleepTimer, until string) []kit.MenuItem {
	// The radio: the minutes the user picked while the timer they set runs.
	value := ""
	if sleep != nil {
		value = sleep.Mode
		if sleep.Mode == "after" {
			value = p.sleep.chosen
		}
	}
	items := []kit.MenuItem{{Key: "heading", Kind: kit.MenuLabel, Label: i18n.T("Stop playing")}}
	for i, ch := range sleepChoices() {
		if i == 5 {
			items = append(items, kit.MenuItem{Key: "sep-choices", Kind: kit.MenuSeparator})
		}
		items = append(items, kit.MenuItem{
			Key: ch.value, Kind: kit.MenuRadio, Label: ch.label, Checked: value == ch.value,
			Run: func() {
				p.sleep.chosen = ch.value
				if mins, err := strconv.Atoi(ch.value); err == nil {
					p.setSleep("after", mins)
					return
				}
				p.setSleep(ch.value, 0)
			},
		})
	}
	if sleep == nil {
		return items
	}
	var note string
	switch sleep.Mode {
	case "after":
		note = i18n.StripTags(i18n.T("Pauses at <0>{until}</0>, fading out over the last 10 seconds.", "until", until))
	case "track":
		note = i18n.T("Pauses when this song ends, fading out over the last 10 seconds.")
	default:
		note = i18n.T("Pauses when the last song you queued ends, fading out over the last 10 seconds.")
	}
	return append(items,
		kit.MenuItem{Key: "sep-off", Kind: kit.MenuSeparator},
		kit.MenuItem{Key: "note", Kind: kit.MenuLabel, Label: note},
		kit.MenuItem{Key: "off", Kind: kit.MenuAction, Label: i18n.T("Turn off sleep timer"), Inset: true, Run: func() { p.setSleep("", 0) }},
	)
}
