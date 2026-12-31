package journeys

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// goVersion is the Go release in the version output, which moves with the
// toolchain and is put back as a word in the goldens.
var goVersion = regexp.MustCompile(`go1\.[0-9]+(\.[0-9]+)?`)

// TestTheGoldensHoldWhatAPersonReads: help, version, init and a mistyped
// command, as a pipe at 80, 60 and 40 columns (cli.look.8), each compared
// with its golden and never rewritten by the gate (cli.output.3,
// tests.generated.5). A golden is
// written only by go test -run TestTheGoldens -update, and a person reads
// the diff. Risk: a help or a report that changes shape unseen.
func TestTheGoldensHoldWhatAPersonReads(t *testing.T) {
	t.Parallel()
	repo := fixture(t)
	for _, cols := range []string{"80", "60", "40"} {
		for _, tc := range []struct {
			name string
			args []string
		}{
			{"help", []string{"--help"}},
			{"help-all", []string{"--help", "--all"}},
			{"version", []string{"version"}},
			{"init", []string{"init"}},
			{"mistyped", []string{"chek"}},
		} {
			t.Run(tc.name+"-"+cols, func(t *testing.T) {
				r := run(t, repo, map[string]string{"COLUMNS": cols}, tc.args...)
				got := "$ gragas " + strings.Join(tc.args, " ") + "\n--- stdout\n" + r.stdout + "--- stderr\n" + r.stderr
				uitest.Golden(t, tc.name+"-"+cols, scrub(got, ""))
			})
		}
	}
}

// TestJSONIsOneDocumentWithASchemaNumber: --json prints one JSON document
// on stdout and the rest on stderr, for a pass, a failure and a usage error
// alike, its fields held by a golden (cli.output.1, cli.errors.1). A result
// carries schema 2 since the rulebook moved to schema v2; version keeps its
// own number, contract. Risk: a
// script that parses stdout and finds two documents, or a banner.
func TestJSONIsOneDocumentWithASchemaNumber(t *testing.T) {
	t.Parallel()
	repo := fixture(t)
	for _, tc := range []struct {
		name     string
		args     []string
		code     int
		schema   float64
		contract string
	}{
		{"version", []string{"version", "--json"}, 0, 0, "3.3"},
		{"init", []string{"init", "--json"}, 4, 2, ""},
		{"mistyped", []string{"chek", "--json"}, 2, 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := run(t, repo, nil, tc.args...)
			if r.code != tc.code {
				t.Fatalf("exit %d, want %d\n%s%s", r.code, tc.code, r.stdout, r.stderr)
			}
			dec := json.NewDecoder(strings.NewReader(r.stdout))
			var doc map[string]any
			if err := dec.Decode(&doc); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, r.stdout)
			}
			if dec.More() {
				t.Fatalf("stdout holds more than one document:\n%s", r.stdout)
			}
			if tc.contract != "" {
				if doc["contract"] != tc.contract || doc["schema"] != nil {
					t.Errorf("contract = %v and schema = %v, want contract %q and no schema", doc["contract"], doc["schema"], tc.contract)
				}
			} else if n, ok := doc["schema"].(float64); !ok || n != tc.schema {
				t.Errorf("schema = %v, want the integer %v", doc["schema"], tc.schema)
			}
			uitest.Golden(t, "json-"+tc.name, scrub(r.stdout, ""))
		})
	}
}

// escape is an escape byte, which plain output never holds.
const escape = "\x1b"

// TestTheTerminalRows: what forces colour and what forbids it, against the
// real binary (cli.environment.1, .4, .6, .11, .13). CLICOLOR_FORCE paints a
// pipe; NO_COLOR, TERM=dumb, CI and --no-color each beat it, and plain output
// carries the same words. Risk: a pipe or a CI log full of escape codes.
func TestTheTerminalRows(t *testing.T) {
	t.Parallel()
	repo := fixture(t)
	forced := run(t, repo, map[string]string{"CLICOLOR_FORCE": "1"}, "check")
	if !strings.Contains(forced.stdout, escape) {
		t.Fatalf("CLICOLOR_FORCE drew no colour, so the rows below prove nothing:\n%q", forced.stdout)
	}
	plain := run(t, repo, nil, "check")
	if strings.Contains(plain.stdout+plain.stderr, escape) {
		t.Fatalf("a pipe got escape codes:\n%q", plain.stdout)
	}
	for _, tc := range []struct {
		name string
		env  map[string]string
		args []string
	}{
		{"NO_COLOR beats CLICOLOR_FORCE", map[string]string{"CLICOLOR_FORCE": "1", "NO_COLOR": "1"}, nil},
		{"TERM=dumb beats CLICOLOR_FORCE", map[string]string{"CLICOLOR_FORCE": "1", "TERM": "dumb"}, nil},
		{"CI beats CLICOLOR_FORCE", map[string]string{"CLICOLOR_FORCE": "1", "CI": "true"}, nil},
		{"--no-color beats CLICOLOR_FORCE", map[string]string{"CLICOLOR_FORCE": "1"}, []string{"--no-color"}},
		{"help under NO_COLOR", map[string]string{"CLICOLOR_FORCE": "1", "NO_COLOR": "1"}, []string{"--help"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"check"}, tc.args...)
			if len(tc.args) > 0 && tc.args[0] == "--help" {
				args = []string{"--help"}
			}
			r := run(t, repo, tc.env, args...)
			if strings.Contains(r.stdout+r.stderr, escape) {
				t.Errorf("escape codes in plain output:\n%q", r.stdout)
			}
			if args[0] == "check" && r.stdout != plain.stdout {
				t.Errorf("plain output differs from a pipe's:\n got %q\nwant %q", r.stdout, plain.stdout)
			}
		})
	}
}

