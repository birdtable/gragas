package proof_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

const supplyDigest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// TestARecordedRecordOfASupplyRun reads the items of a project's dependencies and of its pages' speed.
//
// Risk: a date or a word that the form doesn't have is read as one, and an age is counted from it.
func TestARecordedRecordOfASupplyRun(t *testing.T) {
	t.Parallel()
	const (
		goOne  = `{"item":"dependency","path":"go.mod","ecosystem":"go","name":"example.org/a","released":"2030-01-02","pushed":"2030-01-02","archived":false}`
		npmOne = `{"item":"dependency","path":"package.json","ecosystem":"npm","name":"alpha","released":"2030-01-02"}`
		module = `{"item":"module","path":"go.mod","module":"` + supplyDigest + `","required":"v1.2.0","latest":"v1.5.0","latest_date":"2030-01-02","behind":3}`
		vital  = `{"item":"vital","metric":"lcp","factor":"phone","p75":2500,"to":"2030-01-02","source":"crux"}`
		file   = `{"item":"manifest","path":"go.mod","file":"` + supplyDigest + `"}`
	)
	for name, c := range map[string]struct {
		lines []string
		want  string
	}{
		"one of each":                 {[]string{file, goOne, npmOne, module, vital}, ""},
		"go, no dates":                {[]string{strings.Replace(goOne, `"released":"2030-01-02","pushed":"2030-01-02",`, "", 1)}, ""},
		"a leap day":                  {[]string{strings.Replace(npmOne, "2030-01-02", "2028-02-29", 1)}, ""},
		"no leap day":                 {[]string{strings.Replace(npmOne, "2030-01-02", "2030-02-29", 1)}, "line 2: released: not a day, written 2030-01-02"},
		"a day of one digit":          {[]string{strings.Replace(npmOne, "2030-01-02", "2030-1-2", 1)}, "line 2: released: not a day, written 2030-01-02"},
		"a time":                      {[]string{strings.Replace(npmOne, "2030-01-02", "2030-01-02T00:00:00Z", 1)}, "line 2: released: not a day, written 2030-01-02"},
		"no day":                      {[]string{strings.Replace(npmOne, "2030-01-02", "", 1)}, "line 2: released: not a day, written 2030-01-02"},
		"go, not said if archived":    {[]string{strings.Replace(goOne, `,"archived":false`, "", 1)}, "line 2: archived: missing"},
		"npm, archived":               {[]string{strings.Replace(npmOne, "}", `,"archived":false}`, 1)}, "line 2: archived: stands only with another value of ecosystem"},
		"npm, pushed":                 {[]string{strings.Replace(npmOne, "}", `,"pushed":"2030-01-02"}`, 1)}, "line 2: pushed: stands only with another value of ecosystem"},
		"another ecosystem":           {[]string{strings.Replace(npmOne, "npm", "acme", 1)}, "line 2: ecosystem: not one of go, npm"},
		"a version of the dependency": {[]string{strings.Replace(npmOne, "}", `,"version":"1.0.0"}`, 1)}, "line 2: an unknown key"},
		"a manifest twice":            {[]string{file, file}, "line 3: item: a second item where one may be"},
		"a module by its name":        {[]string{strings.Replace(module, supplyDigest, "example.org/a", 1)}, "line 2: module: not a digest, sha256: and 64 small hex digits"},
		"another metric":              {[]string{strings.Replace(vital, "lcp", "acme", 1)}, "line 2: metric: not one of lcp, inp, cls"},
		"another factor":              {[]string{strings.Replace(vital, "phone", "acme", 1)}, "line 2: factor: not one of phone, desktop"},
		"another source":              {[]string{strings.Replace(vital, "crux", "acme", 1)}, "line 2: source: not one of own, crux"},
		"a part of a millisecond":     {[]string{strings.Replace(vital, "2500", "2500.5", 1)}, "line 2: a number that is not plain digits at byte 54"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			text := strings.Replace(recordOf(len(c.lines), c.lines...), `"kind":"gate"`, `"kind":"test"`, 1)
			_, err := proof.ReadRecord("record.jsonl", []byte(text))
			held(t, name, err, c.want)
		})
	}
}
