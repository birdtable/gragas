package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestPluginTestJudgesABuildAsAProjectDoes: a build case's answer is held to
// what init, upgrade, preset and check hold a build to, in the refusal's own
// words. Risk: a plugin that passes every case and whose build no project
// takes.
func TestPluginTestJudgesABuildAsAProjectDoes(t *testing.T) {
	t.Parallel()
	answer := func(path, target string) string {
		return `{"ok":{"files":[{"folder":"","path":"` + path + `","role":"built","text":"gragas\n"}],"requires":[],` +
			`"lines":[{"at":"/extends","file":"tool.json","folder":"","form":"string","target":"` + target + `"}],"not_done":[]}}`
	}
	const home = "./.gragas/presets/lint-a/"
	const block = `, "build": {"names": ["a.conf"], "inputs": [], "mark": true}`
	for _, c := range []struct {
		name, build, response, said string
	}{
		{name: "an answer a project takes", build: block, response: answer("a.conf", home+"a.conf")},
		{name: "a file no pattern of build.names matches", build: block, response: answer("b.conf", home+"b.conf"), said: "matches no pattern of the manifest's build.names"},
		{name: "a line that names a file the answer does not hold", build: block, response: answer("a.conf", home+"gone.conf"), said: "to a file of the role built in this answer"},
		{name: "a manifest that provides build and has no build block", response: answer("a.conf", home+"a.conf"), said: "the manifest names no build, so there is no file to write"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := pluginBundle()
			f["plugin.json"] = strings.Replace(f["plugin.json"], `"provides": ["entries", "plan"]`,
				`"provides": ["entries", "plan", "build"]`+c.build, 1)
			f["testdata/cases/4-build/request.json"] = buildRequest
			f["testdata/cases/4-build/response.json"] = c.response
			got, _ := pluginRun(t, f, pluginModule(t, f, nil))
			for _, check := range got.Checks {
				if check.N != 9 {
					continue
				}
				said := strings.Join(check.What, "\n")
				want := model.CheckPassed
				if c.said != "" {
					want = model.CheckFailed
				}
				if check.Status != want || !strings.Contains(said, c.said) {
					t.Errorf("C9 is %s %q, want it to say %q", check.Status, said, c.said)
				}
			}
		})
	}
}
