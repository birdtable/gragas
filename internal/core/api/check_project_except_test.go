package coreapi_test

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestCheckJudgesAnExceptionByTheFilesTheRepositoryTracks: an entry the book
// holds, turned off below legacy/, is a finding once the repository tracks a
// file there, however many it tracks, and a counted line until then; one that
// was not read whole, and any at all with no list of tracked files, is
// not-judged, which fails the check for a must rule.
//
// Risk: an entry reads as held while the tool is off for part of the tree.
// Planted: the Against handed to the audit left nil loses the finding, the
// tracked list held to plugin.MaxNames loses the last case of the many, and
// GateNotJudged taken out of ProjectKinds loses the finding.
func TestCheckJudgesAnExceptionByTheFilesTheRepositoryTracks(t *testing.T) {
	t.Parallel()
	off := false
	legacy := plugin.Except{Files: []string{"legacy/**"}, On: &off}
	partial, at := true, "overrides[0]"
	many := map[string]string{"legacy/last.go": "package p\n"}
	for i := range plugin.MaxNames {
		many[fmt.Sprintf("a%05d.go", i)] = "package p\n"
	}
	for name, c := range map[string]struct {
		except              plugin.Except
		index               map[string]string
		noHistory           bool
		weaker, open, unmet int
	}{
		"no tracked file there":       {except: legacy, index: map[string]string{"a.go": "package p\n"}, unmet: 1},
		"a tracked file there":        {except: legacy, index: map[string]string{"legacy/x.go": "package p\n"}, weaker: 1},
		"past a list of names":        {except: legacy, index: many, weaker: 1},
		"not read whole":              {except: plugin.Except{Partial: &partial, At: &at}, index: map[string]string{}, open: 1},
		"no list of the tracked ones": {except: legacy, noHistory: true, open: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", map[string]string{"a.json": "{}\n"})
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
			p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			p.Facts.Needs = []string{plugin.FeatureEntryExcept}
			severity := plugin.Severity("error")
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true, Severity: &severity, Except: []plugin.Except{c.except}}}}, nil
			}
			a.OpenHistory = tracked(t, w, l, c.index).OpenHistory
			if c.noHistory {
				a.OpenHistory = func() (port.History, error) { return nil, errors.New("no git here") }
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			var weaker []model.GateFinding
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "is weaker than the rulebook's rule") {
					weaker = append(weaker, f)
				}
			}
			open := ofKind(got, model.GateNotJudged)
			if len(weaker) != c.weaker || len(open) != c.open || len(got.Unmatched) != c.unmet {
				t.Fatalf("findings = %+v, unmatched %q; want %d weaker, %d not judged and %d unmatched",
					got.Findings, got.Unmatched, c.weaker, c.open, c.unmet)
			}
			if c.open > 0 && !failsOn(got, []model.GateKind{model.GateNotJudged}) {
				t.Error("what was not judged of a must rule did not fail the check")
			}
		})
	}
}

// TestAWaivedSettingThatIsNotJudgedEndsDone: a live exception clears what was
// not judged of its rule and shows it as exempt; past its day it clears
// nothing.
// Risk: a waiver with no end.
func TestAWaivedSettingThatIsNotJudgedEndsDone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		expires string
		word    model.Word
		exempt  int
	}{
		"in its time":  {"2027-03-31", model.Done, 1},
		"past its day": {"2026-01-01", model.Findings, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rows := strings.Replace(exemptYAML, "2027-03-31", c.expires, 1)
			w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", map[string]string{"a.json": "{}\n", "gate/exemptions.yaml": rows})
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
			p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			p.Facts.Needs = []string{plugin.FeatureEntryExcept}
			severity, partial, at := plugin.Severity("error"), true, "overrides[0]"
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true, Severity: &severity, Except: []plugin.Except{{Partial: &partial, At: &at}}}}}, nil
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if got.Word() != c.word || len(got.Exempt) != c.exempt {
				t.Errorf("ended %q with exempt %q, want %q and %d: %+v", got.Word(), got.Exempt, c.word, c.exempt, got.Findings)
			}
		})
	}
}

