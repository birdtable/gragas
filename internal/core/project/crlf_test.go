package project_test

import (
	"path"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestARecordWithCRLFEndsIsRefusedWithItsRemedy: the pin, the lock and the
// other records say that their lines end in CR LF and what to type, and
// quote nothing of the line.
func TestARecordWithCRLFEndsIsRefusedWithItsRemedy(t *testing.T) {
	t.Parallel()
	const line = `{"format":1,"rulebooks":[{"name":"unquoted-word"}]}` + "\r\n"
	for file, read := range map[string]func(string, []byte) error{
		".gragas/pin.json": func(f string, d []byte) error {
			_, err := project.ParsePin(pinNames(t), f, d)
			return err
		},
		".gragas/lock.json": func(f string, d []byte) error {
			_, err := project.ReadLockRecord(f, d)
			return err
		},
		".gragas/waivers.jsonl": func(f string, d []byte) error {
			_, err := project.ParseWaivers(f, d)
			return err
		},
	} {
		err := read(file, []byte(line))
		if err == nil {
			t.Errorf("%s with CR LF ends was read", file)
			continue
		}
		for _, want := range []string{
			file + ":1: ", "ends its lines in CR LF",
			"delete it, which drops any change to it not yet committed, then run git config core.autocrlf false and git checkout -- " + file + ";",
			".gitattributes holds the line /" + path.Base(file) + " text eol=lf",
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q does not say %q", file, err, want)
			}
		}
		if strings.Contains(err.Error(), "unquoted-word") {
			t.Errorf("%s: %q quotes the line", file, err)
		}
	}
}

// TestThePathInTheCRLFRemedyIsOneWord: a folder whose name is not plain is
// quoted in the command to paste, and where quotes would not hold it either,
// the remedy writes no command with it.
// Risk: a folder's name, which comes from the repository, changes the command.
func TestThePathInTheCRLFRemedyIsOneWord(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]string{
		"a b;c/.gragas/lock.json": `git checkout -- "a b;c/.gragas/lock.json";`,
		"a$(b)/.gragas/lock.json": "then run git config core.autocrlf false and check that file out again;",
		".gragas/lock.json":       "git checkout -- .gragas/lock.json;",
	} {
		_, err := project.ReadLockRecord(file, []byte("{}\r\n"))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v does not say %q", file, err, want)
		}
	}
}
