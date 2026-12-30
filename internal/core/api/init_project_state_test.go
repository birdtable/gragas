package coreapi_test

import (
	"cmp"
	"strings"
	"sync"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	initState = ".gragas/state.json"
	// otherList is the list of a source init is not asked for, with an archive.
	otherList = `{"archived":{"date":"2026-11-02","successor":"https://example.com/next.git"},"read":"2026-11-03","releases":["0.1.0"],"source":"https://example.com/other.git"}`
	foundTool = `"tools":[{"name":"standin","tested":true,"version":"1.2.3"}]`
	// earlierState is a state file of an earlier day.
	earlierState = `{"format":2,` + foundTool + `,"withdrawn":[` + otherList + `]}` + "\n"
	// keeps080 is a state file that holds listOf080 as read today.
	keeps080 = `{"format":2,"withdrawn":[{"read":"2026-12-08","releases":["0.8.0"],"source":"` + bookFrom + `"}]}` + "\n"
	// noneWithdrawn is a list that names no release.
	noneWithdrawn = "format: 1\nwithdrawn: []\n"
)

// withState is the world of projectInitWorld with the source's list given, and
// text for the state file of a project that has no pin and no lock. Git tracks
// the paths given.
func withState(t *testing.T, list, text string, tracks ...string) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	w, _, f := projectInitWorld(t, followed(t))
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(list))
	root := w.Seed("anew", map[string]string{initState: text})
	index := map[string]string{}
	for _, file := range tracks {
		index[file] = text
	}
	w.SeedRepo(root, porttest.Repo{Index: index})
	f.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	return w, root, f
}

// stateChange is the change of the state file in the plan of out.
func stateChange(out coreapi.Outcome) (model.Change, bool) {
	for _, c := range out.Plan.Delta.Changes {
		if c.Entity == "file:"+initState {
			return c, true
		}
	}
	return model.Change{}, false
}

// TestAStateFileMakesNoProject: a folder with a state file and neither a pin
// nor a lock is set up. The file takes the list read and keeps the tools found
// and the list and the archive of another source, and the plan says what it held.
//
// Risk: init refuses each folder a check once ran in, or drops an archive this
// machine keeps.
func TestAStateFileMakesNoProject(t *testing.T) {
	t.Parallel()
	w, root, f := withState(t, listOf080, earlierState)
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("ends %s, %v", out.Word, out.Cause)
	}
	state, _ := w.File(root, initState)
	for _, want := range []string{otherList, foundTool, `"0.8.0"`, `"2026-12-08"`} {
		if !strings.Contains(state, want) {
			t.Errorf("the state file holds\n%s\nwant %s in it", state, want)
		}
	}
	c, ok := stateChange(out)
	const tools = "what gragas found of this machine's tools"
	if want := tools + "; the withdrawn list as read on 2026-12-08: withdrawn 0.8.0"; !ok || c.Before != tools || c.After != want {
		t.Errorf("the plan says %q, then %q; want %q, then %q", c.Before, c.After, tools, want)
	}
}

// TestInitLeavesAStateFileItHasNothingFor: where the list was not read, where
// git tracks the file, where git cannot be asked, and where the file says the
// same already, the project is set up, the file stays byte for byte and the
// plan does not name it. A file git tracks holds the list to nothing: one
// that keeps a release the list does not name stops no run.
//
// Risk: a source out of reach empties the file, or a file that is not this
// machine's sends its reader to the rulebook's maintainer.
func TestInitLeavesAStateFileItHasNothingFor(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		list   string
		state  string
		tracks []string
		change func(*porttest.World, *coreapi.ProjectInit)
	}{
		"the source out of reach":             {state: earlierState, change: func(w *porttest.World, _ *coreapi.ProjectInit) { w.Unreachable(bookFrom) }},
		"a damaged file, source out of reach": {state: "{", change: func(w *porttest.World, _ *coreapi.ProjectInit) { w.Unreachable(bookFrom) }},
		"git tracks it":                       {state: earlierState, tracks: []string{initState}},
		"no git to ask":                       {state: earlierState, change: func(_ *porttest.World, f *coreapi.ProjectInit) { f.OpenHistory = nil }},
		"git tracks it, a release dropped":    {list: noneWithdrawn, state: keeps080, tracks: []string{initState}},
		"it holds the list as read today":     {state: keeps080},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := withState(t, cmp.Or(c.list, listOf080), c.state, c.tracks...)
			if c.change != nil {
				c.change(w, &f)
			}
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if out.Word != model.Done {
				t.Fatalf("ends %s, %v", out.Word, out.Cause)
			}
			if _, ok := w.File(root, ".gragas/pin.json"); !ok {
				t.Error("no pin was written")
			}
			if state, _ := w.File(root, initState); state != c.state {
				t.Errorf("the state file holds\n%s\nwant it left as\n%s", state, c.state)
			}
			if c, ok := stateChange(out); ok {
				t.Errorf("the plan names the state file: %+v", c)
			}
		})
	}
}

