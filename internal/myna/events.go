package myna

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Event is one line of a client's log (SPEC.md section 2). Events are only ever appended; the
// current log is what you get by replaying them in time order (fold.go).
type Event struct {
	ID      string   `json:"id"`
	At      string   `json:"at"`
	Op      string   `json:"op"`
	Target  string   `json:"target,omitempty"`
	Base    string   `json:"base,omitempty"`
	Day     string   `json:"day,omitempty"`
	From    string   `json:"from,omitempty"`
	To      string   `json:"to,omitempty"`
	Project string   `json:"project,omitempty"`
	Text    string   `json:"text,omitempty"`
	Refs    []string `json:"refs,omitempty"`
	Hours   *float64 `json:"hours,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	Clear   []string `json:"clear,omitempty"`
	Draft   bool     `json:"draft,omitempty"`
	Source  string   `json:"source,omitempty"`
	By      string   `json:"by,omitempty"`

	// Where the event was read from, for messages and for telling machines apart.
	machine string
	where   string
	at      time.Time
}

var ops = []string{"add", "amend", "remove", "confirm", "hours", "close"}
var bys = []string{"agent", "human", "suggest", "import"}

// Which fields each op takes. Anything else on the line is an error, so a typo can't hide.
var opFields = map[string][]string{
	"add":     {"day", "project", "text", "refs", "hours", "tags", "draft", "source", "by"},
	"amend":   {"target", "base", "day", "project", "text", "refs", "hours", "tags", "clear", "by"},
	"remove":  {"target", "base", "by"},
	"confirm": {"target", "base", "by"},
	"hours":   {"day", "base", "hours", "clear", "by"},
	"close":   {"from", "to", "by"},
}

var clearable = []string{"hours", "refs", "tags"}

const idAlphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// newID is 8 random characters: 40 bits, so two machines never pick the same one in practice.
func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	for i := range b {
		b[i] = idAlphabet[int(b[i])%len(idAlphabet)]
	}
	return string(b)
}

var idRe = `^[0-9a-z]{4,32}$`

var sourceKeyRe = mustRe(`^\S{1,200}$`)

func formatAt(t time.Time) string { return t.Format("2006-01-02T15:04:05.000Z07:00") }

// encodeEvent is the event as one line, fields in schema order, nothing escaped that needn't be.
func encodeEvent(ev Event) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(ev); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// decodeEvent reads one line strictly: unknown fields, fields the op doesn't take, and bad
// values are all errors.
func decodeEvent(line []byte) (Event, error) {
	var ev Event
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ev); err != nil {
		return ev, fmt.Errorf("not an event: %s", strings.TrimPrefix(err.Error(), "json: "))
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(line, &raw)
	if ev.ID == "" || !matches(idRe, ev.ID) {
		return ev, fmt.Errorf("id must be 4 to 32 lowercase letters and digits")
	}
	t, err := time.Parse(time.RFC3339Nano, ev.At)
	if err != nil {
		return ev, fmt.Errorf("at must be a time like 2026-11-27T16:42:10.000+02:00")
	}
	ev.at = t
	fields, ok := opFields[ev.Op]
	if !ok {
		return ev, fmt.Errorf("op must be one of %s", strings.Join(ops, ", "))
	}
	for k := range raw {
		if k != "id" && k != "at" && k != "op" && !contains(fields, k) {
			return ev, fmt.Errorf("%s doesn't take %q", ev.Op, k)
		}
	}
	need := func(cond bool, msg string) error {
		if !cond {
			return fmt.Errorf("%s needs %s", ev.Op, msg)
		}
		return nil
	}
	var errs []error
	switch ev.Op {
	case "add":
		errs = append(errs, need(isYmd(ev.Day), "a day (YYYY-MM-DD)"), need(strings.TrimSpace(ev.Project) != "", "a project"), need(strings.TrimSpace(ev.Text) != "", "text"))
	case "amend", "remove", "confirm":
		errs = append(errs, need(ev.Target != "", "a target (the id of the item)"))
		if ev.Day != "" {
			errs = append(errs, need(isYmd(ev.Day), "a day like YYYY-MM-DD"))
		}
	case "hours":
		errs = append(errs, need(isYmd(ev.Day), "a day (YYYY-MM-DD)"), need(ev.Hours != nil || contains(ev.Clear, "hours"), "hours, or clear: [\"hours\"]"))
	case "close":
		errs = append(errs, need(isYmd(ev.From) && isYmd(ev.To) && ev.From <= ev.To, "from and to (YYYY-MM-DD, from first)"))
	}
	if ev.Hours != nil && (*ev.Hours < 0 || *ev.Hours > 24) {
		errs = append(errs, fmt.Errorf("hours must be between 0 and 24"))
	}
	for _, c := range ev.Clear {
		if !contains(clearable, c) {
			errs = append(errs, fmt.Errorf("clear takes %s", strings.Join(clearable, ", ")))
		}
	}
	if ev.Source != "" && !sourceKeyRe.MatchString(ev.Source) {
		errs = append(errs, fmt.Errorf("source must be one word of up to 200 characters, like calendar:<event id>"))
	}
	if ev.By != "" && !contains(bys, ev.By) {
		errs = append(errs, fmt.Errorf("by must be one of %s", strings.Join(bys, ", ")))
	}
	for _, e := range errs {
		if e != nil {
			return ev, e
		}
	}
	return ev, nil
}

func matches(re, s string) bool { return mustRe(re).MatchString(s) }

// eventSchema is the JSON Schema an agent can write events against (myna schema).
const eventSchema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "myna event",
  "description": "One line of a myna log file (events/<machine>/YYYY-MM.jsonl). Lines are only appended. Prefer the myna CLI, which writes these for you.",
  "type": "object",
  "required": ["id", "at", "op"],
  "properties": {
    "id": { "type": "string", "pattern": "^[0-9a-z]{4,32}$", "description": "Unique id. For add, this is the item's id." },
    "at": { "type": "string", "format": "date-time", "description": "When the event was written, local time with its offset." },
    "op": { "enum": ["add", "amend", "remove", "confirm", "hours", "close"] },
    "target": { "type": "string", "description": "amend, remove, confirm: the id of the item (its add event)." },
    "base": { "type": "string", "description": "amend, remove, confirm, hours: the id of the newest event for that item or day when this was written. Lets check spot two machines changing the same thing." },
    "day": { "type": "string", "format": "date", "description": "add, hours: the work day it bills to. amend: move the item to this day." },
    "from": { "type": "string", "format": "date", "description": "close: first invoiced day." },
    "to": { "type": "string", "format": "date", "description": "close: last invoiced day." },
    "project": { "type": "string", "description": "The project, spelled as the tracker has it." },
    "text": { "type": "string", "description": "What was done, starting with a past-tense verb: merged, built, reviewed, investigated, wrote, filed, met, supported." },
    "refs": { "type": "array", "items": { "type": "string" }, "description": "KEY-123, repo#123, scheme:id or a URL. On amend, the full new set." },
    "hours": { "type": "number", "minimum": 0, "maximum": 24, "description": "add, amend: the item's hours, only when it has its own. hours: what the day bills." },
    "tags": { "type": "array", "items": { "type": "string" } },
    "clear": { "type": "array", "items": { "enum": ["hours", "refs", "tags"] }, "description": "amend, hours: fields to empty." },
    "draft": { "type": "boolean", "description": "add: a proposal (from suggest or a source) until a confirm event." },
    "source": { "type": "string", "pattern": "^\\S{1,200}$", "description": "add: a stable key for the thing in the system it came from (calendar:<event id>, notion:<page id>@<day>), so a source never logs it twice." },
    "by": { "enum": ["agent", "human", "suggest", "import"] }
  },
  "additionalProperties": false
}
`