// TestCheckMasksAListedNameItQuotesOfTheConfig: a glob, an at, an option's
// value and a waived setting that hold a listed name are said without it, in
// check's findings, unmatched and exempt rows and its SARIF.
//
// Risk: an override under a folder named after a listed name prints the name in
// a CI log, where the names check of the same run masks it. Planted:
// Input.Shown left nil loses every case.
func TestCheckMasksAListedNameItQuotesOfTheConfig(t *testing.T) {
	t.Parallel()
	const name = "zorbquux" // the list tracked seeds
	off, partial, at := false, true, name+"[0]"
	warn := plugin.Severity("warning")
	under := plugin.Except{Files: []string{name + "/**"}, On: &off}
	for label, c := range map[string]struct {
		except plugin.Except
		index  map[string]string
		value  string // the binding's value, which the entry holds itself
	}{
		"a value with no rank":     {plugin.Except{Files: []string{"a.go"}, Value: canon.String(name)}, map[string]string{"a.go": "package p\n"}, "strict"},
		"a glob":                   {under, map[string]string{name + "/x.go": "package p\n"}, ""},
		"a glob that matches none": {under, map[string]string{"a.go": "package p\n"}, ""},
		"at":                       {plugin.Except{Partial: &partial, At: &at}, map[string]string{}, ""},
		"an option's value":        {plugin.Except{Files: []string{"a.go"}, Severity: &warn, Options: canon.Object{"deny": canon.String(name)}}, map[string]string{"a.go": "package p\n"}, ""},
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", map[string]string{"a.json": "{}\n"})
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
			p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			p.Facts.Needs = []string{plugin.FeatureEntryExcept}
			severity := plugin.Severity("error")
			entry := plugin.Entry{Key: "k", On: true, Severity: &severity, Except: []plugin.Except{c.except}}
			if c.value != "" {
				book := releaseBook(testedAt("0.1.0"), "k")
				book["language/go/rules/errors.yaml"] = strings.Replace(book["language/go/rules/errors.yaml"], "severity: error,", "severity: error, value: "+c.value+",", 1)
				w.Seed("/book", book)
				entry.Value = canon.String(c.value)
			}
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: []plugin.Entry{entry}}, nil
			}
			a.OpenHistory = tracked(t, w, l, c.index).OpenHistory
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			sarif, err := coreapi.ProjectSARIF(got, "v1.0.0")
			if err != nil {
				t.Fatal(err)
			}
			said := fmt.Sprintf("%+v\n%q\n%q\n%s", got.Findings, got.Unmatched, got.Exempt, sarif)
			if strings.Contains(said, name) {
				t.Errorf("the listed name is said: %s", said)
			}
			if !strings.Contains(said, format.MaskedName) {
				t.Errorf("nothing is said with the name masked, so the case says nothing: %s", said)
			}
		})
	}
}

