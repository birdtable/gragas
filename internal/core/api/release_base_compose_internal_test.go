package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheFilesOfARulebookOnABase: the base's rules that stay come before the
// rulebook's own, a row both layers write stands once, the rulebook keeps its
// identity and lists every layer below it, and a file that is no table and
// differs is refused. Planted failure: the own files replace the base's.
func TestTheFilesOfARulebookOnABase(t *testing.T) {
	t.Parallel()
	compose := baseCompose{
		at:    model.Base{Name: "company", Version: "1.0.0", Fingerprint: "sha256:bb"},
		below: []model.Base{{Name: "acme", Version: "2.0.0", Fingerprint: "sha256:aa"}},
		kept:  []model.Rule{{ID: "go.a", Aliases: []model.RuleID{"go.old"}}},
	}
	base := map[string][]byte{
		"rulebook.json":            []byte(`{"name":"company"}`),
		"history.jsonl":            []byte("{\"base\":1}\n"),
		"code/go/rules/all.jsonl":  []byte("{\"id\":\"go.a\",\"replaced_by\":\"go.left\",\"relations\":{\"depends\":[\"go.left\"],\"relates\":[\"go.old\",\"go.left\"]}}\n{\"id\":\"go.left\"}\n"),
		"rule_relations.jsonl":     []byte("{\"rule_id\":\"go.a\",\"related_rule_id\":\"go.left\"}\n"),
		"code/go/rules/gone.jsonl": []byte("{\"id\":\"go.also\"}\n"),
		"tags.jsonl":               []byte("{\"tag_id\":\"go\",\"position\":1}\n"),
		"guide.md":                 []byte("base\n"),
	}
	own := map[string][]byte{
		"rulebook.json":           []byte(`{"name":"team","base":{"name":"company"}}`),
		"code/go/rules/all.jsonl": []byte("{\"id\":\"go.own\"}\n"),
		"tags.jsonl":              []byte("{\"position\":1,\"tag_id\":\"go\"}\n{\"tag_id\":\"ts\",\"position\":2}\n"),
	}
	got, err := compose.files(own, base)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"code/go/rules/all.jsonl": "{\"id\":\"go.own\"}\n{\"id\":\"go.a\",\"statement\":\"\",\"relations\":{\"relates\":[\"go.old\"]},\"from\":\"company\"}\n",
		"tags.jsonl":              "{\"position\":1,\"tag_id\":\"go\"}\n{\"tag_id\":\"ts\",\"position\":2}\n",
		"guide.md":                "base\n",
	} {
		if string(got[name]) != want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got[name], want)
		}
	}
	for _, gone := range []string{"code/go/rules/gone.jsonl", "history.jsonl", "rule_relations.jsonl"} {
		if _, ok := got[gone]; ok {
			t.Errorf("%s is held", gone)
		}
	}
	identity := strings.Join(strings.Fields(string(got["rulebook.json"])), "")
	want := `"bases":[{"fingerprint":"sha256:aa","name":"acme","version":"2.0.0"},{"fingerprint":"sha256:bb","name":"company","version":"1.0.0"}]`
	if !strings.Contains(identity, want) || !strings.Contains(identity, `"name":"team"`) {
		t.Errorf("rulebook.json: %s", identity)
	}
	for name, chain := range map[string][]model.Base{
		"team":    {{Name: "team"}},
		"twice":   {{Name: "a"}, {Name: "a"}},
		"at most": {{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}, {Name: "e"}, {Name: "f"}, {Name: "g"}, {Name: "h"}},
	} {
		if err := wholeChain("team", chain); err == nil {
			t.Errorf("%s: a chain that is taken", name)
		}
	}
	if err := wholeChain("team", []model.Base{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}, {Name: "e"}, {Name: "f"}, {Name: "g"}}); err != nil {
		t.Errorf("seven bases: %v", err)
	}
	if _, err := baseOwnLines(map[string][]byte{"code/go/rules/all.jsonl": []byte("{\"id\":\"go.own\",\"from\":\"acme\"}\n")}); err == nil {
		t.Error("an own line that claims a rulebook is taken")
	}
	own["guide.md"] = []byte("mine\n")
	if _, err := compose.files(own, base); err == nil || !strings.Contains(err.Error(), "guide.md") {
		t.Errorf("two files of one name that differ: %v", err)
	}
}
