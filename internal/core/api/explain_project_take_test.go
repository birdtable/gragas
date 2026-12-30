package coreapi_test

import (
	"encoding/json"
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// nobodys is a must rule bound to a tool that nothing reads.
const nobodys = "go.errors.2"

// takenOnly is explainWorld's pin with the one line of take, over a release
// whose rule nobodys no tool of the project can be asked about.
func takenOnly(t *testing.T, line string) *explained {
	t.Helper()
	world := func(extra map[string]string) *explained {
		return explainWorldOfBook(t, func(b *model.Book) {
			at := slices.IndexFunc(b.Rules, func(r model.Rule) bool { return r.ID == nobodys })
			b.Rules[at].Strength, b.Rules[at].Status, b.Rules[at].Scope = model.Must, model.Active, nil
			b.Rules[at].Bindings = []model.Binding{{Tool: "nobody", Key: "errors", Rung: 1}}
		}, func(release map[string]string) {
			// unread tools are counted in a release that ships plugins
			release["plugins/other/1.0.0/"+pluginbundle.ManifestFile] = coreapi.TabledManifest("other")
			release["plugins/other/1.0.0/"+pluginbundle.ModuleFile] = "module"
		}, extra)
	}
	e := world(nil)
	takeInPin(t, e, line)
	return e
}

// takeInPin writes the one line of take into the pin of e.
func takeInPin(t *testing.T, e *explained, line string) {
	t.Helper()
	const at = ".gragas/pin.json"
	pin := e.files[at]
	with := strings.Replace(pin, `"source":`, `"take":[`+line+`],"source":`, 1)
	if with == pin {
		t.Fatalf("the pin has no source to write take beside: %s", pin)
	}
	e.files[at] = with
	e.Seed("/proj", e.files)
}

// TestStatusCountsTheRulesNothingChecksAsCheckDoesUnderATake: for one pin with a
// take, status gives check's two numbers.
// Risk: status counts a rule the project does not take as one nothing checks.
func TestStatusCountsTheRulesNothingChecksAsCheckDoesUnderATake(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		rule string
		left int
	}{"the unread rule not taken": {untooled, 0}, "the unread rule taken": {nobodys, 1}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := takenOnly(t, `{"rule":"`+c.rule+`"}`)
			// the first explain fetches the release the other two read
			if _, err := e.explain(t, "", untooled); err != nil {
				t.Fatal(err)
			}
			status, err := coreapi.StatusAt(t.Context(), e.Ports(), path.Join(string(e.root)), ".gragas/pin.json",
				coreapi.StatusAsk{Engine: "v1.0.0", Files: e.ask.Files, Readers: e.ask.Readers, Releases: e.ask.Releases, Contracts: e.Ports().Schema})
			if err != nil {
				t.Fatal(err)
			}
			check, err := coreapi.CheckProjectAt(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json", e.ask)
			if err != nil {
				t.Fatal(err)
			}
			var want model.StatusLeft
			want.NoPlugin, want.NoPluginMust = check.Left(false)
			want.OtherParts, want.OtherPartsMust = check.Left(true)
			if want.NoPlugin != c.left || status.RulesLeft != want {
				t.Errorf("status counts %+v, check %+v, want %d with no plugin", status.RulesLeft, want, c.left)
			}
		})
	}
}

// TestExplainOfAPathReadsATakeOfASubject: a path's rules are those of the
// subject the pin takes, from the cold index and from the kept one.
// Risk: the index holds no rule's subject, so no rule of it is taken.
func TestExplainOfAPathReadsATakeOfASubject(t *testing.T) {
	t.Parallel()
	const tagged = "go.errors.3"
	e := explainWorldOfBook(t, func(*model.Book) {}, func(release map[string]string) {
		var file map[string]any
		if err := json.Unmarshal([]byte(release[format.RulebookFile]), &file); err != nil {
			t.Fatal(err)
		}
		for _, r := range file["book"].(map[string]any)["Rules"].([]any) {
			if rule := r.(map[string]any); rule["id"] == tagged {
				rule["Tags"] = []model.RuleTag{{Dimension: model.SubjectDimension, Tag: model.SubjectDimension + ".errors"}}
			}
		}
		data, err := json.Marshal(file)
		if err != nil {
			t.Fatal(err)
		}
		release[format.RulebookFile] = string(data)
	})
	takeInPin(t, e, `{"subject":"errors"}`)
	// an explain of a rule fetches the release a path is read from
	if _, err := e.explain(t, "", untooled); err != nil {
		t.Fatal(err)
	}
	for _, read := range []string{"cold", "again"} {
		got, err := e.explain(t, "", "a/x.go")
		if err != nil {
			t.Fatal(err)
		}
		var rules []model.RuleID
		for _, r := range got.Rules {
			rules = append(rules, r.Rule)
		}
		if !slices.Equal(rules, []model.RuleID{tagged}) {
			t.Errorf("%s: the path's rules = %q, want %s alone", read, rules, tagged)
		}
	}
}
