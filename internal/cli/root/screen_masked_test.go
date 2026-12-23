package root

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/spf13/cobra"
)

// TestAReportOnTheScreenHidesAListedName: the blocks and the lines a command
// hands over are drawn with each listed name hidden; what plugin approve draws
// is what a person approves, and is drawn whole. With a list that cannot be
// read nothing of the report is drawn and the run does not end done.
//
// Risk: a name a finding quotes is printed. Planted: the lead blocks handed to
// end as they came.
func TestAReportOnTheScreenHidesAListedName(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	lead := []model.Block{
		model.Heading{Text: "h " + name}, model.Reads{What: "r " + name},
		model.Table{Columns: []model.Column{{Title: "c " + name, Priority: 9}}, Rows: [][]string{{"cell " + name}}},
		model.List{Items: []string{"item " + name}}, model.Note{Text: "note " + name},
	}
	for what, tc := range map[string]struct {
		command     []string
		list        string
		said, drawn bool // whether the name is on the screen, and the blocks
		applied     bool
		word        model.Word
	}{
		"a report":                   {command: []string{"check"}, list: endingsList, drawn: true, word: model.Done},
		"an approval":                {command: []string{"plugin", "approve"}, list: endingsList, said: true, drawn: true, word: model.Done},
		"a list that cannot be read": {command: []string{"check"}, list: "(\n", word: model.NotReady},
		"a list gone after a write":  {command: []string{"cache", "clear"}, list: "(\n", applied: true, word: model.NotReady},
	} {
		j := newJournal(t, nil, "check")
		j.sc.out.SeedOutside(namesAt(), tc.list)
		j.p.Config.NamesFile = namesAt()
		running := &cobra.Command{Use: "gragas"}
		for _, use := range tc.command {
			c := &cobra.Command{Use: use}
			running.AddCommand(c)
			running = c
		}
		s := &session{p: j.p, running: running, applied: tc.applied}
		k := kitSession{s}
		k.Say("line " + name)
		code := k.End(kit.Ending{Word: model.Done, What: "read", Lead: lead})
		got := j.sc.output()
		drawn := strings.Contains(got, "cell ") || strings.Count(got, "<name>") == 6
		if strings.Contains(got, name) != tc.said || drawn != tc.drawn || code != codeOf(tc.word) {
			t.Errorf("%s: exit %d, want %d:\n%s", what, code, codeOf(tc.word), got)
		}
		if strings.Contains(got, "may have been made") != tc.applied {
			t.Errorf("%s: what a write says:\n%s", what, got)
		}
		if lead[0] != (model.Heading{Text: "h " + name}) || lead[3].(model.List).Items[0] != "item "+name {
			t.Errorf("%s: the command's own blocks were written over: %v", what, lead)
		}
	}
}

// TestSARIFHidesAListedName: the one document of a --sarif run says no listed
// name; with a list that cannot be read there is no document, the fault is said
// on standard error and the run does not end done.
//
// Risk: a log a code host shows holds a name. Planted: hidden looking at --json
// alone.
func TestSARIFHidesAListedName(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	for _, list := range []string{endingsList, "(\n"} {
		j := newJournal(t, nil, "check")
		j.sc.out.SeedOutside(namesAt(), list)
		j.p.Config.NamesFile = namesAt()
		var out strings.Builder
		j.p.Stdout = &out
		s := &session{p: j.p, sarif: true, running: &cobra.Command{Use: "gragas"}}
		k := kitSession{s}
		k.Encoded([]byte(`{"runs":[{"results":[{"message":{"text":"` + name + `"}}]}]}` + "\n"))
		code := k.End(kit.Ending{Word: model.Done, What: "read"})
		got := out.String()
		said := j.sc.output() + strings.Join(j.sc.diag.Said, "\n")
		if strings.Contains(got+said, name) {
			t.Errorf("list %q: the name is said: %s%s", list, got, said)
		}
		if list == endingsList {
			if !strings.Contains(got, `\u003cname\u003e`) || code != codeOf(model.Done) {
				t.Errorf("exit %d: %s", code, got)
			}
			continue
		}
		if got != "" || code != codeOf(model.NotReady) || !strings.Contains(said, coreapi.Unshown) {
			t.Errorf("exit %d, stdout %q, said:\n%s", code, got, said)
		}
	}
}

