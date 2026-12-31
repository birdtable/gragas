package proof_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

func TestTheProjectsExamplesReplaceThePairOfTheirLanguage(t *testing.T) {
	t.Parallel()
	release := map[string]string{
		"pairs/a.b.1/1/good.go": "package a\n", "pairs/a.b.1/1/bad.go": "package b\n", "pairs/a.b.1/1/bad-2.go": "package c\n",
		"pairs/a.b.1/2/good.ts": "const a = 1\n", "pairs/a.b.1/2/bad.ts": "var a = 1\n",
		"pairs/a.b.2/1/good.go": "package a\n", "pairs/a.b.2/1/bad.go": "package b\n",
		"pairs/a.b.2/2/good.go": "package a\n", "pairs/a.b.2/2/bad.go": "package b\n",
		"pairs/a.b.3/1/good/x.go": "package a\n", "pairs/a.b.3/1/bad/x.go": "package b\n",
	}
	two := rule("a.b.1", 1)
	two.Pairs = append(two.Pairs, model.Pair{Number: 2, Target: model.TargetSource})
	targets := rule("a.b.2", 1)
	targets.Pairs = append(targets.Pairs, model.Pair{Number: 2, Target: model.TargetType("config")})
	loaded, err := proof.LoadPairs(nil, treeOf(release), fileNames(), "r", []model.Rule{two, targets, rule("a.b.3", 1)})
	if err != nil || len(loaded.Findings) != 0 {
		t.Fatalf("LoadPairs: %v, %v", msgs(loaded), err)
	}
	project := treeOf(map[string]string{
		"app/ex/good.go": "package mine\n", "app/ex/bad.go": "package theirs\n", "app/ex/big.go": strings.Repeat("a", proof.MostExample+1),
		"app/ex/good.py": "a = 1\n", "app/ex/bad.py": "a = 2\n", "app/in/good.go": "package in\n",
	})
	own := proof.Own{Tree: project, Root: "p", Folder: "app", Barred: func(file string) string {
		if strings.HasPrefix(file, "in/") {
			return "lies in in, a project of its own"
		}
		return ""
	}}
	mine := model.PinExamples{Good: "ex/good.go", Bad: "ex/bad.go"}

	got, findings, err := own.Replace(loaded.Pairs, map[model.RuleID]model.PinExamples{"a.b.1": mine})
	if err != nil || len(findings) != 0 {
		t.Fatalf("Replace = %v, %v", findings, err)
	}
	first := got[0]
	if string(first.Good.Data) != "package mine\n" || string(first.Bad.Data) != "package theirs\n" || first.Good.Name != "good.go" ||
		len(first.MoreBad) != 0 || first.Own == nil || *first.Own != mine || first.Digest == loaded.Pairs[0].Digest {
		t.Errorf("the .go pair = %+v; want the project's two files, no further bad example and another digest", first)
	}
	if !reflect.DeepEqual(got[1:], loaded.Pairs[1:]) || string(loaded.Pairs[0].Good.Data) != "package a\n" {
		t.Errorf("Replace changed a pair of another language or rule, or the pairs it was given")
	}

	for id, c := range map[model.RuleID]struct {
		examples model.PinExamples
		want     string
	}{
		"a.b.2": {mine, "more than one target (config, source)"},
		"a.b.3": {mine, "is a folder"},
		"a.b.1": {model.PinExamples{Good: "ex/good.py", Bad: "ex/bad.py"}, `no ".py" example`},
	} {
		got, findings, err := own.Replace(loaded.Pairs, map[model.RuleID]model.PinExamples{id: c.examples})
		if err != nil || len(findings) != 1 || !strings.Contains(findings[0].Msg, c.want) || !reflect.DeepEqual(got, loaded.Pairs) {
			t.Errorf("%s: Replace = %v, %v; want one finding with %q and the release's pairs", id, findings, err, c.want)
		}
	}
	for bad, want := range map[string]string{"ex/gone.go": "ex/gone.go is not there", "ex/big.go": "cannot be read", "in/good.go": "a project of its own"} {
		got, findings, err := own.Replace(loaded.Pairs, map[model.RuleID]model.PinExamples{"a.b.1": {Good: "ex/good.go", Bad: bad}})
		if err != nil || len(findings) != 1 || !strings.Contains(findings[0].Msg, want) || !reflect.DeepEqual(got, loaded.Pairs) {
			t.Errorf("%s: Replace = %v, %v; want one finding with %q and the release's pairs", bad, findings, err, want)
		}
	}
}

