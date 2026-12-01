package myna

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Dates are YYYY-MM-DD strings. Arithmetic happens in UTC, so daylight saving never shifts a day.

var ymdRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func parseYmd(s string) (time.Time, bool) {
	if !ymdRe.MatchString(s) {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

func isYmd(s string) bool { _, ok := parseYmd(s); return ok }

func mustYmd(s string) time.Time {
	t, ok := parseYmd(s)
	if !ok {
		fail("bad date %q (want YYYY-MM-DD)", s)
	}
	return t
}

func addDays(s string, n int) string { return mustYmd(s).AddDate(0, 0, n).Format("2006-01-02") }
func isWeekend(s string) bool {
	w := mustYmd(s).Weekday()
	return w == time.Saturday || w == time.Sunday
}
func weekdayName(s string) string { return mustYmd(s).Weekday().String() }
func dayLabel(s string) string    { return mustYmd(s).Format("Mon 2 Jan") }
func shortDate(s string) string   { return mustYmd(s).Format("2 Jan") }
func longDate(s string) string    { return mustYmd(s).Format("2 January 2006") }
func monthOf(date string) string  { return date[:7] }

func rangeLabel(from, to string) string {
	if from == to {
		return longDate(from)
	}
	if from[:7] == to[:7] {
		return fmt.Sprintf("%d–%s", mustYmd(from).Day(), longDate(to))
	}
	return longDate(from) + " – " + longDate(to)
}

func (e *Env) resolveDate(s string) string {
	switch s {
	case "", "today":
		return e.Today()
	case "yesterday":
		return addDays(e.Today(), -1)
	}
	if !isYmd(s) {
		fail("bad date %q (want YYYY-MM-DD, today or yesterday)", s)
	}
	return s
}

var periods = []string{"semi-monthly", "monthly", "weekly", "biweekly"}
var weekdays = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

func lastOfMonth(t time.Time) int {
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// periodContaining is the billing period, per the client's settings, that a date falls in.
func periodContaining(date string, c *Conf) [2]string {
	t := mustYmd(date)
	iso := func(d int) string {
		return time.Date(t.Year(), t.Month(), d, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	switch c.Get("period") {
	case "semi-monthly":
		if t.Day() <= 15 {
			return [2]string{iso(1), iso(15)}
		}
		return [2]string{iso(16), iso(lastOfMonth(t))}
	case "monthly":
		return [2]string{iso(1), iso(lastOfMonth(t))}
	case "weekly":
		start := addDays(date, -((int(t.Weekday()) - weekStart(c) + 7) % 7))
		return [2]string{start, addDays(start, 6)}
	case "biweekly":
		anchor := c.Get("period-anchor")
		a, ok := parseYmd(anchor)
		if !ok {
			fail("period = biweekly needs period-anchor = <a date a period starts on>")
		}
		days := int(t.Sub(a).Hours() / 24)
		n := days / 14
		if days < 0 && days%14 != 0 {
			n--
		}
		start := addDays(anchor, n*14)
		return [2]string{start, addDays(start, 13)}
	}
	fail("unknown period %q (want %s)", c.Get("period"), strings.Join(periods, ", "))
	return [2]string{}
}

func weekStart(c *Conf) int {
	ws := strings.ToLower(c.Get("week-start"))
	if len(ws) > 3 {
		ws = ws[:3]
	}
	for i, w := range weekdays {
		if w == ws {
			return i
		}
	}
	fail("bad week-start %q (want mon, tue, ... sun)", c.Get("week-start"))
	return 0
}

// resolveRange reads the range arguments every reading command takes:
// (none) | current | prev | all | <date> | <from> <to>.
func (e *Env) resolveRange(args []string, c *Conf) [2]string {
	if len(args) >= 2 {
		r := [2]string{e.resolveDate(args[0]), e.resolveDate(args[1])}
		if r[0] > r[1] {
			fail("range starts after it ends (%s > %s)", r[0], r[1])
		}
		return r
	}
	which := "current"
	if len(args) == 1 {
		which = args[0]
	}
	switch which {
	case "current":
		return periodContaining(e.Today(), c)
	case "prev":
		return periodContaining(addDays(periodContaining(e.Today(), c)[0], -1), c)
	case "all":
		return [2]string{"0000-01-01", "9999-12-31"}
	}
	if which == "today" || which == "yesterday" || isYmd(which) {
		d := e.resolveDate(which)
		return [2]string{d, d}
	}
	fail("unknown period %q (current, prev, all, a date, or <from> <to>)", which)
	return [2]string{}
}
