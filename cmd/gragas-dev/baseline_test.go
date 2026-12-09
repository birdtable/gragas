package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/say"
)

const baselineSHA = "6666666666666666666666666666666666666666"

// baselineEvents is go test -json for the tests named: each "pkg test" failed.
func baselineEvents(failed ...string) string {
	var b strings.Builder
	b.WriteString(`{"Action":"pass","Package":"p","Test":"TestOk"}` + "\n")
	pkgs := map[string]bool{}
	for _, f := range failed {
		pkg, test, _ := strings.Cut(f, " ")
		fmt.Fprintf(&b, `{"Action":"fail","Package":%q,"Test":%q}`+"\n", pkg, test)
		pkgs[pkg] = true
	}
	for p := range pkgs {
		fmt.Fprintf(&b, `{"Action":"fail","Package":%q}`+"\n", p)
	}
	return b.String()
}

func baselineZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, c := range files {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, c); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func baselineRunLine(id int64, concl, sha string) string {
	r := provedRun{ID: id, Path: provedTestWorkflow, Event: "push", Status: "completed", Conclusion: concl, HeadSHA: sha, HeadBranch: "main"}
	r.Repository.FullName = provedTestRepo
	return provedRunLine(r)
}

func baselineArtLine(id, run int64, name string, expired bool) string {
	return fmt.Sprintf(`{"id":%d,"name":%q,"expired":%t,"workflow_run":{"id":%d}}`+"\n", id, name, expired, run)
}

func baselineGHOf(runs, arts string, zipped []byte, zerr error) baselineGH {
	return baselineGH{
		pushRuns:  func(context.Context, string, string, string) ([]byte, error) { return []byte(runs), nil },
		artifacts: func(context.Context, string, string) ([]byte, error) { return []byte(arts), nil },
		zip:       func(context.Context, string, int64) ([]byte, error) { return zipped, zerr },
	}
}

func baselineKnown(t *testing.T, gh baselineGH) string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := runBaseline(context.Background(), []string{"--repo", provedTestRepo, "--sha", baselineSHA, "--workflow", provedTestWorkflow, "--os", "ubuntu-latest"}, gh, &out, &errb); code != exitDone {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	return strings.TrimSpace(out.String())
}

func TestTheBaselineNamesTheRedsOfMainsOneRunAndFailsClosedOnAnyDoubt(t *testing.T) {
	name := baselineArtifactPrefix + "ubuntu-latest-base-" + baselineSHA
	good := baselineZip(t, map[string]string{"go-test.json": baselineEvents("p TestA", "q TestB/sub"), "go-test-race.json": baselineEvents("r TestRace")})
	empty := `known={"ubuntu-latest":[]}`
	var many []string
	for i := range baselineLimit + 1 {
		many = append(many, fmt.Sprintf("p Test%02d", i))
	}
	over := baselineZip(t, map[string]string{"go-test.json": baselineEvents(many...)})
	red := baselineRunLine(1, "failure", baselineSHA)
	art := baselineArtLine(9, 1, name, false)
	for label, tc := range map[string]struct {
		gh   baselineGH
		want string
	}{
		"one red run":             {baselineGHOf(red, art, good, nil), `known={"ubuntu-latest":["p TestA","q TestB/sub"]}`},
		"no run":                  {baselineGHOf("", art, good, nil), empty},
		"two runs":                {baselineGHOf(red+baselineRunLine(2, "success", baselineSHA), art, good, nil), empty},
		"run at another sha":      {baselineGHOf(baselineRunLine(1, "failure", provedTestHead), art, good, nil), empty},
		"run still going":         {baselineGHOf(strings.Replace(red, `"completed"`, `"in_progress"`, 1), art, good, nil), empty},
		"artifact of another run": {baselineGHOf(red, baselineArtLine(9, 2, name, false), good, nil), empty},
		"artifact of another sha": {baselineGHOf(red, baselineArtLine(9, 1, name+"0", false), good, nil), empty},
		"expired":                 {baselineGHOf(red, baselineArtLine(9, 1, name, true), good, nil), empty},
		"no artifact":             {baselineGHOf(red, "", good, nil), empty},
		"unreadable zip":          {baselineGHOf(red, art, []byte("not a zip"), nil), empty},
		"download fails":          {baselineGHOf(red, art, nil, errors.New("HTTP 410")), empty},
		"over the limit":          {baselineGHOf(red, art, over, nil), empty},
	} {
		if got := baselineKnown(t, tc.gh); got != tc.want {
			t.Errorf("%s: %s, want %s", label, got, tc.want)
		}
	}
}

