package plugintest_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugintest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// printing is a plugin whose entries are what the recorded run printed, k of 1,
// whatever files it is given, as one whose tool prints its own config is.
func printing(t *testing.T) plugintest.Bundle {
	t.Helper()
	p := standin()
	p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		if in.Target != plugin.TargetSource || !inRange(in.ToolVersion) {
			return plugin.EntriesResponse{}, unsupported()
		}
		sev := plugin.Severity("error")
		return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true, Severity: &sev, Value: canonInt(1)}}}, nil
	}
	b := full()
	b.Plugin = opened(t, p)
	return b
}

// withPackage is b with a package app whose preset asks k of 2 and whose file
// says so, beside the root's.
func withPackage(t *testing.T, b plugintest.Bundle) plugintest.Bundle {
	t.Helper()
	const app = `{"folder":"app","entries":[{"key":"k","options":null,"rules":["r"],"severity":"error","target":"source","trial":false,"value":2,"files":[],"exempt":[]}],"tags":[]}`
	for i, c := range b.Cases {
		if c.Name != "7-build" {
			continue
		}
		request := strings.Replace(string(c.Request), `],"places":`, `,`+app+`],"places":`, 1)
		response := strings.Replace(string(c.Response), `],"lines":`, `,{"folder":"app","path":"app/p.yml","role":"built","text":"# MARK\nk: 2\n"}],"lines":`, 1)
		if request == string(c.Request) || response == string(c.Response) {
			t.Fatal("the build case has another shape now: plant this again")
		}
		b.Cases[i].Request, b.Cases[i].Response = []byte(request), []byte(response)
	}
	return b
}

// TestAPackageWithNoRunOverItsFilesIsNotCompared: the print was recorded over
// the root's file, so it says nothing of the package's, which differs from the
// root and is right. Planted: the first recording handed to every package.
func TestAPackageWithNoRunOverItsFilesIsNotCompared(t *testing.T) {
	t.Parallel()
	got := run(t, resave(withPackage(t, printing(t))))[23]
	said := strings.Join(got.What, "\n")
	if got.Status != model.CheckPassed || len(got.What) == 0 || got.What[0] != "not compared: 1 of 2 packages of the build goldens" ||
		!strings.Contains(said, "case 7-build: app: not compared") {
		t.Errorf("C23 = %s %v, want passed, with the package counted as not compared", got.Status, got.What)
	}
}

// TestAPrintOfOtherFilesDoesNotProveAPackage: the package's file is wrong and
// the root's print matches what the package asks for, which was green.
func TestAPrintOfOtherFilesDoesNotProveAPackage(t *testing.T) {
	t.Parallel()
	b := printing(t)
	for i, c := range b.Cases {
		if c.Name == "7-build" {
			b.Cases[i].Response = []byte(strings.Replace(string(c.Response), `# MARK\nk: 1\n`, `# MARK\nk: 7\n`, 1))
		}
	}
	got := run(t, resave(b))[23]
	if got.Status != model.CheckNotAsked || len(got.What) == 0 || got.What[0] != "not compared: 1 of 1 packages of the build goldens" {
		t.Errorf("C23 = %s %v, want not asked, with the package counted as not compared", got.Status, got.What)
	}
}

// TestNothingToCompareDoesNotStopAPluginEndingDone: a plugin whose goldens have
// no recording of their own is not red for it.
func TestNothingToCompareDoesNotStopAPluginEndingDone(t *testing.T) {
	t.Parallel()
	b := printing(t)
	for i, c := range b.Cases {
		if c.Name == "1-entries" {
			b.Cases[i].Request = []byte(strings.Replace(string(c.Request), `k: 1\n`, `k: 9\n`, 1))
		}
	}
	got := run(t, resave(b))
	// every other check passed: C23 is what the word then hangs on
	var checks []model.PluginCheck
	for n := 1; n <= model.PluginChecks; n++ {
		c := model.PluginCheck{N: number(n - 1), Status: model.CheckPassed}
		if c.N == 23 {
			c = got[23]
		}
		checks = append(checks, c)
	}
	if word := (model.PluginTest{Checks: checks}).Word(); got[23].Status != model.CheckNotAsked || word != model.Done {
		t.Errorf("C23 = %s %v, word %s, want not asked and done", got[23].Status, got[23].What, word)
	}
}