// paintSequence is one colour sequence of a painted screen.
var paintSequence = regexp.MustCompile("\x1b\\[[0-9;]*m")

// TestAForcedColourPipeKeepsALineToTypeWhole: the built binary, its stdout a
// pipe with colour forced, ends a cut query on the command for the next rows,
// longer than 80 columns, as one line. Risk: a pipe drawn to a width taken for
// a terminal, so half a command is copied or read by a script.
func TestAForcedColourPipeKeepsALineToTypeWhole(t *testing.T) {
	t.Parallel()
	dir, env := queryBook(t), ruleEnv(t)
	env["CLICOLOR_FORCE"] = "1"
	const sql = "SELECT rule_id, statement, strength, status FROM rules WHERE rule_id >= rule_id ORDER BY rule_id"
	want := "gragas query '" + sql + "' --size-guard 1 --offset 1"
	r := queryRun(t, dir, env, "", sql, "--size-guard", "1")
	if r.code != 0 || !strings.Contains(r.stdout, escape) {
		t.Fatalf("exit %d, want 0 and a painted pipe:\n%q\n%s", r.code, r.stdout, r.stderr)
	}
	for line := range strings.Lines(paintSequence.ReplaceAllString(r.stdout, "")) {
		if strings.TrimSpace(line) == want {
			return
		}
	}
	t.Errorf("no line holds the whole line to type %q:\n%q", want, r.stdout)
}

// TestHelpIsDrawnAsTheNamedSettingsFileSays: the real binary,
// its stdout a pipe, asked for help in each of the four forms with --config
// naming a settings file. A file that says colour: always paints the help
// into the pipe, as it paints every other screen; one that says never, like
// no file at all, leaves it plain, with the same words. Never on a terminal
// is held in process (internal/cli/root, TestHelpTakesTheLookFromTheFileConfigNames):
// a pipe is plain already. Risk: a help drawn by the defaults under a file
// that says otherwise, so a pipe a person asked colour of gets none.
// Planted failure: main reads no settings file off a line with the help flag.
func TestHelpIsDrawnAsTheNamedSettingsFileSays(t *testing.T) {
	t.Parallel()
	repo := fixture(t)
	always, _ := settingsFile(t, `{"version": 1, "colour": "always"}`)
	never, _ := settingsFile(t, `{"version": 1, "colour": "never"}`)
	for _, form := range [][]string{{"--help"}, {"-h"}, {"help"}, {"version", "--help"}} {
		t.Run(strings.Join(form, " "), func(t *testing.T) {
			t.Parallel()
			plain := run(t, repo, nil, form...)
			if plain.code != 0 || plain.stdout == "" || strings.Contains(plain.stdout+plain.stderr, escape) {
				t.Fatalf("with no file: exit %d, and a pipe that is empty or holds escape codes:\n%q", plain.code, plain.stdout)
			}
			painted := run(t, repo, nil, append([]string{"--config", always}, form...)...)
			if painted.code != 0 || !strings.Contains(painted.stdout, escape) {
				t.Errorf("a file that says always: exit %d, and no colour in the pipe:\n%q\n%s", painted.code, painted.stdout, painted.stderr)
			}
			if r := run(t, repo, nil, append([]string{"--config", never}, form...)...); r.code != 0 || r.stdout != plain.stdout {
				t.Errorf("a file that says never: exit %d, and not the plain help:\n got %q\nwant %q\n%s", r.code, r.stdout, plain.stdout, r.stderr)
			}
		})
	}
}

// TestPlainAndAccessibleSayTheSame: --plain and --accessible change how a
// thing is asked or drawn, never what is said (cli.environment.7, .11;
// cli.config.6's test of each switch at its non-default).
func TestPlainAndAccessibleSayTheSame(t *testing.T) {
	t.Parallel()
	repo, env := gateRepo(t)
	want := run(t, repo, env, "check").stdout
	symbol := regexp.MustCompile(`(?m)^  [*!#/&%<>] `)
	for _, flag := range []string{"--plain", "--accessible"} {
		r := run(t, repo, env, "check", flag)
		got := r.stdout
		if flag == "--accessible" {
			got = symbol.ReplaceAllString(got, "  ") // the symbol is the decoration the accessible form adds
		}
		if r.code != 0 || got != want {
			t.Errorf("check %s: exit %d, said\n%s\nwant\n%s", flag, r.code, r.stdout, want)
		}
	}
}
