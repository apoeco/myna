package myna

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// The store (SPEC.md section 1): one folder per client, each with client.conf and an events
// folder holding one folder per machine. A machine only ever appends to its own folder, so
// syncing the store between machines never makes two writers touch one file.

type Client struct {
	Slug     string
	Dir      string
	ConfPath string
	Conf     *Conf
	Problems []string
}

// storeRoot is $MYNA_HOME, else ~/myna.
func (e *Env) storeRoot() string {
	root := e.Getenv("MYNA_HOME")
	if root == "" {
		root = "~/myna"
	}
	p, _ := filepath.Abs(e.expandHome(root))
	return p
}

func clientSlugs(root string) []string {
	entries, _ := os.ReadDir(root)
	var out []string
	for _, d := range entries {
		if d.IsDir() && fileExists(filepath.Join(root, d.Name(), "client.conf")) {
			out = append(out, d.Name())
		}
	}
	sort.Strings(out)
	return out
}

func loadClient(root, slug string) *Client {
	dir := filepath.Join(root, slug)
	confPath := filepath.Join(dir, "client.conf")
	text, err := os.ReadFile(confPath)
	if err != nil {
		others := strings.Join(clientSlugs(root), ", ")
		if others == "" {
			others = "none yet, create one with: myna init <slug>"
		}
		fail("no client %q in %s (clients: %s)", slug, root, others)
	}
	conf, problems := parseConf(string(text), confPath)
	if conf.vals["name"] == "" {
		conf.vals["name"] = slug
	}
	return &Client{Slug: slug, Dir: dir, ConfPath: confPath, Conf: conf, Problems: problems}
}

func (c *Client) eventsDir() string { return filepath.Join(c.Dir, "events") }

var machineRe = regexp.MustCompile(`[^a-z0-9]+`)

func machineSlug(s string) string {
	s = strings.TrimSuffix(strings.ToLower(s), ".local")
	return strings.Trim(machineRe.ReplaceAllString(s, "-"), "-")
}

// machine is this computer's folder name in every client's events folder: $MYNA_MACHINE, else
// a name made from the hostname once and kept in ~/.config/myna/machine, so a hostname that
// changes later (macOS does this on some networks) doesn't start a second folder.
func (e *Env) machine() string {
	if m := e.Getenv("MYNA_MACHINE"); m != "" {
		return machineSlug(m)
	}
	path := filepath.Join(e.Home, ".config", "myna", "machine")
	if b, err := os.ReadFile(path); err == nil && machineSlug(string(b)) != "" {
		return machineSlug(string(b))
	}
	m := machineSlug(e.hostName())
	if m == "" {
		m = "machine-" + newID()[:4]
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte(m+"\n"), 0o644)
	return m
}

// readEvents reads every event of a client, from every machine, in file order. Bad lines are
// returned as problems with their place, and skipped.
func readEvents(c *Client) ([]Event, []string) {
	var events []Event
	var problems []string
	machines, _ := os.ReadDir(c.eventsDir())
	for _, m := range machines {
		if !m.IsDir() || strings.HasPrefix(m.Name(), ".") {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(c.eventsDir(), m.Name(), "*.jsonl"))
		sort.Strings(files)
		for _, f := range files {
			evs, probs := readEventFile(f, m.Name())
			events = append(events, evs...)
			problems = append(problems, probs...)
		}
	}
	return events, problems
}

func readEventFile(path, machine string) ([]Event, []string) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, []string{fmt.Sprintf("%s: %v", path, err)}
	}
	defer fh.Close()
	var events []Event
	var problems []string
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		where := fmt.Sprintf("%s:%d", path, n)
		ev, err := decodeEvent([]byte(line))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", where, err))
			continue
		}
		ev.machine, ev.where = machine, where
		events = append(events, ev)
	}
	return events, problems
}

// appendEvents writes events to this machine's file for the month each was written in. Each
// event is one write of one line to a file opened for appending, so two agents logging at the
// same moment on one machine can't interleave halves of lines.
func (e *Env) appendEvents(c *Client, events []Event) string {
	dir := filepath.Join(c.eventsDir(), e.machine())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail("can't create %s: %v", dir, err)
	}
	var last string
	for _, ev := range events {
		path := filepath.Join(dir, ev.At[:7]+".jsonl")
		fh, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			fail("can't write %s: %v", path, err)
		}
		_, err = fh.Write(encodeEvent(ev))
		fh.Close()
		if err != nil {
			fail("can't write %s: %v", path, err)
		}
		last = path
	}
	return last
}

var ipLike = regexp.MustCompile(`^[0-9.:-]+$`)

// hostName is the computer's own name. On macOS the hostname often comes from the network
// (192.168.2.3, or a router's name), so the LocalHostName set in Sharing settings comes first.
func (e *Env) hostName() string {
	if runtime.GOOS == "darwin" {
		if out, err := e.Exec("", "scutil", "--get", "LocalHostName"); err == nil && strings.TrimSpace(out) != "" {
			return strings.TrimSpace(out)
		}
	}
	host, _ := os.Hostname()
	if ipLike.MatchString(host) {
		return ""
	}
	return host
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

var reCache sync.Map

func mustRe(s string) *regexp.Regexp {
	if r, ok := reCache.Load(s); ok {
		return r.(*regexp.Regexp)
	}
	r := regexp.MustCompile(s)
	reCache.Store(s, r)
	return r
}
