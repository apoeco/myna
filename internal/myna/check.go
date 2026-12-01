package myna

import (
	"fmt"
	"math"
	"strings"
)

// check: the rules a log has to follow (SPEC.md section 2), over the replayed log. Messages
// name an item by its day, id and the start of its text, since there are no lines to point at.

func itemPlace(it *Item) string { return fmt.Sprintf("%s %s %q", it.Day, it.ID, clip(it.Text)) }

var refNames = map[string]string{"pr": "PR", "ticket": "ticket", "url": "doc link", "scheme": "doc link"}

func refKindNames(kinds []string) string {
	var out []string
	for _, k := range kinds {
		out = append(out, refNames[k])
	}
	return strings.Join(uniq(out), " or ")
}

// checkLog returns errors (the log breaks a rule) and warnings (worth a look) for days in range.
func checkLog(l *Log, c *Conf, r [2]string) (errs, warns []string) {
	errs = append(errs, l.Errors...)
	warns = append(warns, l.Warnings...)
	shipped := map[string]*Item{} // PR → the item it shipped in, across every day so far
	for _, d := range l.Days {
		var items []*Item
		for _, p := range d.Projects {
			items = append(items, p.Items...)
		}
		inRange := d.Date >= r[0] && d.Date <= r[1]
		e := func(format string, args ...any) {
			if inRange {
				errs = append(errs, fmt.Sprintf(format, args...))
			}
		}
		w := func(format string, args ...any) {
			if inRange {
				warns = append(warns, fmt.Sprintf(format, args...))
			}
		}

		withHours := 0
		sum := 0.0
		for _, it := range items {
			if it.Hours != nil {
				withHours++
				sum += *it.Hours
			}
		}
		if withHours > 0 && withHours < len(items) {
			e("%s has hours on some items but not others; put hours on every item or on none", d.Date)
		}
		if d.Hours != nil && withHours == len(items) && len(items) > 0 && math.Abs(sum-*d.Hours) > 0.001 {
			e("%s: items add up to %s but the day says %s", d.Date, formatHours(sum), formatHours(*d.Hours))
		}
		if dayHoursOf(d) == nil {
			if isWeekend(d.Date) && d.Hours == nil {
				w("%s is a %s with no hours; ask whether it bills, then myna hours %s <h> (0h to leave it out)", d.Date, weekdayName(d.Date), d.Date)
			} else {
				w("%s has no hours yet", d.Date)
			}
		}
		for _, cl := range l.closed {
			if d.Date < cl.from || d.Date > cl.to {
				continue
			}
			for _, it := range items {
				if it.changed.After(cl.at) {
					w("%s changed after %s..%s was invoiced, so it no longer matches the invoice", itemPlace(it), cl.from, cl.to)
				}
			}
		}

		prsToday := map[string]*Item{}
		for _, it := range items {
			kind := kindOf(it.Text, c)
			if kind == "" {
				verb := firstWord(it.Text)
				if verb == "" {
					verb = clip(it.Text)
				}
				e("%s: %q isn't a known verb; reword it, or map it with myna config set kind <%s> %s", itemPlace(it), verb, strings.Join(kindOrder, "|"), verb)
			}
			var kinds []string
			for _, ref := range it.Refs {
				kinds = append(kinds, refKind(ref))
			}
			rule := refRules[kind]
			if rule.need != nil && !some(kinds, func(k string) bool { return contains(rule.need, k) }) {
				e("%s: a %s item needs a %s ref", itemPlace(it), kind, refKindNames(rule.need))
			}
			if rule.want != nil && !some(kinds, func(k string) bool { return contains(rule.want, k) }) {
				w("%s: a %s item usually links its %s", itemPlace(it), kind, refKindNames(rule.want))
			}
			for _, ref := range it.Refs {
				for _, p := range refProblems(ref, c) {
					if p.err {
						e("%s: %s", itemPlace(it), p.msg)
					} else {
						w("%s: %s", itemPlace(it), p.msg)
					}
				}
			}
			if it.Draft {
				w("%s is a draft; confirm it (myna confirm %s) or remove it", itemPlace(it), it.ID)
			}
			for _, ref := range it.Refs {
				if refKind(ref) != "pr" {
					continue
				}
				key := prKey(ref, c)
				if other := prsToday[key]; other != nil {
					e("%s: %s already has an item that day (%s); fold them into one with myna amend %s and myna remove %s", itemPlace(it), ref, other.ID, other.ID, it.ID)
				} else {
					prsToday[key] = it
				}
				if kind == "shipped" {
					if other := shipped[key]; other != nil {
						e("%s: %s already shipped on %s (%s)", itemPlace(it), ref, other.Day, other.ID)
					} else {
						shipped[key] = it
					}
				}
			}
		}
	}
	return errs, warns
}