// TestAListThatHidesNothingIsSaid: a names list that is set and is not there, or
// holds no name, is said once on standard error; one that names something, or
// none set, is not.
//
// Risk: a path mistyped in the setting hides nothing and nothing says so.
// Planted: the loader's notice dropped.
func TestAListThatHidesNothingIsSaid(t *testing.T) {
	t.Parallel()
	for what, tc := range map[string]struct {
		file, list string // the file that is set, and what /names holds
		said       int
	}{
		"not there": {file: "/absent", list: endingsList, said: 1},
		"no name":   {file: namesAt(), list: "\n", said: 1},
		"a name":    {file: namesAt(), list: endingsList},
		"none set":  {list: endingsList},
	} {
		j := newJournal(t, nil, "check")
		j.sc.out.SeedOutside(namesAt(), tc.list)
		j.p.Config.NamesFile = tc.file
		s := &session{p: j.p, running: &cobra.Command{Use: "gragas"}}
		s.end(ending{word: model.Done, what: "read"})
		s.end(ending{word: model.Done, what: "read"})
		if got := strings.Count(strings.Join(j.sc.diag.Said, "\n"), "names file"); got != tc.said {
			t.Errorf("%s: said %d times, want %d: %q", what, got, tc.said, j.sc.diag.Said)
		}
	}
}

// TestAListLineWithAnUnseenSignIsWarnedOfOnce: each line of the names list with
// a tab, or a space or sign that does not show, is said once on standard error
// by its number, under --json too, and nothing of it is said; the run ends as
// it would. A plain list is warned of by nothing.
//
// Risk: such a line finds nothing and nobody is told, or the warning tells
// the name.
func TestAListLineWithAnUnseenSignIsWarnedOfOnce(t *testing.T) {
	t.Parallel()
	for list, want := range map[string][]string{
		endingsList:                       nil,
		"plain\n\tzorb\nquux\t\nzo\trb\n": {"line 2 of", "line 3 of", "line 4 of"},
		"zo\u00a0rb\nplain\nqu\u200bux\n": {"line 1 of", "line 3 of"},
	} {
		for _, json := range []bool{false, true} {
			j := newJournal(t, nil, "check")
			j.sc.out.SeedOutside(namesAt(), list)
			j.p.Config.NamesFile = namesAt()
			s := &session{p: j.p, json: json, running: &cobra.Command{Use: "gragas"}}
			code := s.end(ending{word: model.Done, what: "read"})
			s.end(ending{word: model.Done, what: "read"})
			said := strings.Join(j.sc.diag.Said, "\n")
			if code != codeOf(model.Done) || strings.Count(said, "of the names file holds") != len(want) || strings.Count(said, ` write its escape, \uXXXX`) != len(want) || strings.Contains(said, "zo") || strings.Contains(said, "ux") {
				t.Errorf("list %q, json %v: exit %d, said %q; want %q, each once", list, json, code, j.sc.diag.Said, want)
			}
			for _, w := range want {
				if strings.Count(said, w) != 1 {
					t.Errorf("list %q, json %v: %q is not said once: %q", list, json, w, j.sc.diag.Said)
				}
			}
		}
	}
}

// TestAPresetReportHidesAListedName: what preset --check draws of a file that
// differs, its first differing line with it, is a report, and each listed name
// in it is hidden.
//
// Risk: a line of the project's own file is printed with a name in it.
// Planted: the lead blocks handed to end.
func TestAPresetReportHidesAListedName(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	j := newJournal(t, nil, "check")
	j.sc.out.SeedOutside(namesAt(), endingsList)
	j.p.Config.NamesFile = namesAt()
	s := &session{p: j.p, running: &cobra.Command{Use: "gragas"}}
	s.presetChecked(coreapi.PresetReport{Notes: []string{"note " + name}, Files: []coreapi.PresetFileState{
		{Path: "a/" + name, State: coreapi.PresetDiffers, First: "line " + name},
		{Path: "b", State: coreapi.PresetDropped, First: "dropped " + name},
	}}, "release 1")
	if got := j.sc.output(); strings.Contains(got, name) || strings.Count(got, "<name>") != 3 {
		t.Errorf("the report:\n%s", got)
	}
}

