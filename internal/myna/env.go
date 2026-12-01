package myna

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Env is everything a command reads from the outside world, so tests can run commands
// in-process against a temp store, a pinned clock and their own working folder.
type Env struct {
	Getenv func(string) string
	Cwd    string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Home   string
	// Exec runs an external command (git, gh) in a folder and returns its stdout.
	Exec func(dir, name string, args ...string) (string, error)
}

func osEnv() *Env {
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	return &Env{Getenv: os.Getenv, Cwd: cwd, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Home: home, Exec: runCommand}
}

// Now is MYNA_NOW (RFC 3339) when set, so tests and replays get a fixed clock.
func (e *Env) Now() time.Time {
	if s := e.Getenv("MYNA_NOW"); s != "" {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t
		}
	}
	return time.Now()
}

// Today is MYNA_TODAY when set, else the local date of Now.
func (e *Env) Today() string {
	if s := e.Getenv("MYNA_TODAY"); s != "" {
		return s
	}
	return e.Now().Format("2006-01-02")
}

func (e *Env) expandHome(p string) string {
	if p == "~" {
		return e.Home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(e.Home, p[2:])
	}
	return p
}

// shown is a path as the user would type it: relative to the working folder, else with ~.
func (e *Env) shown(p string) string {
	if rel, err := filepath.Rel(e.Cwd, p); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	if e.Home != "" && strings.HasPrefix(p, e.Home+string(filepath.Separator)) {
		return "~" + p[len(e.Home):]
	}
	return p
}

func (e *Env) out(format string, args ...any) { fmt.Fprintf(e.Stdout, format+"\n", args...) }
func (e *Env) warn(format string, args ...any) {
	fmt.Fprintf(e.Stderr, "warning: "+format+"\n", args...)
}

// userError is a problem to report to the user, not a bug. fail panics with one and Main
// recovers it, which keeps the many early exits in the commands to one line each.
type userError string

func (u userError) Error() string { return string(u) }

func fail(format string, args ...any) { panic(userError(fmt.Sprintf(format, args...))) }
