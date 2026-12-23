package root

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// namesAt is where these tests keep a names list, a path every system calls
// absolute.
func namesAt() string { return filepath.Join(os.TempDir(), "names") }

// TestEveryDocumentOfARunHidesAListedName: a command's own document, rendered
// here or encoded by the command, says no listed name under --json; a list that
// cannot be read is the whole answer, and the run does not end done.
//
// Risk: a command hands over a member nobody masked. Planted: no hidden in
// session.document and session.encoded.
func TestEveryDocumentOfARunHidesAListedName(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	for how, give := range map[string]func(*session){
		"document": func(s *session) {
			s.document(model.QueryDoc{Command: name, Word: string(model.Done)})
		},
		"encoded": func(s *session) { s.encoded([]byte(`{"word":"done","why":"` + name + `"}` + "\n")) },
	} {
		for what, list := range map[string]string{"a list": endingsList, "a list that cannot be read": "(\n"} {
			j := newJournal(t, nil, "check")
			j.sc.out.SeedOutside(namesAt(), list)
			j.p.Config.NamesFile = namesAt()
			var out strings.Builder
			j.p.Stdout = &out
			s := &session{p: j.p, json: true}
			give(s)
			got := out.String()
			if strings.Contains(got, name) {
				t.Errorf("%s, %s: the name is said: %s", how, what, got)
			}
			if list == endingsList {
				if !strings.Contains(got, `\u003cname\u003e`) || !strings.Contains(got, `"done"`) || s.unsaid != "" {
					t.Errorf("%s, %s: %s, unsaid %q", how, what, got, s.unsaid)
				}
				continue
			}
			if !strings.Contains(got, "names file") || strings.Contains(got, `"why"`) || s.unsaid != model.NotReady {
				t.Errorf("%s, %s: %s, unsaid %q; want the list's fault alone", how, what, got, s.unsaid)
			}
		}
	}
	// and the run ends so
	j := newJournal(t, nil, "version", "--json")
	j.sc.out.SeedOutside(namesAt(), "(\n")
	j.p.Config.NamesFile = namesAt()
	var out strings.Builder
	j.p.Stdout = &out
	if code := j.run(); code == exit.Done || !strings.Contains(out.String(), "names file") || strings.Contains(out.String(), coreapi.Encoded) {
		t.Errorf("exit %d:\n%s", code, out.String())
	}
}

// TestAListThatCannotBeReadNeverEndsDone: an answer written after the command
// ran, the general result and the help, ends the run not ready too.
//
// Risk: a script reads success. Planted: the word looked at before the last
// answer.
func TestAListThatCannotBeReadNeverEndsDone(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"cache", "clear", "--json"}, {"check", "--help", "--json"}} {
		j := newJournal(t, nil, args...)
		j.sc.out.SeedOutside(namesAt(), "(\n")
		j.p.Config.NamesFile = namesAt()
		var out strings.Builder
		j.p.Stdout = &out
		if code := j.run(); code != codeOf(model.NotReady) || !strings.Contains(out.String(), "names file") {
			t.Errorf("%v: exit %d, want not ready:\n%s", args, code, out.String())
		}
	}
}

// TestAnApplyReadsTheNamesListFirst: a run with --apply whose list cannot be
// read writes nothing; where the list goes after a write, the answer says the
// change may have been made.
//
// Risk: a script runs again what was done. Planted: the list read at the end
// alone.
func TestAnApplyReadsTheNamesListFirst(t *testing.T) {
	t.Parallel()
	module := []byte("\x00asm\x01\x00\x00\x00standin")
	manifest := toolManifest(module)
	for list, wrote := range map[string]bool{"(\n": false, "zorbquux\n": true} {
		j := newJournal(t, nil, "plugin", "approve", "helper", "--apply", "--json")
		sum := seedPlugin(j, manifest, module)
		j.p.Args = []string{"plugin", "approve", "helper", "--apply", "--json", "--digest", string(sum)}
		j.sc.out.SeedOutside(namesAt(), list)
		j.p.Config.NamesFile = namesAt()
		var out strings.Builder
		j.p.Stdout = &out
		code := j.run()
		ok, err := j.p.World.Trust.Approved(t.Context(), sum)
		if err != nil || ok != wrote || (code == exit.Done) != wrote {
			t.Errorf("list %q: exit %d, approved %v, %v:\n%s", list, code, ok, err, out.String())
		}
		if !wrote && (strings.Contains(out.String(), "may have been made") || !strings.Contains(out.String(), "nothing was written")) {
			t.Error(out.String())
		}
	}
	j := newJournal(t, nil, "check")
	j.sc.out.SeedOutside(namesAt(), "(\n")
	j.p.Config.NamesFile = namesAt()
	var out strings.Builder
	j.p.Stdout = &out
	s := &session{p: j.p, json: true, applied: true}
	s.document(model.QueryDoc{Command: "zorbquux"})
	if got := out.String(); !strings.Contains(got, `"apply": true`) || !strings.Contains(got, "may have been made") || strings.Contains(got, "zorbquux") {
		t.Error(got)
	}
}

// TestAnUnreadableNamesListStopsNeitherRecoveryNorTheScreen: journal recover
// puts the files back with a list that cannot be read, and a run that answers
// on the screen is not stopped for it.
//
// Risk: an interrupted run stays half written until a list is mended. Planted:
// listFirst over every run with --apply.
func TestAnUnreadableNamesListStopsNeitherRecoveryNorTheScreen(t *testing.T) {
	t.Parallel()
	for _, more := range [][]string{nil, {"--json"}} {
		j := newJournal(t, map[string]string{"a.txt": "old"}, append([]string{"journal", "recover", "--apply"}, more...)...)
		j.openRun()
		j.sc.out.SeedOutside(namesAt(), "(\n")
		j.p.Config.NamesFile = namesAt()
		var out strings.Builder
		j.p.Stdout = &out
		code := j.run()
		if _, made := j.sc.out.File(j.root, "b.txt"); j.file("a.txt") != "old" || made {
			t.Errorf("%v: exit %d, not put back: %s%s", more, code, out.String(), j.sc.output())
		}
	}
	module := []byte("\x00asm\x01\x00\x00\x00standin")
	j := newJournal(t, nil, "plugin", "approve", "helper", "--apply")
	sum := seedPlugin(j, toolManifest(module), module)
	j.p.Args = []string{"plugin", "approve", "helper", "--apply", "--digest", string(sum)}
	j.sc.out.SeedOutside(namesAt(), "(\n")
	j.p.Config.NamesFile = namesAt()
	code := j.run()
	if ok, err := j.p.World.Trust.Approved(t.Context(), sum); err != nil || !ok {
		t.Errorf("the screen: exit %d, approved %v, %v:\n%s", code, ok, err, j.sc.output())
	}
}
