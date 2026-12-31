package audit

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// git starts the project's own hook where the folder it takes hooks from holds those bytes, is husky's folder below
// .husky, or, for lefthook, holds a file of the name. No file there is a finding with the line that mends it, other
// bytes are not judged, and a project with no hook is asked nothing.
// Planted failures: an empty folder passes; another file under the name passes, or is a finding; husky's folder, or
// lefthook's own file, is a finding.
func TestGitStartsTheProjectsOwnHook(t *testing.T) {
	t.Parallel()
	const own, other = "#!sh\ntask pre-push\n", "#!sh\ntrue\n"
	file := func(name string) []OwnHook {
		return []OwnHook{{Name: "pre-push", Files: []OwnHookFile{{File: name, Bytes: []byte(own)}}}}
	}
	lefthook := []OwnHook{{Name: "pre-push", Lefthook: "lefthook.yml"}}
	there := func(below, text string) model.HooksHere {
		return model.HooksHere{Below: below, Files: map[string]model.HookThere{"pre-push": {Bytes: []byte(text)}}}
	}
	mend := func(f, line string) []HookNotRun { return []HookNotRun{{Hook: "pre-push", File: f, Mend: line}} }
	not := func(f, why string) []HookUnjudged { return []HookUnjudged{{Hook: "pre-push", File: f, Why: why}} }
	for name, c := range map[string]struct {
		own      []OwnHook
		here     model.HooksHere
		notRun   []HookNotRun
		unjudged []HookUnjudged
	}{
		"the folder of the tracked hook": {own: file(".githooks/pre-push"), here: there(".githooks", own)},
		"an installed copy":              {own: file(".githooks/pre-push"), here: there("", own)},
		"no file of the name": {
			own: file(".githooks/pre-push"), here: model.HooksHere{},
			notRun: mend(".githooks/pre-push", "git config core.hooksPath .githooks"),
		},
		"other bytes": {
			own: file("hooks/pre-push"), here: there("", other),
			unjudged: not("hooks/pre-push", "the file of that name in the folder git takes hooks from has other bytes"),
		},
		"a file that cannot be read": {
			own:      file("hooks/pre-push"),
			here:     model.HooksHere{Files: map[string]model.HookThere{"pre-push": {Unread: "it is not a regular file"}}},
			unjudged: not("hooks/pre-push", "the file of that name in the folder git takes hooks from is not compared: it is not a regular file"),
		},
		"a tracked hook that cannot be read": {
			own:      []OwnHook{{Name: "pre-push", Files: []OwnHookFile{{File: "hooks/pre-push", Unread: "it is a link"}}}},
			here:     there("", other),
			unjudged: not("hooks/pre-push", "the project's own file is not compared: it is a link"),
		},
		"no hook of the project's":  {own: []OwnHook{{Name: "pre-push"}}, here: model.HooksHere{}},
		"husky's folder":            {own: file(".husky/pre-push"), here: there(".husky/_", other)},
		"husky's folder, not husky": {own: file("hooks/pre-push"), here: there(".husky/_", other), unjudged: not("hooks/pre-push", "the file of that name in the folder git takes hooks from has other bytes")},
		"husky not set up":          {own: file(".husky/pre-push"), here: model.HooksHere{}, notRun: mend(".husky/pre-push", "npx husky")},
		"husky's folder, gone":      {own: file(".husky/pre-push"), here: model.HooksHere{Below: ".husky/_"}, notRun: mend(".husky/pre-push", "npx husky")},
		"lefthook installed":        {own: lefthook, here: there("", other)},
		"lefthook not installed":    {own: lefthook, here: model.HooksHere{}, notRun: mend("lefthook.yml", "lefthook install")},
	} {
		notRun, unjudged := JudgeHooks(c.own, c.here)
		if !reflect.DeepEqual(notRun, c.notRun) || !reflect.DeepEqual(unjudged, c.unjudged) {
			t.Errorf("%s: not run %+v, not judged %+v; want %+v and %+v", name, notRun, unjudged, c.notRun, c.unjudged)
		}
	}
}
