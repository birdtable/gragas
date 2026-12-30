package proof_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// boundLine is a land of one change, so many lands past the last full run.
func boundLine(since int) string {
	return fmt.Sprintf(`{"item":"train","members":["a"],"tree":%q,"since_full":%d}`, madeOf(), since)
}

func citedLine(id, tree, result, host string) string {
	more := ""
	if host == "hosted" {
		more = `,"workflow":"ci","run":7,"attempt":1,"job":"9"`
	}
	return fmt.Sprintf(`{"item":"cited","id":%q,"tree":%q,"result":%q,"host":%q%s}`, id, tree, result, host, more)
}

func buildLine(dir, digest string) string {
	return fmt.Sprintf(`{"item":"build","dir":%q,"digest":"sha256:%s"}`, dir, strings.Repeat(digest, 64))
}

func artifactLine(name, more string) string {
	return fmt.Sprintf(`{"item":"artifact","name":%q,"digest":"sha256:%s"%s}`, name, strings.Repeat("a", 64), more)
}

func stampOf(tree string) string { return `,"tree":"` + tree + `","toolchain":"go1.27.5"` }

// goodProven is one good side of each judge of what proves a land, a release and a build.
func goodProven() []landSide {
	return []landSide{
		{judge: "proof-bound", kind: "land", good: []string{boundLine(3)}},
		{judge: "tag-cites-run", kind: "release", good: []string{
			tagLine(), citedLine("r-1", madeOf(), "pass", "hosted"), citedLine("r-0", madeAt(), "fail", "local"),
		}},
		{judge: "tag-not-local", kind: "release", good: []string{
			tagLine(), citedLine("r-1", madeOf(), "pass", "hosted"), citedLine("r-0", madeAt(), "fail", "local"),
		}},
		{judge: "offline-build", kind: "land", network: "blocked", good: []string{
			checkLine("build", "land", "pass", 3, ""), checkLine("menu", "land", "skipped", 0, ""),
		}},
		{judge: "same-bytes", kind: "release", good: []string{buildLine("one", "a"), buildLine("two", "a")}},
		{judge: "stamped-build", kind: "gate", good: []string{artifactLine("acme", stampOf(madeOf())), artifactLine("page", stampOf(madeOf()))}},
	}
}

func network(is string) func(*landSide) { return func(s *landSide) { s.network = is } }

