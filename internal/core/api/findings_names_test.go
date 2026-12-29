package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// saidNot is the values no finding may say, each with a word of it to look for.
func saidNot() map[string]string {
	return map[string]string{madeUpName: madeUpName, "https://bob:zq@example.com/x": "bob:zq"}
}

// TestAnExemptionsFindingSaysNoListedName: what check says of an exemption's
// own words holds neither a listed name nor a login, behind an escape too.
// Risk: the finding quotes the word, and the list no longer finds the name.
func TestAnExemptionsFindingSaysNoListedName(t *testing.T) {
	t.Parallel()
	const row = `  - {id: ID, rule: RULE, path: ., expires: EXP, reason: r, exit: EXIT, owner: o}` + "\n"
	for secret, mark := range saidNot() {
		held := `"x\t` + secret + `"`
		for field, rows := range map[string]string{
			"id":      strings.Repeat(row, 2),
			"RULE":    row,
			"EXP":     row,
			"EXIT":    row,
			"missing": strings.Replace(row, "EXIT", `"`+secret+`.md"`, 1),
		} {
			values := map[string]string{"ID": "a", "RULE": "go.errors.1", "EXP": `"2027-03-31"`, "EXIT": `"o/r#1"`}
			values[strings.ToUpper(field)] = held
			for key, value := range values {
				rows = strings.ReplaceAll(rows, " "+key, " "+value)
			}
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")),
				map[string]string{"Taskfile.yml": taskfileWith, "gate/exemptions.json": jsonLine("exemptions:\n" + rows)}, "go")
			w.SeedOutside("/names", madeUpName+"\n")
			got, err := checkIn(t, w, l, asked())
			if err != nil {
				t.Fatal(err)
			}
			found := ofKind(got, model.GateExemption)
			if len(found) == 0 {
				t.Errorf("%s: no finding", field)
			}
			for _, f := range found {
				if strings.Contains(f.Msg+f.Entity, mark) {
					t.Errorf("%s says %q", field, f.Entity)
				}
			}
		}
	}
}

// TestAMaskedExemptionDecidesNothing: with a names list and without one, check
// finds the same kinds in the same order and ends on the same word.
func TestAMaskedExemptionDecidesNothing(t *testing.T) {
	t.Parallel()
	rows := "exemptions:\n" +
		`  - {id: ` + madeUpName + `, rule: ` + madeUpName + `, path: ., expires: "2020-01-01", reason: r, exit: "o/r#1", owner: o}` + "\n" +
		`  - {id: b, rule: go.errors.1, path: ., expires: "2027-03-31", reason: r, exit: "o/r#1", owner: o}` + "\n"
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")),
		map[string]string{"Taskfile.yml": taskfileWith, "gate/exemptions.json": jsonLine(rows)}, "go")
	w.SeedOutside("/names", madeUpName+"\n")
	kinds := func(ask coreapi.ProjectAsk) ([]model.GateKind, model.Word, []string) {
		got, err := checkIn(t, w, l, ask)
		if err != nil {
			t.Fatal(err)
		}
		var out []model.GateKind
		for _, f := range got.Findings {
			out = append(out, f.Kind)
		}
		return out, got.Word(), got.Exempt
	}
	bare := asked()
	bare.NamesFile = ""
	listed, word, exempt := kinds(asked())
	unlisted, bareWord, bareExempt := kinds(bare)
	if len(listed) == 0 || !slices.Equal(listed, unlisted) || word != bareWord || !slices.Equal(exempt, bareExempt) {
		t.Errorf("%v %s %q with a list, %v %s %q without", listed, word, exempt, unlisted, bareWord, bareExempt)
	}
}

// TestASettingsFindingSaysNoListedName: what validate says of a setting that
// does not exist holds neither a listed name nor a login, behind an escape too.
// Risk: the file's word is quoted before it is masked.
func TestASettingsFindingSaysNoListedName(t *testing.T) {
	t.Parallel()
	for secret, mark := range saidNot() {
		files := goodTables(t)
		files[".gragas/settings.json"] = `{"x\t` + secret + `":1}` + "\n"
		w, root := validateWorld(t, files)
		w.SeedOutside("/names", madeUpName+"\n")
		v, err := coreapi.Validate(t.Context(), w.Ports(), root, "/names")
		if err != nil || len(v.Findings) != 1 || strings.Contains(v.Findings[0].Msg+v.Findings[0].Entity, mark) {
			t.Errorf("Validate = %+v, %v", v.Findings, err)
		}
	}
}
