package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// namesCode is a plugin whose manifest says that its tool runs configs as code.
func namesCode(configs ...string) func(*plugin.Tool) {
	return func(m *plugin.Tool) { m.CodeConfigs = append([]string{}, configs...) }
}

// TestARecordWeighsItsFixturesByTheNamesTheManifestGives: a fixture with the
// name of a config file the manifest says the tool runs as code is recorded at
// the sandboxed level, in whatever folder it lies and in whatever case it is
// spelled, and a folder that reached only isolated refuses the step; a source
// file, a data config and a name that only holds a listed one stay isolated,
// so an ordinary recording runs on every machine. A name no system holds alike
// cannot be told from a listed one, so it is recorded sandboxed. The plants are
// the configs weighed alone, the whole path compared in place of the name, and
// a comparison of bytes. Risk: a recording whose tool runs a file of the
// project below the level that file is held to.
func TestARecordWeighsItsFixturesByTheNamesTheManifestGives(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		configs, fixtures []string
		reached, level    model.Level
		refused           bool
	}{
		"a code config below a folder, sandbox available": {nil, []string{"sub/eslint.config.js"}, model.Sandboxed, model.Sandboxed, false},
		"a code config below a folder, only isolated":     {nil, []string{"sub/eslint.config.js"}, model.Isolated, model.Sandboxed, true},
		"a code config at the top, only isolated":         {nil, []string{"eslint.config.js"}, model.Isolated, model.Sandboxed, true},
		"a code config in another case":                   {nil, []string{"sub/ESLint.Config.js"}, model.Isolated, model.Sandboxed, true},
		"a code config after a source file":               {nil, []string{"src/a.js", "sub/eslint.config.js"}, model.Isolated, model.Sandboxed, true},
		"a code config beside a data config":              {[]string{"a.json"}, []string{"sub/eslint.config.js"}, model.Isolated, model.Sandboxed, true},
		"a name no system holds alike":                    {nil, []string{"sub/eslint.config.js."}, model.Isolated, model.Sandboxed, true},
		"a source file":                                   {nil, []string{"src/a.js"}, model.Isolated, model.Isolated, false},
		"a data file":                                     {[]string{"a.json"}, []string{"sub/b.json"}, model.Isolated, model.Isolated, false},
		"a name that holds a listed one":                  {nil, []string{"src/my.eslint.config.js"}, model.Isolated, model.Isolated, false},
		"a folder of a listed name":                       {nil, []string{"eslint.config.js/a.js"}, model.Isolated, model.Isolated, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := recordWorld(t, listsT, namesCode("eslint.config.js", ".eslintrc.js"))
			w.SeedStep("t", plugin.Result{Kind: plugin.KindRun, Exit: new(0), Cut: new(false), Files: []plugin.File{}, Stdout: &plugin.Bytes{Text: new("")}, Stderr: &plugin.Bytes{Text: new("")}})
			files := map[string]string{}
			for _, f := range slices.Concat(tc.configs, tc.fixtures) {
				files[f] = "{}\n"
			}
			w.Seed("/repo", files)
			ports := w.Ports()
			sb := &scriptedSandbox{level: tc.reached}
			ports.Sandbox = sb
			_, ref, err := coreapi.PluginRecord(t.Context(), ports, coreapi.PluginRecordAsk{
				Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: "/repo/author/p/1.0.0",
				Op: "findings", Apply: true, Config: tc.configs, Fixtures: tc.fixtures,
			})
			if err != nil {
				t.Fatalf("PluginRecord: %v", err)
			}
			if len(sb.prepared) != 1 || sb.prepared[0].Level != tc.level {
				t.Errorf("prepared %+v, want one folder at %s", sb.prepared, tc.level)
			}
			if refused := ref != nil && strings.Contains(ref.Observed(), "scratch folder reached isolated"); refused != tc.refused || (ref != nil) != tc.refused {
				t.Errorf("refusal = %+v, want the step refused for its level: %v", ref, tc.refused)
			}
		})
	}
}

// TestARecordOnAMachineWithNoSandboxNamesTheFixtureThatAsksForIt: where the
// sandboxed level cannot be had, the recording ends before any step and says
// which fixture asks for it, with the host's own words, which name the setting.
// Risk: a person told of a setting, and not of the file it is for.
func TestARecordOnAMachineWithNoSandboxNamesTheFixtureThatAsksForIt(t *testing.T) {
	t.Parallel()
	w, root := recordWorld(t, listsT, namesCode("eslint.config.js"))
	w.Seed("/repo", map[string]string{"sub/eslint.config.js": "", "src/a.js": ""})
	w.SandboxMissing(model.Sandboxed)
	ch, _, err := coreapi.PluginRecord(t.Context(), w.Ports(), coreapi.PluginRecordAsk{
		Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: "/repo/author/p/1.0.0",
		Op: "findings", Apply: true, Fixtures: []string{"src/a.js", "sub/eslint.config.js"},
	})
	if ch != nil || err == nil || !strings.Contains(err.Error(), "the fixture sub/eslint.config.js") || !strings.Contains(err.Error(), "no sandboxed level here") {
		t.Errorf("PluginRecord = %v, %v; want the end that names sub/eslint.config.js and the host's reason", ch, err)
	}
}

// TestARecordSaysWhereItsFixturesWereNotWeighed: the plan of a recording with
// a fixture, shown or applied, has one line that says the plugin does not name
// its config files where the manifest leaves the names out, and has none where
// it gives them, also as an empty list, or where there is no fixture. The
// recording runs either way. Risk: a person who takes a recording of a plugin
// that says nothing for one that was weighed.
func TestARecordSaysWhereItsFixturesWereNotWeighed(t *testing.T) {
	t.Parallel()
	const line = "the plugin does not name the config files its tool runs as code, so the fixtures were not weighed"
	silent := func(*plugin.Tool) {}
	for name, tc := range map[string]struct {
		facts    func(*plugin.Tool)
		fixtures []string
		want     int
	}{
		"no names given":              {silent, []string{"src/a.js", "src/b.js"}, 1},
		"no names given, no fixture":  {silent, nil, 0},
		"names given":                 {namesCode("eslint.config.js"), []string{"src/a.js"}, 0},
		"the empty list, so none are": {namesCode(), []string{"src/a.js"}, 0},
	} {
		for _, apply := range []bool{false, true} {
			w, root := recordWorld(t, listsT, tc.facts)
			w.SeedStep("t", plugin.Result{Kind: plugin.KindRun, Exit: new(0), Cut: new(false), Files: []plugin.File{}, Stdout: &plugin.Bytes{Text: new("")}, Stderr: &plugin.Bytes{Text: new("")}})
			w.Seed("/repo", map[string]string{"src/a.js": "", "src/b.js": ""})
			ch, ref, err := coreapi.PluginRecord(t.Context(), w.Ports(), coreapi.PluginRecordAsk{
				Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: "/repo/author/p/1.0.0",
				Op: "findings", Apply: apply, Fixtures: tc.fixtures,
			})
			if err != nil || ref != nil {
				t.Errorf("%s, applied %v: %+v, %v; want the recording to run", name, apply, ref, err)
				continue
			}
			out, ok := ch.Preview(t.Context())
			got := 0
			for _, s := range out.Plan.Sections {
				for _, l := range s.Lines {
					if l == line {
						got++
					}
				}
			}
			if !ok || got != tc.want {
				t.Errorf("%s, applied %v: the plan %+v says it %d times, want %d", name, apply, out.Plan.Sections, got, tc.want)
			}
		}
	}
}
