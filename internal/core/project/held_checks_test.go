package project_test

import (
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

func heldFiles(files map[string]string) func(string) ([]byte, error) {
	return func(file string) ([]byte, error) {
		if s, ok := files[file]; ok {
			return []byte(s), nil
		}
		return nil, fs.ErrNotExist
	}
}

// TestACheckHoldsARuleOnlyWhereItIsWired: each kind of wired file, and each
// way a check is not wired.
// Risk: a rule counted as held by a command nothing runs.
func TestACheckHoldsARuleOnlyWhereItIsWired(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"package.json":        `{"scripts": {"check:authz": "tsx scripts/authz.ts", "gate": "npm run check:authz && tsc"}}`,
		"Taskfile.yml":        "tasks:\n  check:\n    cmds:\n      - cmd: npm run check:authz\n  short: npm run gone\n  other:\n    desc: npm run check:authz\n    cmds:\n      - echo # npm run check:authz\n",
		"lefthook.yml":        "pre-commit:\n  commands:\n    authz:\n      run: npm run check:authz\n",
		".husky/pre-commit":   "#!/bin/sh\n# npm run gate\nnpm run check:authz;\n",
		"svc/package.json":    `{"scripts": {"check": "wildcard-bans"}}`,
		"svc/.husky/pre-push": "npm run check\n",
	}
	for _, c := range []struct {
		name, command, file, entry, fault string
	}{
		{"a script", "npm run check:authz", "package.json", "gate", ""},
		{"a task", "npm run check:authz", "Taskfile.yml", "check", ""},
		{"a lefthook command", "npm run check:authz", "lefthook.yml", "pre-commit", ""},
		{"a hook script", "npm run check:authz", ".husky/pre-commit", "", ""},
		{"no file", "npm run check:authz", "other/package.json", "gate", "there is no other/package.json"},
		{"no script entry", "npm run check:authz", "package.json", "ci", "has no script ci"},
		{"no task", "npm run check:authz", "Taskfile.yml", "ci", "has no task ci"},
		{"no hook", "npm run check:authz", "lefthook.yml", "pre-push", "has no hook pre-push"},
		{"a description and a comment", "npm run check:authz", "Taskfile.yml", "other", "does not run"},
		{"a comment of a hook", "npm run gate", ".husky/pre-commit", "", "does not run"},
		{"a longer command", "npm run check", "Taskfile.yml", "check", "does not run"},
		{"a script that is gone", "npm run gone", "Taskfile.yml", "short", "has no script gone"},
		{"a script beside the wired file", "npm run check", "svc/.husky/pre-push", "", "has no script check, which"},
	} {
		h := model.HeldCheck{Rule: "a.b.1", Command: c.command, Wired: model.HeldWired{File: c.file, Name: c.entry}}
		got := project.JudgeHeld(heldFiles(files), []model.HeldCheck{h}, func(string) project.Seat { return project.Seat{} })
		switch {
		case c.fault == "" && (len(got.Faults) != 0 || !slices.Equal(got.Held, []string{"a.b.1"})):
			t.Errorf("%s: %+v, want the rule held", c.name, got)
		case c.fault != "" && (len(got.Held) != 0 || len(got.Faults) != 1 || !strings.Contains(got.Faults[0].Msg, c.fault)):
			t.Errorf("%s: %+v, want the fault %q", c.name, got, c.fault)
		}
	}
}

// TestACheckNeverReplacesATool: a rule a tool holds is not counted again, and
// one the project does not have is a fault or a row, never held.
// Risk: the project's own word raising or lowering what a tool holds.
func TestACheckNeverReplacesATool(t *testing.T) {
	t.Parallel()
	wired := model.HeldWired{File: ".husky/pre-commit"}
	checks := []model.HeldCheck{
		{Rule: "by.tool.1", Command: "a", Wired: wired},
		{Rule: "gone.rule.1", Command: "a", Wired: wired},
		{Rule: "out.side.1", Command: "a", Wired: wired},
		{Rule: "own.two.1", Command: "a", Wired: wired},
		{Rule: "own.two.1", Command: "b", Wired: wired},
	}
	seats := map[string]project.Seat{"by.tool.1": {ByTool: true}, "gone.rule.1": {Gone: "no rule has this id"}, "out.side.1": {Outside: true}}
	got := project.JudgeHeld(heldFiles(map[string]string{".husky/pre-commit": "a\n"}), checks, func(r string) project.Seat { return seats[r] })
	if len(got.Held) != 0 || !slices.Equal(got.Outside, []string{"out.side.1"}) || len(got.Faults) != 2 || !slices.Equal(got.NoEffect, []string{"by.tool.1"}) {
		t.Errorf("verdict = %+v, want none held, one outside, two faults and the tool rule named", got)
	}
}