// TestAJudgeOfAProofIsHeldToEachRow changes a good side of each judge at one place each.
//
// Risk: a tag that stands on no run, on another tree's or on a builder's own, or a build nobody can tell apart from an
// older one.
func TestAJudgeOfAProofIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	gone := "a needed item is missing"
	passing := citedLine("r-1", madeOf(), "pass", "hosted")
	holdRows(t, map[string]landRow{
		"three lands past":     {"proof-bound", set(0, boundLine(0)), isFine, ""},
		"four lands past":      {"proof-bound", set(0, boundLine(4)), isFinding, "more than 3 lands"},
		"a count not said":     {"proof-bound", set(0, trainLine(`"a"`)), isFinding, "does not say how many"},
		"a land with no train": {"proof-bound", only(filler3), isFinding, "does not say how many"},

		"no run cited":         {"tag-cites-run", only(tagLine()), isFinding, "cites no run"},
		"another run only":     {"tag-cites-run", drop(1), isFinding, "cites no run"},
		"a run of other bytes": {"tag-cites-run", set(1, citedLine("r-1", madeAt(), "pass", "hosted")), isFinding, "another tree"},
		"a run that failed":    {"tag-cites-run", set(1, citedLine("r-1", madeOf(), "fail", "hosted")), isFinding, "did not pass"},
		"a run cut off":        {"tag-cites-run", set(1, citedLine("r-1", madeOf(), "cancelled", "hosted")), isFinding, "did not pass"},
		"one id of two runs":   {"tag-cites-run", add(citedLine("r-1", madeOf(), "fail", "hosted")), isFinding, "did not pass"},
		"a local one passed":   {"tag-cites-run", set(1, citedLine("r-1", madeOf(), "pass", "local")), isFine, ""},
		"a run and no tag":     {"tag-cites-run", only(passing), isUnchecked, gone},

		"a builder's own run":    {"tag-not-local", set(1, citedLine("r-1", madeOf(), "pass", "local")), isFinding, "own machine"},
		"one id hosted and not":  {"tag-not-local", add(citedLine("r-1", madeOf(), "pass", "local")), isFinding, "own machine"},
		"a hosted one failed":    {"tag-not-local", set(1, citedLine("r-1", madeAt(), "fail", "hosted")), isFine, ""},
		"no run to look at":      {"tag-not-local", drop(1), isUnchecked, "cites no run"},
		"a hosted run, no tag":   {"tag-not-local", only(passing), isUnchecked, gone},
		"an open network":        {"offline-build", network("open"), isFinding, "network was not blocked"},
		"a network not named":    {"offline-build", network(""), isFinding, "network was not blocked"},
		"a build fails offline":  {"offline-build", set(0, checkLine("build", "land", "fail", 3, "")), isFinding, "with the network blocked"},
		"a build cut offline":    {"offline-build", add(checkLine("types", "land", "cancelled", 3, "")), isFinding, "with the network blocked"},
		"each skipped offline":   {"offline-build", drop(0), isUnchecked, "no check passed"},
		"nothing run offline":    {"offline-build", only(filler3), isUnchecked, gone},
		"no build":               {"same-bytes", only(filler3), isFinding, "two directories"},
		"one build":              {"same-bytes", drop(1), isFinding, "two directories"},
		"one directory":          {"same-bytes", set(1, buildLine("one", "a")), isFinding, "two directories"},
		"other bytes":            {"same-bytes", set(1, buildLine("two", "b")), isFinding, "other bytes"},
		"other bytes of a third": {"same-bytes", add(buildLine("three", "b")), isFinding, "other bytes"},

		"no build shown":        {"stamped-build", only(filler3), isFinding, "no built artifact"},
		"no stamp":              {"stamped-build", set(0, artifactLine("acme", "")), isFinding, "names no tree"},
		"no tree":               {"stamped-build", set(1, artifactLine("page", `,"toolchain":"go1.27.5"`)), isFinding, "names no tree"},
		"no toolchain":          {"stamped-build", set(0, artifactLine("acme", `,"tree":"`+madeOf()+`"`)), isFinding, "names no toolchain"},
		"two trees of one run":  {"stamped-build", set(1, artifactLine("page", stampOf(madeAt()))), isFinding, "another tree"},
		"another tree and none": {"stamped-build", only(artifactLine("a", ""), artifactLine("b", stampOf(madeOf()))), isFinding, "names no tree"},
	})
}

// TestAFaultOfAProofIsSaidOnce: what is not there is one fault, and not also a wrong one.
//
// Risk: a missing stamp read as a stale one, so the wrong thing is mended.
func TestAFaultOfAProofIsSaidOnce(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]landRow{
		"no check offline": {"offline-build", only(filler3), isUnchecked, "a needed item is missing"},
		"no tree": {"stamped-build", only(artifactLine("a", stampOf(madeOf())), artifactLine("b", `,"toolchain":"go1.27.5"`)),
			isFinding, "names no tree"},
	} {
		s := landOf(c.judge)
		c.with(&s)
		if v := judgeLand(t, s); len(v.Parts) != 1 || !said(v, c.answer, c.why) {
			t.Errorf("%s: got %+v", name, v)
		}
	}
}

// TestABuildIsHeldToTheRunsTree: a build of a project's own run is held to the tree the run was made on, each one of
// them, and an example, which knows no tree, to one tree alone.
//
// Risk: yesterday's binary under a check of today's tree.
func TestABuildIsHeldToTheRunsTree(t *testing.T) {
	t.Parallel()
	s := landOf("stamped-build")
	run, ask := heldLand(t, s)
	if v := proof.HoldRecorded(run, ask); v.Answer != proof.RecordNothingFound {
		t.Errorf("on its own tree: got %+v", v)
	}
	for i := range s.good {
		s.good[i] = strings.Replace(s.good[i], madeOf(), madeAt(), 1)
	}
	run, ask = heldLand(t, s)
	if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordFinding, "another tree") || len(v.Parts) != len(s.good) {
		t.Errorf("on another tree: got %+v", v)
	}
	run.Run.Tree, ask.Tree, ask.Commit, ask.Beside, ask.Example = "", "", "", nil, true
	if v := proof.HoldRecorded(run, ask); v.Answer != proof.RecordNothingFound {
		t.Errorf("as an example: got %+v", v)
	}
}
