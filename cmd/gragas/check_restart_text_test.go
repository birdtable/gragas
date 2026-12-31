package main

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestCheckSaysARestartsTextWhole: check names the entry a restart gives by the
// start of its digest, or by fixed words where the text is no digest, and hides
// a login and a listed name in a restart's reason, on the screen and under
// --json, with a names list and with none.
//
// Risk: a part of a listed name or of a login in the history is said by check.
func TestCheckSaysARestartsTextWhole(t *testing.T) {
	t.Parallel()
	digest := "sha256:" + strings.Repeat("6", 64)
	for name, tc := range map[string]struct {
		restarts, reason string
		atBase           bool // the base ref's history begins again, not the branch's
		listed           bool // the row is of a names list alone
		want             string
	}{
		"a digest":            {restarts: digest, reason: "a reason", want: "names the entry sha256:666666666666, and"},
		"a listed name":       {restarts: "sha256:0123456789zorb\"quux", reason: "a reason", want: "names the entry (not a digest), and"},
		"a login":             {restarts: "https://ann:zq12pw@h.test", reason: "a reason", want: "names the entry (not a digest), and"},
		"no colon":            {restarts: "zorb\"quux", reason: "a reason", want: "names the entry (not a digest), and"},
		"a plain reason":      {restarts: digest, reason: "the book goes public", atBase: true, want: `(sha256:`},
		"a login as a reason": {restarts: digest, reason: "see someone:zq12pw@host.example/r", atBase: true, want: "see (not shown: it may hold a login)"},
		"a name in a reason":  {restarts: digest, reason: "for zorb\"quux now", atBase: true, listed: true, want: "for <name> now"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg, dir, run, commit := tablesProject(t)
			git := func(args ...string) { configtest.MustGit(t, dir, nil, args...) }
			commit()
			git("switch", "-q", "--create", "work")
			if code, said := run("rule", "new", "--concern", "base.general", "--statement", "Name it.", "--strength", "may", "--apply"); code != 0 {
				t.Fatalf("rule new: exit %d\n%s", code, said)
			}
			commitHead(t, dir)
			if tc.atBase {
				git("switch", "-q", "--create", "restarted", "base")
			}
			line := `{"decision":"go-public","engine":"v1.0.0","entity":"history:history.jsonl","format":3,"ids_lock":"sha256:` + strings.Repeat("8", 64) +
				`","kind":"restart","number":1,"plan":"sha256:` + strings.Repeat("9", 64) + `","reason":` + strconv.Quote(tc.reason) + `,"restarts":` + strconv.Quote(tc.restarts) +
				`,"tree":"sha256:` + strings.Repeat("7", 64) + `","when":"2026-02-01T00:00:00Z","who":"ada"}`
			writeIn(t, dir, "history.jsonl", line+"\n")
			if tc.atBase {
				commit()
				git("switch", "-q", "work")
			} else {
				commitHead(t, dir)
			}

			names := testenv.TempDir(t)
			writeIn(t, names, "names", "zorb\"quux\n")
			for _, list := range []string{"", filepath.Join(names, "names")} {
				if tc.listed && list == "" {
					continue
				}
				with := cfg
				with.NamesFile = list
				for _, args := range [][]string{{"check"}, {"--json", "check"}} {
					_, code, said := loadsOf(t, with, dir, args...)
					flat := strings.Join(strings.Fields(strings.ReplaceAll(strings.ReplaceAll(said, `\u003c`, "<"), `\u003e`, ">")), " ")
					if code == 0 || !strings.Contains(flat, tc.want) {
						t.Errorf("gragas %v, list %q: exit %d, want the finding with %q\n%s", args, list, code, tc.want, said)
					}
					absent := []string{"zq12pw", "ann:", "someone"}
					if list != "" {
						absent = append(absent, "zorb", "quux")
					}
					for _, part := range absent {
						if strings.Contains(flat, part) {
							t.Errorf("gragas %v, list %q says %q:\n%s", args, list, part, said)
						}
					}
				}
			}
		})
	}
}