// TestAnExamplesLanguagePassesALastTxt: a last .txt that keeps a compiler away
// says nothing of the language, on either side; a file that is .txt and no more
// is of that language. Risk: a project's Go example that replaces no Go pair.
func TestAnExamplesLanguagePassesALastTxt(t *testing.T) {
	t.Parallel()
	loaded, err := proof.LoadPairs(nil, treeOf(map[string]string{
		"pairs/a.b.1/1/good.go": "package a\n", "pairs/a.b.1/1/bad.go": "package b\n",
		"pairs/a.b.4/1/good.go.txt": "package a\n", "pairs/a.b.4/1/bad.go.txt": "package b\n",
		"pairs/a.b.5/1/good.txt": "words\n", "pairs/a.b.5/1/bad.txt": "other words\n",
	}), fileNames(), "r", []model.Rule{rule("a.b.1", 1), rule("a.b.4", 1), rule("a.b.5", 1)})
	if err != nil || len(loaded.Findings) != 0 {
		t.Fatalf("LoadPairs: %v, %v", msgs(loaded), err)
	}
	own := proof.Own{Root: "p", Folder: "app", Barred: func(string) string { return "" }, Tree: treeOf(map[string]string{
		"app/ex/good.go": "package mine\n", "app/ex/bad.go": "package theirs\n", "app/ex/bad.go.txt": "package theirs\n",
		"app/ex/good.txt": "mine\n", "app/ex/bad.txt": "theirs\n",
	})}
	mine := model.PinExamples{Good: "ex/good.go", Bad: "ex/bad.go"}
	// a last .txt that keeps a compiler away says nothing of the language, on
	// either side; a file that is .txt and no more is of that language
	for name, c := range map[string]struct {
		id         model.RuleID
		examples   model.PinExamples
		file, data string
	}{
		"the release's side has it": {"a.b.4", mine, "good.go.txt", "package mine\n"},
		"the project's side has it": {"a.b.1", model.PinExamples{Good: "ex/good.go", Bad: "ex/bad.go.txt"}, "good.go", "package mine\n"},
		"plain .txt on both sides":  {"a.b.5", model.PinExamples{Good: "ex/good.txt", Bad: "ex/bad.txt"}, "good.txt", "mine\n"},
	} {
		got, findings, err := own.Replace(loaded.Pairs, map[model.RuleID]model.PinExamples{c.id: c.examples})
		at := slices.IndexFunc(got, func(p proof.Pair) bool { return p.Rule == c.id })
		if err != nil || len(findings) != 0 || got[at].Good.Name != c.file || string(got[at].Good.Data) != c.data {
			t.Errorf("%s: %v, %v, %+v", name, findings, err, got[at])
		}
	}
	// .txt alone is no other language's guard
	_, findings, err := own.Replace(loaded.Pairs, map[model.RuleID]model.PinExamples{"a.b.4": {Good: "ex/good.txt", Bad: "ex/bad.txt"}})
	if err != nil || len(findings) != 1 || !strings.Contains(findings[0].Msg, `no ".txt" example`) {
		t.Errorf("a .txt example over a .go.txt pair: %v, %v", findings, err)
	}
}

// TestAReasonHoldsThePathAsTheCallersSayHasIt: the caller's say has the path
// before it is escaped, so a listed name with an invisible character in it is
// still seen as the name.
func TestAReasonHoldsThePathAsTheCallersSayHasIt(t *testing.T) {
	t.Parallel()
	const name = "ac\u200bme"
	said := ""
	own := proof.Own{Say: func(s string) string { said = s; return strings.ReplaceAll(s, name, "[name]") },
		Barred: func(string) string { return "is not read" }}
	pairs := []proof.Pair{{Rule: "a.b.1", Good: proof.Example{Name: "good.go"}, Bad: proof.Example{Name: "bad.go"}}}
	_, findings, err := own.Replace(pairs, map[model.RuleID]model.PinExamples{"a.b.1": {Good: name + "/good.go", Bad: name + "/bad.go"}})
	if err != nil || len(findings) == 0 || strings.Contains(findings[0].Msg, "200b") || !strings.Contains(findings[0].Msg, "[name]") || !strings.Contains(said, name) {
		t.Errorf("the reasons = %+v, %v after the say was given %q", findings, err, said)
	}
}