// TestTheChecksFileIsReadStrictly: what each entry needs.
// Risk: an entry that names no place read as wired.
func TestTheChecksFileIsReadStrictly(t *testing.T) {
	t.Parallel()
	good := `{"checks":[{"command":"npm run x","rule":"a.b.1","wired":{"file":"Taskfile.yml","name":"check"}}],"format":1}` + "\n"
	got, err := project.ParseHeldChecks("checks.json", []byte(good))
	if err != nil || len(got.Checks) != 1 {
		t.Fatalf("ParseHeldChecks = %+v, %v", got, err)
	}
	for fault, data := range map[string]string{
		"has no checks":         `{"format":1}` + "\n",
		"has no wired.name":     strings.Replace(good, `,"name":"check"`, "", 1),
		"is not a package.json": strings.Replace(good, "Taskfile.yml", "Makefile", 1),
		"holds no named entry":  strings.Replace(good, "Taskfile.yml", ".husky/pre-commit", 1),
		"is not a path":         strings.Replace(good, "Taskfile.yml", "../Taskfile.yml", 1),
	} {
		if _, err := project.ParseHeldChecks("checks.json", []byte(data)); err == nil || !strings.Contains(err.Error(), fault) {
			t.Errorf("ParseHeldChecks(%s) = %v, want %q", data, err, fault)
		}
	}
}

// FuzzHeldChecks: a project's own checks file reads or is refused by its name,
// with no model, and every check read has a rule, a command and a file.
// Risk: a panic on a file a repository holds, or a check with nothing to run.
func FuzzHeldChecks(f *testing.F) {
	for _, seed := range []string{
		`{"checks":[{"command":"npm run x","rule":"a.b.1","wired":{"file":"Taskfile.yml","name":"check"}}],"format":1}` + "\n",
		`{"checks":[{"command":"npm run x","rule":"a.b.1","wired":{"file":".husky/pre-commit"}}],"format":1}` + "\n",
	} {
		// a seed the reader refuses would leave what follows a read unrun
		if _, err := project.ParseHeldChecks("checks.json", []byte(seed)); err != nil {
			f.Fatalf("the seed %q is refused: %v", seed, err)
		}
		f.Add([]byte(seed))
	}
	f.Add([]byte(`{"format":2}` + "\n"))
	f.Add([]byte(`{`))
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := project.ParseHeldChecks("checks.json", data)
		if err != nil {
			if !strings.HasPrefix(err.Error(), "checks.json:") || !reflect.DeepEqual(got, model.HeldChecks{}) {
				t.Fatalf("parse of %q = %+v, %v; want no model and the file named", data, got, err)
			}
			return
		}
		for _, h := range got.Checks {
			if h.Rule == "" || h.Command == "" || h.Wired.File == "" {
				t.Fatalf("parse of %q read %+v", data, h)
			}
		}
	})
}

// FuzzHeldWiring: whatever a wired file holds, as a package.json, a Taskfile,
// a lefthook file or a hook script, a check holds its rule or is a fault,
// never both and never neither.
// Risk: a panic in a reader of a project's own file, or a check counted twice.
func FuzzHeldWiring(f *testing.F) {
	files := []string{"package.json", "Taskfile.yml", "lefthook.yml", ".husky/pre-commit"}
	f.Add(uint8(0), []byte(`{"scripts":{"x":"npm run x"}}`), "npm run x", "x")
	f.Add(uint8(1), []byte("tasks:\n  x:\n    cmds:\n      - cmd: npm run x\n"), "npm run x", "x")
	f.Add(uint8(2), []byte("x:\n  jobs:\n    - run: npm run x\n"), "npm run x", "x")
	f.Add(uint8(3), []byte("#!/bin/sh\nnpm run x\n"), "npm run x", "")
	f.Add(uint8(1), []byte("a: &a [*a]\ntasks: *a\n"), "x", "x")
	f.Fuzz(func(t *testing.T, kind uint8, data []byte, command, name string) {
		if command == "" {
			return // ParseHeldChecks refuses a check with no command
		}
		file := files[int(kind)%len(files)]
		h := model.HeldCheck{Rule: "a.b.1", Command: command, Wired: model.HeldWired{File: file, Name: name}}
		read := heldFiles(map[string]string{file: string(data), "package.json": string(data)})
		got := project.JudgeHeld(read, []model.HeldCheck{h}, func(string) project.Seat { return project.Seat{} })
		if len(got.Held)+len(got.Faults) != 1 {
			t.Fatalf("%s holding %q, command %q, name %q: %+v", file, data, command, name, got)
		}
	})
}