// TestStandardErrorHidesAListedName: a line on standard error is said with each
// listed name hidden; where the list cannot be read one line of ours stands for
// it, naming the setting, and the exit code is the failure's own.
//
// Risk: an error's words hold a path with a name in it. Planted: the lines said
// as they came.
func TestStandardErrorHidesAListedName(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	for list, want := range map[string]string{endingsList: "<name>", "(\n": coreapi.Unshown} {
		j := newJournal(t, nil, "check")
		j.sc.out.SeedOutside(namesAt(), list)
		j.p.Config.NamesFile = namesAt()
		s := &session{p: j.p, running: &cobra.Command{Use: "gragas"}}
		code := s.die("no such folder: a/%s", name)
		s.warn("left as it was: %s", name)
		kitSession{s}.Aside("refused: " + name)
		s.sayAside([]string{"at a/" + name})
		said := strings.Join(j.sc.diag.Said, "\n")
		if strings.Contains(said, name) || strings.Count(said, want) != 4 || code != codeOf(model.Failed) {
			t.Errorf("list %q: exit %d, said:\n%s", list, code, said)
		}
	}
}

// TestAReleaseAndACrashHideAListedName: what release draws, its refused list
// with it, and what a usage error and a panic say, hold no listed name.
//
// Risk: a cause that quotes a row of the book is printed. Planted: release's
// lead blocks handed to end.
func TestAReleaseAndACrashHideAListedName(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	for what, run := range map[string]func(*session){
		"a release refused": func(s *session) {
			s.releaseEnded(t.Context(), &cobra.Command{Use: "release"}, s.p.World, model.ReleaseRequest{Releases: "r"},
				coreapi.ReleasePlan{Refused: []model.BundleRefusal{{Subject: "a/" + name, Why: "holds " + name}}})
		},
		"a usage error": func(s *session) {
			s.errorHandler(&cobra.Command{Use: "gragas"}, []string{name})(nil, errors.New(`unknown command "`+name+`" for "gragas"`))
		},
		"a cause": func(s *session) {
			s.diag("error: ", errorLines(fmt.Errorf("write a/%s: %w", name, errors.New("full")))...)
		},
		"a panic": func(s *session) {
			s.crashed(t.Context(), "boom "+name, []byte("at a/"+name+"\n"), nil, nil)
		},
	} {
		j := newJournal(t, nil, "check")
		j.sc.out.SeedOutside(namesAt(), endingsList)
		j.p.Config.NamesFile = namesAt()
		s := &session{p: j.p, running: &cobra.Command{Use: "gragas"}, rec: &recorder{}}
		run(s)
		said := j.sc.output() + strings.Join(j.sc.diag.Said, "\n")
		if strings.Contains(said, name) || !strings.Contains(said, "<name>") {
			t.Errorf("%s said:\n%s", what, said)
		}
	}
}

// TestAnApprovalIsSaidWhole: what plugin approve draws, and the words it ends
// done on, are what a person approves and the line that approves it, so no word
// of them is replaced. A refusal or a failure of it is masked as any other, and
// so is what the run keeps of the ending.
//
// Risk: a person approves a digest or a name other than the one they read.
// Planted: the ending masked as every other is; every ending of approve whole.
func TestAnApprovalIsSaidWhole(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	for what, tc := range map[string]struct {
		word  model.Word
		whole bool
	}{
		"done":      {word: model.Done, whole: true},
		"a refusal": {word: model.Refused},
		"a failure": {word: model.Failed},
	} {
		j := newJournal(t, nil, "check")
		j.sc.out.SeedOutside(namesAt(), endingsList)
		j.p.Config.NamesFile = namesAt()
		root := &cobra.Command{Use: "gragas"}
		group := &cobra.Command{Use: "plugin"}
		approve := &cobra.Command{Use: "approve"}
		root.AddCommand(group)
		group.AddCommand(approve)
		s := &session{p: j.p, running: approve}
		s.reported(ending{word: tc.word, what: name + "@1 is not approved", next: "gragas plugin approve " + name + "@1"},
			model.Note{Text: "asks " + name})
		want := 1 // the block
		if tc.whole {
			want = 3
		}
		if got := j.sc.output(); strings.Count(got, name) != want {
			t.Errorf("%s: the screen:\n%s", what, got)
		}
		if strings.Contains(s.ended.what+s.ended.next, name) {
			t.Errorf("%s: the run keeps %q, %q", what, s.ended.what, s.ended.next)
		}
	}
}

