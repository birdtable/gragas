package audit_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnExceptionIsJudgedByWhatItReaches: a weaker exception is a finding
// where it reaches a tracked file, is carried where it reaches none, and is
// not judged where what it reaches is not known. Risk: a rule turned off for
// some paths read as held.
func TestAnExceptionIsJudgedByWhatItReaches(t *testing.T) {
	t.Parallel()
	off, yes := false, true
	files := func(g ...string) plugin.Except { return plugin.Except{Files: g, On: &off} }
	whole := audit.TrackedFiles{Known: true, Paths: []string{"a.go", "gen/b.go", "pkg/c.go"}}
	sub := audit.TrackedFiles{Known: true, Paths: []string{"a.go"}, Submodules: []string{"vendor/x"}}
	paren := audit.TrackedFiles{Known: true, Paths: []string{"a(1).go"}}
	for _, c := range []struct {
		name    string
		dir     string
		tracked audit.TrackedFiles
		except  []plugin.Except
		// found, unjudged and unmatched are a part of the one line of each, ""
		// for none
		found, unjudged, unmatched string
	}{
		{"reaching a file", "", whole, []plugin.Except{files("gen/**")}, "k for gen/** is weaker", "", ""},
		{"reaching none", "", whole, []plugin.Except{files("nowhere/**")}, "", "", "matches no tracked file today"},
		{"outside nothing is everywhere", "", whole, []plugin.Except{{Outside: []string{"nowhere/**"}, On: &off}}, "k outside nowhere/** is weaker", "", ""},
		{"outside all of it", "", whole, []plugin.Except{{Outside: []string{"**"}, On: &off}}, "", "", "matches no tracked file today"},
		{"from the config's folder", "pkg", whole, []plugin.Except{files("c.go")}, "k for c.go is weaker", "", ""},
		{"not from the root", "pkg", whole, []plugin.Except{files("gen/**")}, "", "", "matches no tracked file today"},
		{"no list", "", audit.TrackedFiles{}, []plugin.Except{files("gen/**")}, "", "the list of tracked files is not held", ""},
		{"a repository of nothing", "", audit.TrackedFiles{Known: true}, []plugin.Except{files("gen/**")}, "", "", "matches no tracked file today"},
		{"into a submodule", "", sub, []plugin.Except{files("vendor/**")}, "", "submodule vendor/x", ""},
		{"into it by stars", "", sub, []plugin.Except{files("**/*.go.in")}, "", "submodule vendor/x", ""},
		{"beside a submodule", "", sub, []plugin.Except{files("gen/**")}, "", "", "matches no tracked file today"},
		{"outside that leaves one out", "", sub, []plugin.Except{{Outside: []string{"a.go"}, On: &off}}, "", "submodule vendor/x", ""},
		{"read in part", "", whole, []plugin.Except{{Partial: &yes}}, "", "was not read whole", ""},
		{"the second of two on a path", "", whole, []plugin.Except{{Files: []string{"a.go"}, On: &yes}, files("a.go")}, "k for a.go is weaker", "", ""},
		{"a choice by @", "", whole, []plugin.Except{files("@(a|b).go")}, "", "the glob @(a|b).go is none the engine reads", ""},
		{"a choice by +", "", whole, []plugin.Except{files("+(a).go")}, "", "is none the engine reads", ""},
		{"a choice by ?", "", whole, []plugin.Except{files("a?(b).go")}, "", "is none the engine reads", ""},
		{"a choice by !", "", whole, []plugin.Except{{Outside: []string{"!(gen)/**"}, On: &off}}, "", "is none the engine reads", ""},
		{"a choice by *", "", whole, []plugin.Except{files("gen/*(b).go")}, "", "is none the engine reads", ""},
		{"a name with a parenthesis", "", paren, []plugin.Except{files("a(1).go")}, "k for a(1).go is weaker", "", ""},
		{"files and outside of one glob", "", audit.TrackedFiles{Known: true, Paths: []string{"a.go"}}, []plugin.Except{files("a.go"), {Outside: []string{"a.go"}, On: &off}}, "k for a.go is weaker", "", "k outside a.go is weaker"},
		{"two of different globs", "", whole, []plugin.Except{files("nowhere/**"), files("gen/**")}, "k for gen/** is weaker", "", "matches no tracked file today"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			check := func(bindings ...audit.Binding) audit.Result {
				return audit.Check(t.Context(), audit.Input{
					Repo: fstest.MapFS{"t.yml": {Data: []byte("x")}}, Dir: c.dir,
					Sources:  []audit.Source{{Tool: "t", Kind: audit.KindEntries, Files: []string{"t.yml"}}},
					Bindings: bindings,
					Entries: func(string) (audit.EntriesCall, string, string) {
						return func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
							return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true, Except: c.except}, {Key: "l", On: true, Except: c.except}}}, nil
						}, "1.0.0", ""
					},
					Against: func(_ audit.Binding, e plugin.Entry) (string, string) {
						if !e.On {
							return "is weaker: off", ""
						}
						return "", ""
					},
					Tracked: c.tracked,
				})
			}
			first := audit.Binding{Rule: "go.a.1", Tool: "t", Key: "k"}
			second := audit.Binding{Rule: "go.a.2", Tool: "t", Key: "l"}
			res, alone, both := check(first), check(second), check(first, second)
			// the second rule of both is answered from what the first asked
			// two rules off for the same paths are one finding
			want := slices.Concat(res.Findings, alone.Findings)
			if len(want) == 2 {
				where := strings.TrimSuffix(strings.TrimPrefix(want[0].Missing, "k "), " is weaker: off")
				want = want[:1]
				want[0].Key, want[0].Missing = "", "2 rules are off "+where+": go.a.1, go.a.2"
			}
			if !slices.Equal(both.Findings, want) ||
				!slices.Equal(both.Unjudged, slices.Concat(res.Unjudged, alone.Unjudged)) ||
				!slices.Equal(both.Unmatched, slices.Concat(res.Unmatched, alone.Unmatched)) {
				t.Errorf("two rules in one check = %+v, want what each says alone: %+v, %+v", both, res, alone)
			}
			for what, x := range map[string]struct {
				got  []audit.Finding
				want string
			}{"findings": {res.Findings, c.found}, "unjudged": {res.Unjudged, c.unjudged}, "unmatched": {res.Unmatched, c.unmatched}} {
				switch {
				case x.want == "" && len(x.got) > 0, x.want != "" && len(x.got) != 1:
					t.Errorf("%s = %v, want %q", what, x.got, x.want)
				case x.want != "" && !strings.Contains(x.got[0].Missing, x.want):
					t.Errorf("%s = %q, want %q", what, x.got[0].Missing, x.want)
				}
			}
		})
	}
}

