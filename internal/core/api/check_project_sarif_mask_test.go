package coreapi_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// TestCheckSARIFAndScreenTakeTheMaskedCopy: a listed name in a finding's
// message, fix or file, and in a row of the listing, is in neither form, the
// findings keep their order and the run's own result keeps the true text.
//
// Risk: a form that reads the run's result. Planted: ProjectSARIF handed
// p.Findings.
func TestCheckSARIFAndScreenTakeTheMaskedCopy(t *testing.T) {
	t.Parallel()
	const name, plain = "zorbquux", "quuxzorb"
	for what, c := range map[string]struct{ list, name string }{"a hashed name": {listedHash, name}, "a plain name": {plain + "\n", plain}} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			names, err := format.ParseNames([]byte(c.list))
			if err != nil {
				t.Fatal(err)
			}
			finding := func(file, msg, fix string) model.GateFinding {
				return model.GateFinding{Kind: model.GateExemption, File: file, Line: 4, Entity: file, Msg: msg, Fix: fix}
			}
			p := model.ProjectCheck{
				Findings: []model.GateFinding{
					finding("z/"+c.name+"/a.yaml", "first "+c.name, "drop "+c.name),
					finding("a.yaml", "second", ""),
				},
				Exempt:        []string{"exempt " + c.name},
				NotChecked:    []model.NotChecked{{Tool: c.name, Msg: "row " + c.name}},
				Own:           []model.OwnEntry{{Msg: "own " + c.name}},
				ProjectChecks: []model.HeldRow{{Name: c.name, Why: "why " + c.name}},
				Names:         names,
			}
			sarif, err := coreapi.ProjectSARIF(p, "v1.0.0")
			if err != nil {
				t.Fatal(err)
			}
			first, second := bytes.Index(sarif, []byte("first")), bytes.Index(sarif, []byte("second"))
			if strings.Contains(string(sarif), c.name) || !strings.Contains(string(sarif), format.MaskedName) {
				t.Errorf("the SARIF says the listed name: %s", sarif)
			}
			if c.list != listedHash && (first < 0 || second < first) {
				t.Errorf("the findings moved: %s", sarif)
			}
			if said := fmt.Sprintf("%+v", coreapi.MaskedProject(p)); strings.Contains(strings.Replace(said, fmt.Sprintf("%+v", names), "", 1), c.name) {
				t.Errorf("the copy the screen takes says the listed name: %s", said)
			}
			if p.Findings[0].Msg != "first "+c.name || p.NotChecked[0].Tool != c.name || p.Own[0].Msg != "own "+c.name {
				t.Errorf("the run's own result changed: %+v", p)
			}
		})
	}
}

// TestCheckSARIFWithNoListedNameIsUnchanged: with no list, and with a list that
// names nothing in it, the SARIF is byte for byte the same.
//
// Risk: the copy rewrites what no name is in. Planted: every File replaced.
func TestCheckSARIFWithNoListedNameIsUnchanged(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	p := model.ProjectCheck{Findings: []model.GateFinding{{Kind: model.GateExemption, File: "a/b.yaml", Line: 4, Msg: "m", Fix: "f"}}}
	want, err := coreapi.ProjectSARIF(p, "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	p.Names = names
	got, err := coreapi.ProjectSARIF(p, "v1.0.0")
	if err != nil || !bytes.Equal(got, want) || !bytes.Contains(got, []byte("a/b.yaml")) {
		t.Errorf("ProjectSARIF = %s, %v; want %s", got, err, want)
	}
}