// TestTheBaselineReadsEveryShardOfALeg: a leg of shards lists the union of their reds, and a shard with no live
// artifact of the run leaves the whole leg with none.
func TestTheBaselineReadsEveryShardOfALeg(t *testing.T) {
	arts := func(shards ...string) string {
		var b strings.Builder
		for i, sh := range shards {
			b.WriteString(baselineArtLine(int64(10+i), 1, baselineArtifactPrefix+"ubuntu-latest-"+sh+"-"+baselineSHA, false))
		}
		return b.String()
	}
	red := baselineRunLine(1, "failure", baselineSHA)
	zipped := baselineZip(t, map[string]string{"go-test.json": baselineEvents("p TestA")})
	zipB := baselineZip(t, map[string]string{"go-test.json": baselineEvents("q TestB")})
	both := baselineGH{
		pushRuns:  func(context.Context, string, string, string) ([]byte, error) { return []byte(red), nil },
		artifacts: func(_ context.Context, _, name string) ([]byte, error) { return []byte(arts("base", "crash")), nil },
		zip: func(_ context.Context, _ string, id int64) ([]byte, error) {
			if id == 10 {
				return zipped, nil
			}
			return zipB, nil
		},
	}
	for label, tc := range map[string]struct {
		leg  string
		gh   baselineGH
		want string
	}{
		"both shards":     {"ubuntu-latest:base+crash", both, `known={"ubuntu-latest":["p TestA","q TestB"]}`},
		"a shard is gone": {"ubuntu-latest:base+crash+internal-a", both, `known={"ubuntu-latest":[]}`},
		"one shard named": {"ubuntu-latest", both, `known={"ubuntu-latest":["p TestA"]}`},
		"a leg of no sha": {"windows-latest", both, `known={"windows-latest":[]}`},
	} {
		var out, errb bytes.Buffer
		if code := runBaseline(context.Background(), []string{"--repo", provedTestRepo, "--sha", baselineSHA, "--workflow", provedTestWorkflow, "--os", tc.leg}, tc.gh, &out, &errb); code != exitDone {
			t.Fatalf("%s: exit %d: %s", label, code, errb.String())
		}
		if got := strings.TrimSpace(out.String()); got != tc.want {
			t.Errorf("%s: %s, want %s", label, got, tc.want)
		}
	}
}