// TestAKeyHeldTwiceWithNoWaiverHasNoWord: a weaker entry before one that
// holds leaves the key with no word, and the line says why.
//
// Risk: the run ends done over a key that two entries set differently.
func TestAKeyHeldTwiceWithNoWaiverHasNoWord(t *testing.T) {
	t.Parallel()
	warn, loud := plugin.Severity("warn"), plugin.Severity("error")
	entries := []plugin.Entry{{Key: "k", On: true, Severity: &warn}, {Key: "k", On: true, Severity: &loud}}
	res := audit.Check(t.Context(), audit.Input{
		Repo:     fstest.MapFS{"t.yml": {Data: []byte("x")}},
		Sources:  []audit.Source{{Tool: "t", Kind: audit.KindEntries, Files: []string{"t.yml"}}},
		Bindings: []audit.Binding{{Rule: "go.a.1", Tool: "t", Key: "k"}},
		Entries: func(string) (audit.EntriesCall, string, string) {
			return func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: entries}, nil
			}, "1.0.0", ""
		},
		Against: func(_ audit.Binding, e plugin.Entry) (string, string) {
			if *e.Severity == warn {
				return "is weaker", ""
			}
			return "", ""
		},
		Tracked: audit.TrackedFiles{Known: true, Paths: []string{"a.go"}},
		Exempt:  func(string, string) (string, bool) { return "", false },
	})
	const says = "k has entries that differ in their setting"
	if len(res.Unjudged) != 1 || res.Unjudged[0].Missing != says || len(res.Findings) != 0 || len(res.Exempt) != 0 {
		t.Fatalf("unjudged = %v, findings = %v, exempt = %v; want one with no word: %s", res.Unjudged, res.Findings, res.Exempt, says)
	}
}

// TestAnExemptRowAndAKeyHeldTwiceAreSaidAsTheRestIs: a waived exception is a
// row. Of two entries of one key, an off or weaker last one stays a finding;
// an off or weaker earlier one before one that holds leaves no word.
//
// Risk: the last entry's setting is taken as the key's, so an off one before an
// on one reads as held. Planted: the earlier entries not looked at.
func TestAnExemptRowAndAKeyHeldTwiceAreSaidAsTheRestIs(t *testing.T) {
	t.Parallel()
	off := false
	warn, loud := plugin.Severity("warn"), plugin.Severity("error")
	quiet := plugin.Entry{Key: "k", On: true, Severity: &warn}
	out := plugin.Entry{Key: "k"}
	set := plugin.Entry{Key: "k", On: true, Severity: &loud, Except: []plugin.Except{{Files: []string{"a.go"}, On: &off}}}
	// all is waived, so each is an exempt row: the exception's, and the key's own
	for name, c := range map[string]struct {
		entries        []plugin.Entry
		unjudged, rows int
	}{
		"weaker then held": {[]plugin.Entry{quiet, set}, 0, 2},
		"held then weaker": {[]plugin.Entry{set, quiet}, 0, 2},
		"off then held":    {[]plugin.Entry{out, set}, 0, 2},
		"held then off":    {[]plugin.Entry{set, out}, 0, 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			res := audit.Check(t.Context(), audit.Input{
				Repo:     fstest.MapFS{"t.yml": {Data: []byte("x")}},
				Sources:  []audit.Source{{Tool: "t", Kind: audit.KindEntries, Files: []string{"t.yml"}}},
				Bindings: []audit.Binding{{Rule: "go.a.1", Tool: "t", Key: "k"}},
				Entries: func(string) (audit.EntriesCall, string, string) {
					return func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
						return plugin.EntriesResponse{Entries: c.entries}, nil
					}, "1.0.0", ""
				},
				Against: func(_ audit.Binding, e plugin.Entry) (string, string) {
					if !e.On || *e.Severity == warn {
						return "is weaker", ""
					}
					return "", ""
				},
				Tracked: audit.TrackedFiles{Known: true, Paths: []string{"a.go"}},
				Exempt:  func(string, string) (string, bool) { return "2027-01-01", true },
			})
			if len(res.Unjudged) != c.unjudged || len(res.Exempt) != c.rows || len(res.Findings) != 0 {
				t.Fatalf("unjudged = %v, exempt = %v, findings = %v; want %d with no word and %d waived",
					res.Unjudged, res.Exempt, res.Findings, c.unjudged, c.rows)
			}
		})
	}
}
