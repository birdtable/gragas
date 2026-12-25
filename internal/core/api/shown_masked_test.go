package coreapi_test

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// The hash of zorbquux, as a names list holds it.
const listedHash = "686869264faf15f92223468b7ace456406cc169c0c12362bc20410dd8c7bbd87\n"

// TestCheckMasksAHashedNameInARulebooksRefusals: what a plugin says in a
// preset's refusal, and the path of a preset it was not to answer, are masked
// before they are escaped.
//
// Risk: the finding or the error is escaped first. Planted: no maskingPlugins
// in checkLink, and no maskedFrom.
func TestCheckMasksAHashedNameInARulebooksRefusals(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	for what, answer := range map[string]func() (plugin.BuildResponse, error){
		"a refusal": func() (plugin.BuildResponse, error) {
			return plugin.BuildResponse{}, &plugin.CallError{Code: plugin.CodeRefused, Message: "no row:\n" + name, Path: "/packages/0/entries/0/value"}
		},
		"a file it was not to answer": func() (plugin.BuildResponse, error) {
			return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "x\n" + name, Role: plugin.RoleBuilt}}}, nil
		},
	} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			rules := strings.Replace(presetRulesActive(), "strength: may\n    status: proposed", "strength: may\n    status: active", 1)
			w, root := linkCheckWorld(t, rules, false)
			p := servedBy(w, root, "standin", "1.0.0", "lint-a")
			p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
			p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) { return answer() }
			w.SeedOutside("/names", listedHash)
			ports := w.Ports()
			out, ref, err := coreapi.CheckRulebook(context.Background(), ports, coreapi.CheckAsk{Root: root, BaseRef: "origin/main", NamesFile: "/names",
				OpenHistory: func() (port.History, error) { return ports.History, nil }})
			said := fmt.Sprintf("%+v %v %v", out.Gate, ref, err)
			if strings.Contains(said, name) || !strings.Contains(said, format.MaskedName) {
				t.Errorf("the hashed name is said, or nothing is masked: %s", said)
			}
		})
	}
}

// TestCheckMasksAHashedNameInTheProjectsOwnEntries: an own entry's line is
// masked before its key is escaped.
//
// Risk: the key is escaped first. Planted: plugin.Shown in ownLine.
func TestCheckMasksAHashedNameInTheProjectsOwnEntries(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	got, _, err := placedProject{
		own: "d\u202e" + name + " on\n",
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			w.SeedOutside("/names", listedHash)
			return reads(w, root)
		},
		wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) { a.NamesFile = "/names" },
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Own) != 1 || strings.Contains(got.Own[0].Msg, name) {
		t.Errorf("own = %+v, want one line without the hashed name", got.Own)
	}
}

// TestCheckJSONMasksTheProjectsOwnEntries: a listed name in an own entry's key,
// in an option at any depth, in a member name or in the value is not in the
// document of check --json, hashed or plain.
//
// Risk: the line alone is masked. Planted: no MaskedProject in ProjectDocOf.
func TestCheckJSONMasksTheProjectsOwnEntries(t *testing.T) {
	t.Parallel()
	const name, plain = "zorbquux", "quuxzorb"
	for what, c := range map[string]struct{ list, own string }{
		"a key":                     {listedHash, name + " on\n"},
		"a nested option":           {listedHash, "d on {\"a\":[\"x\\n" + name + "\"]}\n"},
		"a member name":             {listedHash, "d on {\"a\":{\"x\\n" + name + "\":1}}\n"},
		"inside a longer string":    {listedHash, "d on {\"a\":\"before " + name + " after\"}\n"},
		"a plain name in a key":     {plain + "\n", plain + " on\n"},
		"a plain name in an option": {plain + "\n", "d on {\"a\":\"to " + plain + "\"}\n"},
		"two member names made one": {plain + "\n" + name + "\n", "d on {\"" + plain + "\":1,\"" + name + "\":2}\n"},
	} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			got, doc := ownDocument(t, placedProject{own: c.own}, c.list)
			if len(got.Own) != 1 || strings.Contains(doc, name) || strings.Contains(doc, plain) || !strings.Contains(doc, format.MaskedName) {
				t.Errorf("the document is %s, want one own entry and no listed name", doc)
			}
		})
	}
}

// TestCheckJudgesTheValuesBeforeItMasksThem: two values that read the same once
// masked are still two, so the entry is listed as differing, and the run's own
// result keeps the true text.
//
// Risk: the values are masked where they are made. Planted: names.Mask on
// canonText in ownLine.
func TestCheckJudgesTheValuesBeforeItMasksThem(t *testing.T) {
	t.Parallel()
	got, doc := ownDocument(t, placedProject{preset: "b on {\"max\":\"quuxzorb\"}\n", own: "b on {\"max\":\"zorbquux\"}\n"}, "quuxzorb\nzorbquux\n")
	if len(got.Own) != 1 || got.Own[0].Word != model.OwnDiffers || !strings.Contains(got.Own[0].Value, "zorbquux") {
		t.Errorf("own = %+v, want one entry that differs, with its true value", got.Own)
	}
	if strings.Contains(doc, "zorbquux") || strings.Contains(doc, "quuxzorb") {
		t.Errorf("the document says a listed name: %s", doc)
	}
}

// ownDocument runs the check with the names list and answers the run's result
// and the document of check --json.
func ownDocument(t *testing.T, c placedProject, list string) (model.ProjectCheck, string) {
	t.Helper()
	c.install = func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		w.SeedOutside("/names", list)
		p := reads(w, root)
		p.OnCompare = comparesOwn(cmp.Or(c.preset, presetKeys))
		return p
	}
	c.wrap = func(_ *port.Ports, a *coreapi.ProjectAsk) { a.NamesFile = "/names" }
	got, _, err := c.check(t)
	if err != nil {
		t.Fatal(err)
	}
	var doc strings.Builder
	enc := json.NewEncoder(&doc)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(coreapi.ProjectDocOf(got, model.Done)); err != nil {
		t.Fatal(err)
	}
	return got, doc.String()
}