// TestARestoreWithAListedPathPrintsNoLine: a line to paste with <name> in it
// names no file, so where a kept path holds a listed name no line is printed
// and the run does not end done. With no list the lines are whole.
//
// Risk: a person told the run is put back pastes a line that does nothing, or
// that a shell reads as a redirection.
func TestARestoreWithAListedPathPrintsNoLine(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	for what, tc := range map[string]struct {
		args    []string
		list    bool
		refused bool
		created bool // the run made the file, so the step is said in words
	}{
		"a listed path":                {list: true, refused: true},
		"a listed path, as json":       {args: []string{"--json"}, list: true, refused: true},
		"a listed path, said in words": {list: true, refused: true, created: true},
		"no list":                      {},
		"no list, said in words":       {created: true},
	} {
		files := map[string]string{name + ".txt": "old"}
		if tc.created {
			files = nil
		}
		j := newJournal(t, files, append([]string{"journal", "restore", "r1"}, tc.args...)...)
		j.begin("r1", "done", clock-300, put(name+".txt", "new"))
		j.plant("r1")
		if tc.list {
			j.sc.out.SeedOutside(namesAt(), endingsList)
			j.p.Config.NamesFile = namesAt()
		}
		var doc strings.Builder
		j.p.Stdout = &doc
		code := j.run()
		got := j.sc.output() + doc.String()
		if (code == exit.Refused) != tc.refused || strings.Contains(got, "cp ") != (!tc.refused && !tc.created) {
			t.Errorf("%s: exit %d:\n%s", what, code, got)
		}
		if tc.refused && (strings.Contains(got, name+".txt") || strings.Contains(got, "<name>.txt") || !strings.Contains(got, "without that list")) {
			t.Errorf("%s: a word of the path is shown:\n%s", what, got)
		}
	}
}

// TestALineToTypeWithAListedNameIsNotShown: an ending's next line that holds a
// listed name is not given with <name> in it, which no shell would run as
// meant. The sentence says so and the ending's word stays; a word that cannot
// end without a line gets the command's help.
//
// Risk: a person or a script runs a line that names no real file.
func TestALineToTypeWithAListedNameIsNotShown(t *testing.T) {
	t.Parallel()
	for what, tc := range map[string]struct {
		word  model.Word
		next  string
		help  bool
		kept  bool
		prose bool
	}{
		"a dry run":                 {word: model.Declined, next: "gragas release --apply zorbquux", help: true},
		"a done run":                {word: model.Done, next: "git push origin zorbquux-1", help: true},
		"a line with no name stays": {word: model.Declined, next: "gragas release --apply", kept: true},
		"advice keeps the mask":     {word: model.Refused, next: "ask the maintainer of zorbquux to mend it", prose: true},
	} {
		j := newJournal(t, nil, "check")
		j.sc.out.SeedOutside(namesAt(), endingsList)
		j.p.Config.NamesFile = namesAt()
		s := &session{p: j.p}
		s.reported(ending{word: tc.word, what: "nothing was changed", next: tc.next, prose: tc.prose})
		got := j.sc.output()
		if j.sc.closing() != tc.word || strings.Contains(got, "<name>") != tc.prose ||
			strings.Contains(got, "not given") == (tc.kept || tc.prose) || strings.Contains(got, "gragas --help") != tc.help ||
			strings.Contains(got, "--apply") != tc.kept {
			t.Errorf("%s:\n%s", what, got)
		}
	}
}

// TestAKeptCommandIsShownWithoutItsListedName: a run's record keeps its command
// as it was typed, and journal list and journal recover show it with each
// listed name hidden, on the screen and in --json.
//
// Risk: a name typed once is said again by every later listing.
func TestAKeptCommandIsShownWithoutItsListedName(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	for what, args := range map[string][]string{
		"list":            {"journal", "list"},
		"list, as json":   {"journal", "list", "--json"},
		"recover":         {"journal", "recover"},
		"recover as json": {"journal", "recover", "--json"},
	} {
		j := newJournal(t, map[string]string{"a.txt": "old"}, args...)
		extra, err := coreapi.ExtraBytes(model.RunExtra{Command: "gragas gen " + name + " --apply", Plan: dig("p"), Engine: "t"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := j.p.World.FileJournal.Begin(j.root, "r1", extra); err != nil {
			t.Fatal(err)
		}
		j.sc.out.SeedOutside(namesAt(), endingsList)
		j.p.Config.NamesFile = namesAt()
		var doc strings.Builder
		j.p.Stdout = &doc
		j.run()
		if got := j.sc.output() + doc.String(); strings.Contains(got, name) || !strings.Contains(got, "<name>") && !strings.Contains(got, `\u003cname\u003e`) {
			t.Errorf("%s:\n%s", what, got)
		}
	}
}