// TestARepositoryReadbackTakesTheRunOverTheRootsFilesAlone: with one config for
// the repository, a run made over other files says nothing of what is built, and
// hides nothing that is wrong without it. Planted: the first recording handed to
// every golden, and not asked with something wrong.
func TestARepositoryReadbackTakesTheRunOverTheRootsFilesAlone(t *testing.T) {
	t.Parallel()
	asks := func(folder, key string) string {
		return `{"entries":[` + strings.Replace(presetIn, `"key":"k"`, `"key":"`+key+`"`, 1) + `],"folder":"` + folder + `","tags":[]}`
	}
	const root = `[{"entries":[` + presetIn + `],"folder":"","tags":[]}]`
	two := `[` + asks("api", "k") + `,` + asks("web", "j") + `]`
	for name, c := range map[string]struct {
		packages, folder string
		// beside is whether a golden the run stands for is there too
		beside bool
		status string
		first  string
	}{
		"two packages":                     {packages: two, status: model.CheckNotAsked, first: "not compared: 2 of 2 packages of the build goldens"},
		"two packages beside two compared": {packages: two, beside: true, status: model.CheckPassed, first: "not compared: 2 of 4 packages of the build goldens"},
		"one package, so none differ":      {packages: root, status: model.CheckFailed, first: "no build golden has two packages that ask for different keys"},
		"a file in a package's folder":     {packages: two, folder: "api", status: model.CheckFailed, first: "is built in folder api"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := withReadback(t, "    scope: repository\n", func(k plugin.Entry) []plugin.Entry { return []plugin.Entry{k} })
			request := strings.Replace(buildIn(presetIn), root, c.packages, 1)
			response := builtIn("p.yml", `# MARK\nk: 7\n`)
			if c.folder != "" {
				response = strings.Replace(response, `"folder":""`, `"folder":"`+c.folder+`"`, 1)
				response = strings.Replace(response, `"path":"p.yml"`, `"path":"`+c.folder+`/p.yml"`, 1)
			}
			b.Cases = slices.DeleteFunc(b.Cases, func(k plugintest.Case) bool { return k.Name == "7-build" })
			b.Cases = append(b.Cases, kase("7-build", "build", request, response))
			if c.beside {
				const spill = `"not_done":[{"folders":["web"],"rule":"r","what":"w","why":"k is on for the repository"}]`
				same := strings.Replace(buildIn(presetIn), root, `[`+asks("api", "k")+`,{"entries":[],"folder":"web","tags":[]}]`, 1)
				b.Cases = append(b.Cases, kase("8-build", "build", same, strings.Replace(builtIn("p.yml", `# MARK\nk: 1\n`), `"not_done":[]`, spill, 1)))
			}
			got, said := sayC23(t, b)
			if got.Status != c.status || len(got.What) == 0 || !strings.Contains(got.What[0], c.first) {
				t.Errorf("C23 = %s %s, want %s and first %q", got.Status, said, c.status, c.first)
			}
		})
	}
}

// TestAnEntriesCaseWithNoRunStandsForItsFilesWhereNoStepIsAsked: a plugin that
// reads files and no print saves an empty have, and its plan for a config says
// so. The case over the package's files stands for it; the plan says so, never
// the empty have. A run recorded over other files is in every row, as a case
// saved by hand is. An empty have says nothing of a package with no built file,
// and where no entry names a target there is no plan to ask. Planted: every
// empty have dropped; the empty have believed without the plan; the files not
// compared; no built file taken for a case with no config; no target taken for
// a plan with no step.
func TestAnEntriesCaseWithNoRunStandsForItsFilesWhereNoStepIsAsked(t *testing.T) {
	t.Parallel()
	const none, aRun, onlyWithFiles = "none", "a run", "a run over files"
	const compared, notCompared = "compared", "not compared"
	for name, c := range map[string]struct {
		plan        string
		saved       string
		built, want string
		status      string
		noEntry     bool
		// unbuilt adds a package with an entry and no built file, and a
		// saved case with no config.
		unbuilt bool
	}{
		"its own files and no step":    {plan: none, saved: "1", built: "1", want: compared, status: model.CheckPassed},
		"a wrong built file":           {plan: none, saved: "7", built: "7", want: compared, status: model.CheckFailed},
		"other files":                  {plan: none, saved: "7", built: "1", want: notCompared, status: model.CheckNotAsked},
		"the plan asks a run":          {plan: aRun, saved: "1", built: "1", want: notCompared, status: model.CheckNotAsked},
		"the plan is asked with files": {plan: onlyWithFiles, saved: "7", built: "7", want: notCompared, status: model.CheckNotAsked},
		"a package with no built file": {plan: none, saved: "1", built: "1", unbuilt: true, want: notCompared, status: model.CheckPassed},
		"no entry to ask the plan for": {plan: none, saved: "1", built: "1", noEntry: true, want: notCompared, status: model.CheckNotAsked},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := standin()
			p.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
				if c.plan == aRun || c.plan == onlyWithFiles && len(in.Config) > 0 {
					return plugin.PlanResponse{Steps: []plugin.Step{{Run: &plugin.Run{Program: "t"}}}}, nil
				}
				return plugin.PlanResponse{Final: true}, nil
			}
			p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				sev, value := plugin.Severity("error"), int64(1)
				if len(in.Config) > 0 && strings.Contains(*in.Config[0].Data.Text, "k: 7") {
					value = 7
				}
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true, Severity: &sev, Value: canonInt(value)}}}, nil
			}
			b := full()
			b.Plugin = opened(t, p)
			for i, k := range b.Cases {
				switch k.Name {
				case "1-entries":
					b.Cases[i].Request = []byte(strings.Replace(string(k.Request), `k: 1\n`, `k: 9\n`, 1))
				case "7-build":
					b.Cases[i].Response = []byte(strings.Replace(string(k.Response), `k: 1\n`, `k: `+c.built+`\n`, 1))
					if c.unbuilt {
						two := strings.Replace(buildIn(presetIn), `"tags":[]}]`, `"tags":[]},{"entries":[`+presetIn+`],"folder":"a","tags":[]}]`, 1)
						b.Cases[i].Request = []byte(env("build", two))
					}
					if c.noEntry {
						b.Cases[i].Request = []byte(env("build", buildIn("")))
					}
				}
			}
			if c.unbuilt {
				b.Cases = append(b.Cases, kase("18-entries", "entries", `{"config":[],"have":[],"scratch":"/s","target":"source",`+v10+`}`, ok(`{"entries":[`+entry+`]}`)))
			}
			b.Cases = append(b.Cases, kase("17-entries", "entries", `{"config":[{"data":{"text":"# MARK\nk: `+c.saved+`\n"},"path":"p.yml"}],"have":[],"scratch":"/s","target":"source",`+v10+`}`, ok(`{"entries":[`+entry+`]}`)))
			got := run(t, resave(b))[23]
			said := strings.Join(got.What, "\n")
			if got.Status != c.status || strings.Contains(said, "not compared") != (c.want == notCompared) {
				t.Errorf("C23 = %s %v, want %s, %s", got.Status, got.What, c.status, c.want)
			}
		})
	}
}
