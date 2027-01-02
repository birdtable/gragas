package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestALockedFileThatWasNotHeldEndsTheRunNotReady: a file the lock names below
// .gragas/presets/ that the run could not hold to the release ends it "not
// ready", with no finding of the file and one row of its tool, whether or not a
// rule of the tool is bound.
//
// Risk: a run stays green over a placed file nobody looked at.
func TestALockedFileThatWasNotHeldEndsTheRunNotReady(t *testing.T) {
	t.Parallel()
	bound := boundStandin(t)
	quiet := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := readsPlaced(w, root)
		w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
		return p
	}
	noAnswer := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := quiet(w, root)
		p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
			return plugin.BuildResponse{}, errors.New("no answer")
		}
		return p
	}
	// a build that refuses leaves a finding of the settings, which fails the run
	refused := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := quiet(w, root)
		p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
			return plugin.BuildResponse{}, &plugin.CallError{Code: plugin.CodeRefused, Message: "a would be off"}
		}
		return p
	}
	// a build whose line is not served in a folder leaves a finding too
	unserved := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := quiet(w, root)
		build := p.OnBuild
		p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			got, err := build(in)
			got.Lines = []plugin.AddLine{{File: "app.cfg", At: "/extends", Form: plugin.LineFormString, Target: "./.gragas/presets/standin/standin.conf"}}
			return got, err
		}
		return p
	}
	// the release ships a plugin for another tool and lists no file it places,
	// so none of the placed files is held to it
	faulty := func(in *placedProject) {
		in.install = quiet
		in.shipped = func(tree map[string]string) { shipsPlugin(t, tree, "other", places, mergesOwn()...) }
	}
	const placed, byHand = ".gragas/presets/standin/standin.conf", ".gragas/presets/standin/zz.conf"
	for name, c := range map[string]struct {
		in      placedProject
		faulted bool
		word    model.Word
		tool    string // the tool of the one row that ends the run
		says    []string
		silent  string // what the row does not say
	}{
		"every build answers":                         {in: placedProject{install: quiet}, word: model.Done},
		"no answer, and the lock holds no such file":  {in: placedProject{install: noAnswer, bare: true, gone: true}, word: model.Done},
		"the build refuses":                           {in: placedProject{install: refused}, word: model.Findings},
		"the tool is not served in a folder":          {in: placedProject{install: unserved, folder: "svc"}, word: model.Findings},
		"no answer, one file":                         {in: placedProject{install: noAnswer, bare: true, byHand: byHand}, word: model.NotReady, tool: "standin", says: []string{"no answer", byHand + " the lock holds was not held"}},
		"no answer, two files":                        {in: placedProject{install: noAnswer, byHand: byHand}, word: model.NotReady, tool: "standin", says: []string{placed + " and 1 more the lock holds were not held"}},
		"no answer, a must rule bound":                {in: placedProject{install: noAnswer, bundle: bound}, word: model.NotReady, tool: "standin", says: []string{"no answer"}, silent: "the lock holds"},
		"a faulty release":                            {faulted: true, word: model.NotReady, tool: "standin", says: []string{"presets/other/standin.conf", placed + " the lock holds was not held"}},
		"a faulty release, a must rule bound":         {in: placedProject{bundle: bound}, faulted: true, word: model.NotReady, tool: "standin", says: []string{placed + " the lock holds was not held"}},
		"a faulty release, a tool it does not know":   {in: placedProject{bare: true, byHand: ".gragas/presets/nobody/zz.conf"}, faulted: true, word: model.NotReady, tool: "nobody", says: []string{".gragas/presets/nobody/zz.conf the lock holds was not held"}},
		"a faulty release, and the lock holds no one": {in: placedProject{bare: true, gone: true}, faulted: true, word: model.Done},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := c.in
			in.wrap = readsScratch
			in.own, in.manifest = weakerText+"\n", ownConfig()
			in.files = map[string]string{weakerFile: standinRow}
			if c.faulted {
				faulty(&in)
			}
			got, _, err := in.check(t)
			if err != nil {
				t.Fatal(err)
			}
			if got.Word() != c.word {
				t.Fatalf("ends %q, want %q; findings %+v, rows %+v", got.Word(), c.word, got.Findings, got.NotChecked)
			}
			if slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
				return strings.HasPrefix(f.File, ".gragas/presets/") && strings.HasSuffix(f.File, ".conf")
			}) {
				t.Errorf("a finding of a file nobody looked at: %+v", got.Findings)
			}
			if c.tool == "" {
				return
			}
			rows := got.Unjudged()
			if len(rows) != 1 || rows[0].Tool != c.tool {
				t.Fatalf("want one row of %s to end the run: %+v", c.tool, rows)
			}
			if c.silent != "" && strings.Contains(rows[0].Msg, c.silent) {
				t.Errorf("a row that ended the run already says %q: %s", c.silent, rows[0].Msg)
			}
			for _, want := range c.says {
				if !strings.Contains(rows[0].Msg, want) {
					t.Errorf("the row lacks %q: %s", want, rows[0].Msg)
				}
			}
		})
	}
}
