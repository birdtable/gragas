package main

import (
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestABaseIsReadWholeOrRefusedByItsKey: release, prove and validate read the
// base of rulebook.json by each key as written and by its type. One that is not
// read whole is refused with the key named, before its release is read, and a
// value that may hold a login is not printed.
//
// Risk: a rulebook is released without its base's rules, or held to a release
// its reviewer did not read.
func TestABaseIsReadWholeOrRefusedByItsKey(t *testing.T) {
	t.Parallel()
	_, dir, run, _ := tablesProject(t)
	plain := readIn(t, dir, "rulebook.json")
	fingerprint := "t2:" + strings.Repeat("0", 64)
	const source = `"source": "https://example.invalid/company.git"`
	good := `"name": "company", "version": "1.0.0", "fingerprint": "` + fingerprint + `", ` + source
	commands := [][]string{{"release", "--releases", testenv.TempDir(t)}, {"prove"}, {"validate"}}
	said := func(base string, args []string) (int, string) {
		t.Helper()
		writeIn(t, dir, "rulebook.json", strings.Replace(plain, "{", "{\n  \"base\": "+base+",", 1))
		return run(args...)
	}
	for name, c := range map[string]struct{ base, names string }{
		"Publishers alone":             {`{` + good + `, "Publishers": ["y"]}`, `"Publishers"`},
		"a key twice in another case":  {`{` + good + `, "Fingerprint": "t2:11"}`, `"Fingerprint"`},
		"a long s":                     {`{` + good + `, "ſource": "x"}`, `"ſource"`},
		"a source that is a number":    {`{"name": "company", "source": 5}`, "base.source is not text"},
		"a publisher that is a number": {`{` + good + `, "publishers": [5]}`, "base.publishers is not a list of text"},
		"a Source beside a good one":   {`{` + good + `, "Source": 5}`, `"Source"`},
		"a source with a login":        {`{"name": "company", "source": "https://who:hunter2@example.invalid/c.git"}`, "base.source holds a password"},
		"a name with a login":          {`{"name": "https://who:hunter2@example.invalid/c"}`, "base.name holds a password"},
		"no object":                    {`null`, "base is not an object"},
	} {
		for _, args := range commands {
			code, out := said(c.base, args)
			if code == 0 || !strings.Contains(out, c.names) || strings.Contains(out, "hunter2") || strings.Contains(out, "example.invalid") {
				t.Errorf("%s, %s: exit %d, want %s and nothing read\n%s", name, args[0], code, c.names, out)
			}
		}
	}
	// the exact keys pass, and the release is asked for
	for _, args := range commands {
		if code, out := said(`{`+good+`, "publishers": ["y"]}`, args); code == 0 || !strings.Contains(out, "example.invalid") {
			t.Errorf("the exact keys, %s: exit %d\n%s", args[0], code, out)
		}
	}
}
