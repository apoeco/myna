package myna

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// The current log is the replay of every event in time order. Adds make items; the other ops
// change them. Items keep the order they were added in, and so do a day's projects, which is
// what the pretty view and reports show.

type Item struct {
	ID      string   `json:"id"`
	Day     string   `json:"day"`
	Project string   `json:"project"`
	Text    string   `json:"text"`
	Refs    []string `json:"refs"`
	Hours   *float64 `json:"hours"`
	Tags    []string `json:"tags,omitempty"`
	By      string   `json:"by,omitempty"`
	Draft   bool     `json:"draft,omitempty"`
	Source  string   `json:"source,omitempty"`
	Added   string   `json:"added"`
	Changed string   `json:"changed"`

	head    string // newest event applied to it, which a new amend names as its base
	changed time.Time
	removed bool
	seq     int
}

type Project struct {
	Name  string  `json:"name"`
	Items []*Item `json:"items"`
}

type Day struct {
	Date     string     `json:"date"`
	Hours    *float64   `json:"hours"`
	Projects []*Project `json:"projects"`
}

type closed struct {
	from, to string
	at       time.Time
}

type Log struct {
	Events []Event
	Items  []*Item // live items, in the order they were added
	// Dismissed are removed items that came from suggest or a source, so they aren't offered again.
	Dismissed []*Item
	Days      []*Day // every day with items or hours, oldest first
	byID      map[string]*Item
	dayHours  map[string]*float64
	dayHead   map[string]string
	closed    []closed
	Errors    []string // the events can't all be applied as written
	Warnings  []string // they can, but two machines disagreed, or similar
}

func sortEvents(events []Event) []Event {
	out := append([]Event(nil), events...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.Before(out[j].at) })
	return out
}

// fold replays events. It never fails: what it can't apply becomes an error to report.
func fold(events []Event) *Log {
	l := &Log{Events: sortEvents(events), byID: map[string]*Item{}, dayHours: map[string]*float64{}, dayHead: map[string]string{}}
	seen := map[string]Event{}
	var all []*Item
	// Adds first, so an amend from a machine whose clock ran behind still finds its item.
	for _, ev := range l.Events {
		if prev, dup := seen[ev.ID]; dup {
			if string(encodeEvent(stripPlace(prev))) != string(encodeEvent(stripPlace(ev))) {
				l.Errors = append(l.Errors, fmt.Sprintf("%s: id %s is already used by a different event (%s)", ev.where, ev.ID, prev.where))
			}
			continue
		}
		seen[ev.ID] = ev
		if ev.Op != "add" {
			continue
		}
		it := &Item{ID: ev.ID, Day: ev.Day, Project: strings.TrimSpace(ev.Project), Text: strings.TrimSpace(ev.Text), Refs: nonNil(ev.Refs),
			Hours: ev.Hours, Tags: ev.Tags, By: ev.By, Draft: ev.Draft, Source: ev.Source, Added: ev.At, Changed: ev.At, head: ev.ID, changed: ev.at, seq: len(all)}
		all = append(all, it)
		l.byID[it.ID] = it
	}
	applied := map[string]bool{}
	conflicts := map[string]string{}
	for _, ev := range l.Events {
		if ev.Op == "add" || applied[ev.ID] {
			continue
		}
		applied[ev.ID] = true
		switch ev.Op {
		case "amend", "remove", "confirm":
			it := l.byID[ev.Target]
			if it == nil {
				l.Errors = append(l.Errors, fmt.Sprintf("%s: %s of %s, but no item has that id", ev.where, ev.Op, ev.Target))
				continue
			}
			if it.removed {
				l.Warnings = append(l.Warnings, fmt.Sprintf("%s: %s of %s, which was already removed", ev.where, ev.Op, ev.Target))
				continue
			}
			if ev.Base != "" && ev.Base != it.head {
				conflicts[it.ID] = fmt.Sprintf("%s %s was changed on two machines at once (%s, %s); the later change won, so check it says what you want, then amend it to clear this",
					it.Day, it.ID, l.describe(it.head), l.describe(ev.ID))
			} else {
				delete(conflicts, it.ID) // a change made after seeing both settles it
			}
			switch ev.Op {
			case "remove":
				it.removed = true
			case "confirm":
				it.Draft = false
			case "amend":
				if ev.Day != "" {
					it.Day = ev.Day
				}
				if p := strings.TrimSpace(ev.Project); p != "" {
					it.Project = p
				}
				if t := strings.TrimSpace(ev.Text); t != "" {
					it.Text = t
				}
				if ev.Refs != nil {
					it.Refs = ev.Refs
				}
				if ev.Hours != nil {
					it.Hours = ev.Hours
				}
				if ev.Tags != nil {
					it.Tags = ev.Tags
				}
				for _, c := range ev.Clear {
					switch c {
					case "hours":
						it.Hours = nil
					case "refs":
						it.Refs = []string{}
					case "tags":
						it.Tags = nil
					}
				}
			}
			it.head, it.changed, it.Changed = ev.ID, ev.at, ev.At
		case "hours":
			head := l.dayHead[ev.Day]
			if ev.Base != head && ev.Base != "" && head != "" && !sameHours(l.dayHours[ev.Day], ev.Hours) {
				conflicts["day "+ev.Day] = fmt.Sprintf("%s's hours were set on two machines at once (%s, %s); the later one won (%s), so set them again to clear this",
					ev.Day, l.describe(head), l.describe(ev.ID), hoursText(ev.Hours))
			} else {
				delete(conflicts, "day "+ev.Day)
			}
			if contains(ev.Clear, "hours") {
				l.dayHours[ev.Day] = nil
			} else {
				l.dayHours[ev.Day] = ev.Hours
			}
			l.dayHead[ev.Day] = ev.ID
		case "close":
			l.closed = append(l.closed, closed{ev.From, ev.To, ev.at})
		}
	}
	keys := make([]string, 0, len(conflicts))
	for k := range conflicts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		l.Warnings = append(l.Warnings, conflicts[k])
	}
	for _, it := range all {
		if !it.removed {
			l.Items = append(l.Items, it)
		} else if it.By == "suggest" || it.Source != "" {
			l.Dismissed = append(l.Dismissed, it)
		}
	}
	l.Days = buildDays(l.Items, l.dayHours)
	return l
}

