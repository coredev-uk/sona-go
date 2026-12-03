package replay

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/coredev-uk/sona-go/internal/services"
)

// period is a Replay period read from its ID (ReplayPeriod.ID): All Time, a
// year or a month of one. The zero value is "none".
type period struct {
	kind  string // ReplayAllTime, ReplayYear, ReplayMonth; "" for none
	year  int
	month int
}

const allTimeID = "all-time"

func yearID(y int) string     { return "year-" + strconv.Itoa(y) }
func monthID(y, m int) string { return fmt.Sprintf("month-%d-%d", y, m) }

// parsePeriod reads "all-time", "year-2025" or "month-2025-11"; anything
// else, a route typed by hand or an old one, is none.
func parsePeriod(id string) period {
	switch {
	case id == allTimeID:
		return period{kind: services.ReplayAllTime}
	case strings.HasPrefix(id, "year-"):
		if y, ok := number(id[len("year-"):]); ok && y > 0 {
			return period{kind: services.ReplayYear, year: y}
		}
	case strings.HasPrefix(id, "month-"):
		y, m, ok := strings.Cut(id[len("month-"):], "-")
		year, yok := number(y)
		month, mok := number(m)
		if ok && yok && mok && year > 0 && month >= 1 && month <= 12 {
			return period{kind: services.ReplayMonth, year: year, month: month}
		}
	}
	return period{}
}

// number is s as a whole number written without sign or zeros in front.
func number(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && strconv.Itoa(n) == s
}

// id is the period's ID ("" for none).
func (p period) id() string {
	switch p.kind {
	case services.ReplayAllTime:
		return allTimeID
	case services.ReplayYear:
		return yearID(p.year)
	case services.ReplayMonth:
		return monthID(p.year, p.month)
	}
	return ""
}

// yearly is the period as the year tabs know it: All Time, or the year a
// month belongs to.
func (p period) yearly() period {
	if p.kind == services.ReplayMonth {
		return period{kind: services.ReplayYear, year: p.year}
	}
	return p
}

// defaultPeriod is the period the page opens at: the newest year Apple has a
// Replay for (what ReplayService.Summary("") reads), else All Time; none for
// an account with no Replay.
func defaultPeriod(idx services.ReplayIndex) period {
	best := period{}
	for _, p := range idx.Periods {
		switch {
		case p.Kind == services.ReplayYear && p.Year > best.year:
			best = period{kind: services.ReplayYear, year: p.Year}
		case p.Kind == services.ReplayAllTime && best.kind == "":
			best = period{kind: services.ReplayAllTime}
		}
	}
	return best
}

// inProgress reports whether the year is the one still running: Apple's
// newest year, not yet final.
func inProgress(idx services.ReplayIndex, year int) bool {
	return year > 0 && year == idx.LatestYear && !idx.YearEnded
}
