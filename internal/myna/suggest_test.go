package myna

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func suggestConf(t *testing.T) *Conf {
	c, probs := parseConf("name = Acme\ntracker = linear\nlinear-workspace = acme\nticket-keys = ABC\ngithub-org = acme-co\nrepo web = storefront\n", "client.conf")
	if len(probs) > 0 {
		t.Fatal(probs)
	}
	return c
}

func TestDraftTextFromPRTitles(t *testing.T) {
	c := suggestConf(t)
	for _, tc := range [][3]string{
		{"merged", "fix(ABC-123): Include shipping in order totals", "merged include shipping in order totals"},
		{"reviewed", "fix: ABC-124 guard checkout session expiry", "reviewed guard checkout session expiry"},
		{"built", "fix: (ABC-1,ABC-2) responsive cart layout", "built responsive cart layout"},
		{"reviewed", "fix(ui): align currency symbol on invoice rows (OPS-15)", "reviewed align currency symbol on invoice rows"},
		{"reviewed", "chore: bump dependencies (OPS-21, OPS-22, OPS-23)", "reviewed bump dependencies"},
		{"merged", "feat(csv): export refund rows (ABC-130)", "merged export refund rows"},
	} {
		if got := draftText(tc[0], tc[1], c); got != tc[2] {
			t.Errorf("draftText(%q, %q) = %q, want %q", tc[0], tc[1], got, tc[2])
		}
	}
}

// suggestLog is the test log as events: ids i1..i3 so amends can name them.
func suggestLog() *Log {
	at := time.Date(2026, 11, 24, 18, 0, 0, 0, time.UTC)
	add := func(id, project, text string, refs ...string) Event {
		return Event{ID: id, At: formatAt(at), Op: "add", Day: "2026-11-24", Project: project, Text: text, Refs: refs, at: at}
	}
	return fold([]Event{
		add("i1", "Checkout", "built CSV export", "ABC-130", "web#51"),
		add("i2", "Checkout", "built the totals fix", "ABC-140"),
		add("i3", "Code review", "reviewed the picker fix", "ABC-118", "web#49"),
		{ID: "h1", At: formatAt(at), Op: "hours", Day: "2026-11-24", Hours: ptr(8.0), at: at},
	})
}