func buildDays(items []*Item, dayHours map[string]*float64) []*Day {
	byDate := map[string]*Day{}
	get := func(date string) *Day {
		if byDate[date] == nil {
			byDate[date] = &Day{Date: date, Projects: []*Project{}}
		}
		return byDate[date]
	}
	for date, h := range dayHours {
		get(date).Hours = h
	}
	sorted := append([]*Item(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].seq < sorted[j].seq })
	for _, it := range sorted {
		d := get(it.Day)
		var p *Project
		for _, x := range d.Projects {
			if x.Name == it.Project {
				p = x
			}
		}
		if p == nil {
			p = &Project{Name: it.Project}
			d.Projects = append(d.Projects, p)
		}
		p.Items = append(p.Items, it)
	}
	days := make([]*Day, 0, len(byDate))
	for _, d := range byDate {
		if d.Hours != nil || len(d.Projects) > 0 {
			days = append(days, d)
		}
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Date < days[j].Date })
	return days
}

// bySource finds the item, live or dismissed, that came from a source key.
func (l *Log) bySource(key string) (it *Item, dismissed bool) {
	for _, x := range l.Items {
		if x.Source == key {
			return x, false
		}
	}
	for _, x := range l.Dismissed {
		if x.Source == key {
			return x, true
		}
	}
	return nil, false
}

// describe names an event by machine and time: "home-mini at 2026-11-30 11:01".
func (l *Log) describe(id string) string {
	for _, ev := range l.Events {
		if ev.ID == id {
			return fmt.Sprintf("%s at %s %s", ev.machine, ev.At[:10], ev.At[11:16])
		}
	}
	return id
}

func (l *Log) day(date string) *Day {
	for _, d := range l.Days {
		if d.Date == date {
			return d
		}
	}
	return nil
}

func (l *Log) itemsOn(date string) []*Item {
	var out []*Item
	if d := l.day(date); d != nil {
		for _, p := range d.Projects {
			out = append(out, p.Items...)
		}
	}
	return out
}

func (l *Log) daysIn(r [2]string) []*Day {
	var out []*Day
	for _, d := range l.Days {
		if d.Date >= r[0] && d.Date <= r[1] {
			out = append(out, d)
		}
	}
	return out
}

// last is the item added or changed most recently.
func (l *Log) last() *Item {
	var best *Item
	for _, it := range l.Items {
		if best == nil || !it.changed.Before(best.changed) {
			best = it
		}
	}
	return best
}

// closedOn is whether a day is in an invoiced range: a close event, or invoiced in client.conf.
func (l *Log) closedOn(date string, c *Conf) bool {
	for _, r := range l.closed {
		if date >= r.from && date <= r.to {
			return true
		}
	}
	for _, r := range list(c.Get("invoiced")) {
		a, b, ok := strings.Cut(r, "..")
		if !ok {
			b = a
		}
		if date >= a && date <= b {
			return true
		}
	}
	return false
}

// dayHoursOf is what a day bills: its own hours, else the sum of its items when all have hours.
func dayHoursOf(d *Day) *float64 {
	if d.Hours != nil {
		return d.Hours
	}
	var items []*Item
	for _, p := range d.Projects {
		items = append(items, p.Items...)
	}
	if len(items) == 0 || !all(items, func(it *Item) bool { return it.Hours != nil }) {
		return nil
	}
	sum := 0.0
	for _, it := range items {
		sum += *it.Hours
	}
	return &sum
}

func stripPlace(ev Event) Event { ev.machine, ev.where, ev.at = "", "", time.Time{}; return ev }

func nonNil(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}

func sameHours(a, b *float64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func hoursText(h *float64) string {
	if h == nil {
		return "no hours"
	}
	return formatHours(*h)
}

func clip(s string) string {
	if r := []rune(s); len(r) > 50 {
		return string(r[:47]) + "..."
	}
	return s
}

func ptr[T any](v T) *T { return &v }
