package settings

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/module"
)

// tell announces msg as it changes, as an aria-live="polite" region does:
// the first sight of a line is not announced (the page already reads it),
// later changes are. An empty msg says nothing. Call it as the section is
// made.
func (s *settings) tell(msg func() string) {
	c := ui.Current()
	seen := false
	ui.Watch(msg, func(m, _ string) {
		if !seen {
			seen = true
			return
		}
		if m != "" {
			c.Announce(m)
		}
	})
}

// shortcuts is every registered shortcut with its effective keys
// (Env.Shortcuts), none without a shell.
func (s *settings) shortcuts() []module.BoundShortcut {
	if s.env.Shortcuts == nil {
		return nil
	}
	return s.env.Shortcuts()
}

// stampTime is a Unix-millisecond stamp as a time; 0 (never) is the zero time.
func stampTime(ms int64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}
