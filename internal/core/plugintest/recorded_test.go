package plugintest_test

import (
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
