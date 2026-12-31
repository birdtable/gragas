package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestInitBuildsWithTheProjectsOwnRules: init over a kept pin that names a
// folder of own rules builds the placed files with them, and check is green on
// what init wrote. Risk: the first files a project gets lack what it set
// itself.
func TestInitBuildsWithTheProjectsOwnRules(t *testing.T) {
	t.Parallel()
	l := levelledWorld(t)
	first := l.w.Seed("proj", gitDir())
	l.host(first)
	l.apply(t, first)
	pin, _ := l.w.File(first, ".gragas/pin.json")
	own := followedBook(t)
	own.Structure.Layers = nil
	rule := own.Rules[0]
	rule.ID, rule.Status = "acme.errors.1", model.Active
	rule.Bindings = []model.Binding{{Tool: "standin", Target: model.TargetSource, Key: "own-limit", Value: 7, Severity: model.SeverityError, Pair: 1}}
	rule.Pairs = []model.Pair{{Number: 1, Target: model.TargetSource}}
	own.Rules = []model.Rule{rule}
	files := map[string]string{
		"own/rulebook.json":                  releaseJSON(bookText(t, own)),
		"own/pairs/acme.errors.1/1/good.txt": "good\n",
		"own/pairs/acme.errors.1/1/bad.txt":  "bad\n",
		".gragas/pin.json":                   strings.Replace(pin, `"tags":`, `"own":"own","name":"acme","tags":`, 1),
		".git":                               "gitdir: elsewhere\n",
	}
	kept := l.w.Seed("kept", files)
	l.host(kept)
	l.built = nil
	l.apply(t, kept)
	if !slices.ContainsFunc(l.built, func(in plugin.BuildRequest) bool {
		return slices.ContainsFunc(in.Packages, func(p plugin.BuildPackage) bool {
			return slices.ContainsFunc(p.Entries, func(e plugin.BuildEntry) bool { return e.Key == "own-limit" })
		})
	}) {
		t.Errorf("init built without the own rule: %+v", l.built)
	}
}
