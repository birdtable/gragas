package audit

import (
	"strings"
	"testing"
	"testing/fstest"
)

// TestAConfigNamedWithASlashIsFoundByTheExactNameOfEachStep: a config below a
// folder is read, and a file read beside it, in either case, is said.
// Risk: a config below .github is taken for none, and its rules go unchecked
// with no word.
func TestAConfigNamedWithASlashIsFoundByTheExactNameOfEachStep(t *testing.T) {
	t.Parallel()
	for _, name := range []string{".config/x", ".github/x"} {
		dir, _, _ := strings.Cut(name, "/")
		src := Source{Tool: "lint", Files: []string{name}}
		beside := Source{Tool: "lint", Files: []string{"x"}, Beside: []string{name}}
		for label, c := range map[string]struct {
			file    string
			present bool
			why     string
		}{
			"there":                  {file: name, present: true, why: name + " is there"},
			"not there":              {file: dir + "/y"},
			"the folder is a file":   {file: dir},
			"the file in capitals":   {file: dir + "/X", why: dir + "/X differs from " + name},
			"the folder in capitals": {file: strings.ToUpper(dir) + "/x", why: strings.ToUpper(dir) + "/x differs from " + name},
		} {
			repo := fstest.MapFS{c.file: {Data: []byte("set\n")}}
			if got := find(repo, src); got.Present != c.present || got.Unread != "" {
				t.Errorf("%s, %s: find = %+v, want present %v", name, label, got, c.present)
			}
			if got := besideThere(repo, beside); (c.why == "") != (got == "") || !strings.Contains(got, c.why) {
				t.Errorf("%s, %s: besideThere = %q, want %q", name, label, got, c.why)
			}
		}
	}
}
