package myna

import (
	"fmt"
	"regexp"
	"strings"
)

// The text form of a log: days, then projects, then items, by indentation. myna prints it as the
// pretty view (formatPretty), and reads it to import a log kept as text (parseText).

// formatPretty is the log as text: a day line with its hours, two-space projects and
// four-space items with their refs after two spaces.
func formatPretty(days []*Day) string {
	var out []string
	for _, d := range days {
		if len(out) > 0 {
			out = append(out, "")
		}
		if d.Hours == nil {
			out = append(out, d.Date)
		} else {
			out = append(out, d.Date+" "+formatHours(*d.Hours))
		}
		for _, p := range d.Projects {
			out = append(out, "  "+p.Name)
			for _, it := range p.Items {
				out = append(out, "    "+itemText(it))
			}
		}
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

// itemText is an item as one line: optional hours, the text, then refs after two spaces.
func itemText(it *Item) string {
	s := it.Text
	if it.Hours != nil {
		s = formatHours(*it.Hours) + " " + s
	}
	if len(it.Refs) > 0 {
		s += "  " + strings.Join(it.Refs, " ")
	}
	return s
}

type textItem struct {
	text  string
	hours *float64
	refs  []string
}

type textProject struct {
	name  string
	items []textItem
}

type textDay struct {
	date     string
	hours    *float64
	projects []*textProject
}

var startsNonSpace = regexp.MustCompile(`^\S`)

// parseText reads a log in the text form. Comments (# lines) are dropped.
func parseText(text, path string) ([]*textDay, []string) {
	var days []*textDay
	var errs []string
	var day *textDay
	var project *textProject
	for i, raw := range strings.Split(text, "\n") {
		at := fmt.Sprintf("%s:%d", path, i+1)
		line := strings.TrimRight(raw, " \t\r")
		switch {
		case line == "", strings.HasPrefix(line, "#"):
		case startsNonSpace.MatchString(line):
			f := strings.Fields(line)
			if !isYmd(f[0]) {
				errs = append(errs, fmt.Sprintf("%s: expected a date like 2026-11-24, got %q", at, line))
				continue
			}
			day = &textDay{date: f[0]}
			if len(f) > 1 {
				h, ok := parseHours(f[1])
				if !ok || len(f) > 2 {
					errs = append(errs, fmt.Sprintf("%s: bad day line %q", at, line))
					continue
				}
				day.hours = &h
			}
			project = nil
			days = append(days, day)
		case strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   "):
			if day == nil {
				errs = append(errs, at+": project before any day")
				continue
			}
			project = &textProject{name: strings.TrimSpace(line)}
			day.projects = append(day.projects, project)
		case strings.HasPrefix(line, "    ") && !strings.HasPrefix(line, "     "):
			if project == nil {
				errs = append(errs, at+": item before any project")
				continue
			}
			body := line[4:]
			var hours *float64
			if first, rest, ok := strings.Cut(body, " "); ok {
				if h, ok := parseHours(first); ok {
					hours, body = &h, rest
				}
			}
			text, refs := splitRefs(body)
			if text == "" {
				errs = append(errs, at+": item has no text")
				continue
			}
			project.items = append(project.items, textItem{text, hours, refs})
		default:
			errs = append(errs, at+": indent with 2 spaces for a project or 4 for an item")
		}
	}
	return days, errs
}