func fakePR(n int, title, closedAt string) map[string]any {
	return map[string]any{"number": n, "title": title, "closedAt": closedAt,
		"repository": map[string]string{"name": "storefront", "nameWithOwner": "acme-co/storefront"}, "author": map[string]string{"login": "sam"}}
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

// fakeGH answers gh like GitHub would for the test data; git runs for real.
func fakeGH(login string) func(dir, name string, args ...string) (string, error) {
	return func(dir, name string, args ...string) (string, error) {
		if name != "gh" {
			return runCommand(dir, name, args...)
		}
		joined := strings.Join(args, " ")
		switch {
		case login == "":
			return "", errors.New("exec: \"gh\": executable file not found in $PATH")
		case joined == "api user -q .login":
			return login + "\n", nil
		case strings.HasPrefix(joined, "search prs --author=@me") && strings.Contains(joined, "--merged"):
			return toJSON([]any{
				fakePR(51, "feat(ABC-130): CSV export", "2026-11-24T12:00:00Z"),
				fakePR(52, "fix(ABC-140): totals include shipping", "2026-11-24T12:00:00Z"),
				fakePR(53, "chore: bump deps", "2026-11-25T12:00:00Z"),
			}), nil
		case strings.HasPrefix(joined, "search prs --author=@me") && strings.Contains(joined, "--state=open"):
			pr := fakePR(70, "feat(ABC-160): export retries", "")
			pr["createdAt"] = "2026-11-25T10:00:00Z"
			return toJSON([]any{pr}), nil
		case strings.HasPrefix(joined, "search prs --reviewed-by=@me"):
			return toJSON([]any{fakePR(49, "fix: ABC-118 picker", ""), fakePR(60, "feat: ABC-150 search", "")}), nil
		case strings.Contains(joined, "pulls/49/reviews"):
			return "2026-11-24T12:00:00Z\n", nil
		case strings.Contains(joined, "pulls/60/reviews"):
			return "2026-11-25T12:00:00Z\n", nil
		}
		return "", errors.New("unexpected gh call: " + joined)
	}
}

func repoWithCommits(t *testing.T, commits [][2]string) string {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(dir, "shop-repo")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(env []string, args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git(nil, "init", "-q")
	git(nil, "config", "user.email", "dev@acme.com")
	git(nil, "config", "user.name", "Dev")
	for _, c := range commits {
		if err := os.WriteFile(filepath.Join(dir, "f"), []byte(c[1]), 0o644); err != nil {
			t.Fatal(err)
		}
		git(nil, "add", ".")
		date := c[0] + "T12:00:00"
		git([]string{"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date}, "commit", "-qm", c[1])
	}
	return dir
}

func suggestEnv(exec func(dir, name string, args ...string) (string, error)) *Env {
	return &Env{Getenv: func(string) string { return "" }, Cwd: os.TempDir(), Exec: exec}
}

func TestSuggestCoversMergesReviewsOpenPRsAndCommitDays(t *testing.T) {
	c := suggestConf(t)
	repo := repoWithCommits(t, [][2]string{{"2026-11-24", "ABC-130 export"}, {"2026-11-24", "ABC-777 side quest"}, {"2026-11-26", "more work"}})
	e := suggestEnv(fakeGH("me"))
	r := [2]string{"2026-11-16", "2026-11-30"}
	res := e.suggest(suggestLog(), &Client{Slug: "acme", Conf: c}, r, []string{repo}, "")
	by := func(pattern string) []Suggestion {
		re := regexp.MustCompile(pattern)
		var out []Suggestion
		for _, s := range res.Suggestions {
			if re.MatchString(s.Note) {
				out = append(out, s)
			}
		}
		return out
	}
	one := func(pattern string) Suggestion {
		t.Helper()
		hits := by(pattern)
		if len(hits) != 1 {
			t.Fatalf("%d suggestions match %q in %+v", len(hits), pattern, res.Suggestions)
		}
		return hits[0]
	}
	eq := func(got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	// #51 merged and its item says built: amend it.
	eq(commandFor(one(`web#51 merged that day`)), `myna amend web#51 "merged CSV export" -d 2026-11-24`)
	// #52 merged; the same ticket's item has no PR: amend that item by id and add the ref.
	eq(commandFor(one(`web#52 merged that day; item i2 is the same ticket`)), `myna amend i2 "merged the totals fix" web#52 -d 2026-11-24`)
	// #53 merged with nothing logged that day: add, project unknown.
	eq(commandFor(one(`merged web#53`)), `myna add "merged bump deps" web#53 -p "<the ticket's project>" -d 2026-11-25`)
	// Review #49 is logged; #60 isn't, and goes to the review fallback.
	if n := len(by(`reviewed web#49`)); n != 0 {
		t.Errorf("review of #49 is logged, but got %d suggestions", n)
	}
	eq(commandFor(one(`reviewed web#60`)), `myna add "reviewed search" ABC-150 web#60 -p "Code review" -d 2026-11-25`)
	// Open #70 never logged.
	if cmd := commandFor(one(`open web#70`)); !regexp.MustCompile(`add "built export retries" ABC-160 web#70 .* -d 2026-11-25$`).MatchString(cmd) {
		t.Errorf("open PR command: %s", cmd)
	}
	// git: ABC-777 in a commit that day, and a commit day with nothing logged.
	eq(one(`commits mention ABC-777`).Date, "2026-11-24")
	if n := one(`nothing is logged that day`).Note; !strings.Contains(n, "commits in shop-repo (1)") {
		t.Errorf("commit-day note: %s", n)
	}
	if got := e.formatSuggestions(res, r, c, []string{repo}); !strings.HasPrefix(got, "Suggestions for Acme") || !strings.Contains(got, "1 git repo under") {
		t.Errorf("formatSuggestions:\n%s", got)
	}
}

func TestSuggestReportsMissingGhInsteadOfFailing(t *testing.T) {
	c := suggestConf(t)
	e := suggestEnv(fakeGH(""))
	res := e.suggest(fold(nil), &Client{Slug: "acme", Conf: c}, [2]string{"2026-11-16", "2026-11-30"}, nil, "")
	if len(res.Suggestions) != 1 || !strings.HasPrefix(res.Suggestions[0].Note, "gh is not installed") {
		t.Fatalf("suggestions: %+v", res.Suggestions)
	}
}

func TestSuggestRetriesGitHubServerErrors(t *testing.T) {
	c := suggestConf(t)
	slept := 0
	old := ghSleep
	ghSleep = func(time.Duration) { slept++ }
	defer func() { ghSleep = old }()
	e := suggestEnv(func(dir, name string, args ...string) (string, error) {
		if name == "gh" && args[0] == "api" {
			return "me\n", nil
		}
		if name == "gh" {
			return "", errors.New("HTTP 502: Bad Gateway body: <html>")
		}
		return runCommand(dir, name, args...)
	})
	res := e.suggest(fold(nil), &Client{Slug: "acme", Conf: c}, [2]string{"2026-11-16", "2026-11-30"}, nil, "")
	if slept != 2 || len(res.Suggestions) != 1 || res.Suggestions[0].Note != "GitHub search failed (HTTP 502: Bad Gateway), so GitHub was skipped; try again in a minute" {
		t.Fatalf("slept %d, suggestions %+v", slept, res.Suggestions)
	}
}