func TestTestRedsExcusesOnlyWhatMainsListNames(t *testing.T) {
	files := map[string]string{
		"events": baselineEvents("p TestA"),
		"two":    baselineEvents("p TestA", "p TestNew"),
		"bare":   `{"Action":"fail","Package":"z"}` + "\n",
		"known":  `{"ubuntu-latest":["p TestA"],"windows-latest":[]}`,
		"junk":   "not json",
		// A panic: test2json fails the panicking test and the package, so the test is on the list and the
		// package is not bare; the tests after it never ran.
		"panic": `{"Action":"output","Package":"p","Test":"TestA","Output":"panic: boom\n"}` + "\n" + baselineEvents("p TestA"),
		// A go test -timeout: the package fails with no failed test of its own, so it is bare.
		"timeout": `{"Action":"output","Package":"p","Output":"panic: test timed out after 10m0s\n"}` + "\n" + `{"Action":"fail","Package":"p"}` + "\n",
		"build":   `{"Action":"output","Package":"p","Output":"FAIL p [build failed]\n"}` + "\n" + `{"Action":"fail","Package":"p"}` + "\n",
	}
	read := func(p string) ([]byte, error) {
		c, ok := files[p]
		if !ok {
			return nil, errors.New("no such file")
		}
		return []byte(c), nil
	}
	for label, tc := range map[string]struct {
		args []string
		code int
		out  string
	}{
		"excused":                 {[]string{"--known", "known", "--os", "ubuntu-latest", "events"}, exitDone, "known on main: p TestA"},
		"a new one":               {[]string{"--known", "known", "--os", "ubuntu-latest", "two"}, exitFailed, "new red: p TestNew"},
		"another leg":             {[]string{"--known", "known", "--os", "windows-latest", "events"}, exitFailed, "new red: p TestA"},
		"no list":                 {[]string{"--known", "none", "--os", "ubuntu-latest", "events"}, exitFailed, "new red: p TestA"},
		"junk list":               {[]string{"--known", "junk", "--os", "ubuntu-latest", "events"}, exitFailed, "new red: p TestA"},
		"a bare package":          {[]string{"--known", "known", "--os", "ubuntu-latest", "bare"}, exitFailed, "new red: package z"},
		"a build error":           {[]string{"--known", "known", "--os", "ubuntu-latest", "build"}, exitFailed, "new red: package p"},
		"a known red that panics": {[]string{"--known", "known", "--os", "ubuntu-latest", "panic"}, exitFailed, "new red: package p"},
		"a go test timeout":       {[]string{"--known", "known", "--os", "ubuntu-latest", "timeout"}, exitFailed, "new red: package p"},
		"no events file":          {[]string{"--known", "known", "--os", "ubuntu-latest", "absent"}, exitFailed, ""},
	} {
		var out, errb bytes.Buffer
		if code := runTestReds(tc.args, &out, &errb, read); code != tc.code || !strings.Contains(out.String(), tc.out) {
			t.Errorf("%s: exit %d, %q (%s)", label, code, out.String(), errb.String())
		}
	}
}

// FuzzRedsOf holds redsOf to any input: it never panics, each failed test is named "<package> <test>", and
// a package is bare once at most.
func FuzzRedsOf(f *testing.F) {
	for _, seed := range []string{
		baselineEvents("p TestA", "q TestB/sub"),
		`{"Action":"fail","Package":"z"}` + "\n",
		`{"Action":"output","Package":"p","Test":"TestA","Output":"panic: boom\n"}` + "\n" + baselineEvents("p TestA"),
		"not json\n{", `{"Action":"fail"}`, "{}", "", "\n\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		failed, bare, err := redsOf(bytes.NewReader(data))
		if err != nil {
			return
		}
		for _, name := range failed {
			if !strings.Contains(name, " ") {
				t.Fatalf("redsOf(%q) named %q: want \"<package> <test>\"", data, name)
			}
		}
		seen := map[string]bool{}
		for _, p := range bare {
			if seen[p] {
				t.Fatalf("redsOf(%q) named the package %q bare twice", data, p)
			}
			seen[p] = true
		}
	})
}

// FuzzTestRedsExcused holds the known list's read to any file: it never panics, and a list that is not
// readable, or names more than baselineLimit, excuses nothing.
func FuzzTestRedsExcused(f *testing.F) {
	for _, seed := range []string{
		`{"ubuntu-latest":["p TestA"],"windows-latest":[]}`, `{"ubuntu-latest":null}`, `[]`, "not json", "", "{}",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		read := func(string) ([]byte, error) { return data, nil }
		excused := testRedsExcused("known", "ubuntu-latest", read, &say.Speaker{W: io.Discard})
		if len(excused) > baselineLimit {
			t.Fatalf("known %q excused %d tests, over %d", data, len(excused), baselineLimit)
		}
	})
}