// TestExplainMasksAListedNameInAnException: explain's reason and except lines
// say a value, a glob, an at, a severity and an option's value without the
// listed name they hold.
//
// Risk: as of check. Planted: explain's lines handed plugin.Shown alone.
func TestExplainMasksAListedNameInAnException(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	off, partial, at := false, true, name+"[0]"
	entries := []plugin.Entry{{Key: "k", On: true, Except: []plugin.Except{
		{Files: []string{name + "/**"}, On: &off},
		{Partial: &partial, At: &at},
		{Files: []string{"a.go"}, Options: canon.Object{"deny": canon.String(name)}},
	}}}
	names, err := format.ParseNames([]byte(name + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	reason := "the value " + name + " differs from the preset's"
	why, got := coreapi.ExplainedSaid(names, reason, "k", []string{"a.go"}, entries)
	if strings.Contains(why, name) || !strings.Contains(why, format.MaskedName) {
		t.Errorf("reason = %q, want it with the name masked", why)
	}
	said := strings.Join(got, "\n")
	if len(got) != 3 || strings.Contains(said, name) || strings.Count(said, format.MaskedName) != 3 {
		t.Errorf("lines = %q, want three, each with the name masked", got)
	}
}

// TestCheckMasksAListedNameInAConfigsFolder: a package's config under a folder
// named after a listed name is named masked in every row of it: the setting's
// finding, the exception with no word, the one that reaches nothing and the
// plain finding of an entry that is not there.
//
// Risk: the folder is joined on after the file was masked. Planted: the rows'
// files left as checkGroup joins them.
func TestCheckMasksAListedNameInAConfigsFolder(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	off, partial := false, true
	warn, loud := plugin.Severity("warning"), plugin.Severity("error")
	for label, entries := range map[string][]plugin.Entry{
		"a setting and its exceptions": {{Key: "k", On: true, Severity: &warn, Except: []plugin.Except{{Partial: &partial}, {Files: []string{"nowhere/**"}, On: &off}}}},
		"no entry":                     {},
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", map[string]string{
				name + "/a.json":                "{}\n",
				name + "/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
			})
			a.Files.Manifest = ".gragas/manifest.json"
			// two reads of one tool in one run: each needs an instant of its own
			a.Plugins.Clock = &ticking{Clock: a.Plugins.Clock}
			// the pin is at the repository's root, as a package's units ask
			l.Folder = ""
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
			p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			p.Facts.Needs = []string{plugin.FeatureEntryExcept}
			p.OnEntries = func(req plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				// the root holds no config, so the one sent is the package's
				if len(req.Config) == 1 {
					return plugin.EntriesResponse{Entries: entries}, nil
				}
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true, Severity: &loud, Except: []plugin.Except{}}}}, nil
			}
			a.OpenHistory = tracked(t, w, l, map[string]string{
				"a.go":                          "package p\n",
				name + "/a.json":                "{}\n",
				name + "/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
			}).OpenHistory
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			sarif, err := coreapi.ProjectSARIF(got, "v1.0.0")
			if err != nil {
				t.Fatal(err)
			}
			said := fmt.Sprintf("%+v\n%q\n%q\n%s", got.Findings, got.Unmatched, got.Exempt, sarif)
			if strings.Contains(said, name) {
				t.Errorf("the listed name is said: %s", said)
			}
			if !strings.Contains(said, format.MaskedName+"/a.json") {
				t.Errorf("no row names the folder's config, so the case says nothing: %s", said)
			}
		})
	}
}

// TestCheckMasksAListedNameInItsNotCheckedRows: a row of what was not checked
// quotes a plugin's error or a refusal, and neither says a listed name.
//
// Risk: rows are gathered in many places. Planted: no showRows.
func TestCheckMasksAListedNameInItsNotCheckedRows(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", map[string]string{"a.json": "{}\n"})
	a.Tiers.Refused = name + "/Taskfile.yml cannot be read"
	p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
	p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{}, errors.New("cannot read " + name + "/b.json")
	}
	a.OpenHistory = tracked(t, w, l, map[string]string{"a.go": "package p\n", "a.json": "{}\n"}).OpenHistory
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	said := fmt.Sprintf("%+v", got.NotChecked)
	if strings.Contains(said, name) {
		t.Errorf("the listed name is said: %s", said)
	}
	for _, row := range []string{format.MaskedName + "/b.json", format.MaskedName + "/Taskfile.yml"} {
		if !strings.Contains(said, row) {
			t.Errorf("no row says %q, so the case says nothing: %s", row, said)
		}
	}
}

// ticking is a clock that is never at the same instant twice.
type ticking struct {
	port.Clock
	asked atomic.Int64
}

func (c *ticking) Now() time.Time { return c.Clock.Now().Add(time.Duration(c.asked.Add(1))) }

// TestWeighMasksAListedNameInItsReason: a rule file's entry that differs with
// no word says why without the listed name its value holds.
//
// Risk: the reason is link's, and quotes the value. Planted: got.Reason as it
// comes.
func TestWeighMasksAListedNameInItsReason(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	book := model.Book{Rules: []model.Rule{{ID: "go.a.1", Bindings: []model.Binding{{Tool: "t", Key: "k", Value: "strict"}}}}}
	got := coreapi.WeighSaid(book, func(s string) string { return strings.ReplaceAll(s, name, format.MaskedName) },
		audit.Binding{Rule: "go.a.1", Tool: "t", Key: "k"}, plugin.Entry{Key: "k", On: true, Value: canon.String(name)})
	if !strings.Contains(got, "differs from") || strings.Contains(got, name) || !strings.Contains(got, format.MaskedName) {
		t.Errorf("weigh = %q, want the difference with the name masked", got)
	}
}