// TestInitWritesADamagedStateFileWhole: a state file that does not parse holds
// nothing, as fetch reads it, so the list read is written in its place.
//
// Risk: a damaged file stops init, or stays damaged after it.
func TestInitWritesADamagedStateFileWhole(t *testing.T) {
	t.Parallel()
	w, root, f := withState(t, listOf080, "{")
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("ends %s, %v", out.Word, out.Cause)
	}
	if state, _ := w.File(root, initState); !strings.HasPrefix(state, `{"format":2,`) || !strings.Contains(state, `"0.8.0"`) {
		t.Errorf("the state file holds %q, want the list read", state)
	}
}

// TestInitWritesNothingOverAStateFileThatStopsIt: a list that drops the archive
// or a release the file keeps is refused, with no git to ask too, and a file in
// a newer format is not ready. Neither writes a file.
//
// Risk: a project set up anew forgets what a list once said.
func TestInitWritesNothingOverAStateFileThatStopsIt(t *testing.T) {
	t.Parallel()
	const own = `{"format":2,"withdrawn":[{"archived":{"date":"2026-12-02","successor":"https://example.com/next.git"},"read":"2026-12-03","releases":["0.8.0"],"source":"` + bookFrom + `"}]}` + "\n"
	for name, c := range map[string]struct {
		list, state string
		noGit       bool
		word        model.Word
	}{
		"the archive dropped":              {list: listOf080, state: own, word: model.Refused},
		"a release dropped":                {list: noneWithdrawn, state: strings.Replace(own, `"archived":{"date":"2026-12-02","successor":"https://example.com/next.git"},`, "", 1), word: model.Refused},
		"a release dropped, no git to ask": {list: noneWithdrawn, state: keeps080, noGit: true, word: model.Refused},
		"a newer format":                   {list: listOf080, state: `{"format":99}` + "\n", word: model.NotReady},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := withState(t, c.list, c.state)
			if c.noGit {
				f.OpenHistory = nil
			}
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if out.Word != c.word {
				t.Errorf("ends %s, %v; want %s", out.Word, out.Cause, c.word)
			}
			for _, file := range filesOf(t, w, root) {
				if file != initState {
					t.Errorf("init wrote %s", file)
				}
			}
			if state, _ := w.File(root, initState); state != c.state {
				t.Errorf("the state file holds\n%s\nwant\n%s", state, c.state)
			}
		})
	}
}

// TestAPinAndALockAreAlreadyThereWhateverTheStateFileSays: over the pin and the
// lock init would write, a run changes nothing, with another state file beside
// them or with none, and writes none.
//
// Risk: a second init refused once a check has run.
func TestAPinAndALockAreAlreadyThereWhateverTheStateFileSays(t *testing.T) {
	t.Parallel()
	for name, state := range map[string]string{"another state file": earlierState, "none": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := withState(t, listOf080, earlierState)
			if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("ends %s, %v", out.Word, out.Cause)
			}
			writer, err := w.Ports().Writer, error(nil)
			if state == "" {
				err = writer.Remove(root, initState)
			} else {
				err = writer.Replace(root, initState, []byte(state))
			}
			if err != nil {
				t.Fatal(err)
			}
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if out.Word != model.Done || !out.Nothing {
				t.Errorf("a second init ends %s, nothing to do %t, %v", out.Word, out.Nothing, out.Cause)
			}
			if now, _ := w.File(root, initState); now != state {
				t.Errorf("the state file holds\n%s\nwant\n%s", now, state)
			}
		})
	}
}

// writtenOnce is a tree whose state file another command writes right after it
// is first read.
type writtenOnce struct {
	port.Tree
	once  *sync.Once
	write func()
}

func (w writtenOnce) Read(root model.Root, name string) ([]byte, error) {
	b, err := w.Tree.Read(root, name)
	if name == initState {
		w.once.Do(w.write)
	}
	return b, err
}

// TestInitLosesNoStateFileWrittenWhileItPlans: a check that writes the state
// file between init's two reads of it makes the plan stale: init writes nothing,
// and what the check wrote stays.
//
// Risk: the write is held to the bytes of one read and made from another's.
func TestInitLosesNoStateFileWrittenWhileItPlans(t *testing.T) {
	t.Parallel()
	const between = `{"format":2,` + foundTool + `}` + "\n"
	w, root, f := withState(t, listOf080, earlierState)
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	p := w.Ports()
	p.Tree = writtenOnce{Tree: p.Tree, once: &sync.Once{}, write: func() {
		if err := p.Writer.Replace(root, initState, []byte(between)); err != nil {
			t.Error(err)
		}
	}}
	const line = "gragas init --kind project"
	c, err := coreapi.InitProject(p, root, f, coreapi.Lines{Command: line, Applies: line + " --apply", Who: "gragas init"}, "run-1", "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	if out := c.Apply(t.Context(), ""); out.Word == model.Done {
		t.Errorf("init ends %s over a state file written since", out.Word)
	}
	if state, _ := w.File(root, initState); state != between {
		t.Errorf("the state file holds\n%s\nwant what was written between\n%s", state, between)
	}
	if _, ok := w.File(root, ".gragas/pin.json"); ok {
		t.Error("a pin was written")
	}
}
