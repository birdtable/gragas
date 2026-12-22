package contract_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// TestAPathThatIsNotUTF8IsRefusedWhereItGoesIntoADocument: a file name that is
// not UTF-8 is written into no document, where a replacement character would
// give two files one name. The refusal names the file escaped and says what to
// do. Control: a name that holds the replacement character itself is a name.
func TestAPathThatIsNotUTF8IsRefusedWhereItGoesIntoADocument(t *testing.T) {
	t.Parallel()
	const bad = "src/a\xffb.go"
	tool := contract.Tool{Name: "gragas", Checks: []contract.Check{{ID: "go.errors.1", Text: "wrap"}}}
	for name, write := range map[string]func(file string) ([]byte, error){
		"a finding": func(file string) ([]byte, error) {
			return contract.EncodeFindings(tool, []contract.Result{{Check: "go.errors.1", File: file, Msg: "m"}})
		},
		"a plan": func(file string) ([]byte, error) {
			return contract.Encode(contract.Plan, mc.PlanDocument{Plan: mc.Plan{Writes: []mc.PlanWrites{{Path: mc.Path(file), What: "w"}}}})
		},
		"a rule's scope": func(file string) ([]byte, error) {
			return contract.Encode(contract.Bundle, mc.BundleDocument{Rules: []mc.Rule{{Scope: &mc.RuleScope{Paths: []mc.Path{mc.Path(file)}}}}})
		},
		"a pair's path": func(file string) ([]byte, error) {
			return contract.Encode(contract.Bundle, mc.BundleDocument{Bindings: []mc.Binding{{PairPath: mc.PathOrEmpty(file)}}})
		},
	} {
		out, err := write(bad)
		if err == nil || out != nil {
			t.Errorf("%s of %q: %d bytes, %v; want it refused", name, bad, len(out), err)
			continue
		}
		for _, want := range []string{`"src/a\xffb.go"`, "rename the file or leave it out"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v; want it to say %s", name, err, want)
			}
		}
		if _, err := write("src/a\ufffdb.go"); err != nil {
			t.Errorf("control: %s of a name holding U+FFFD: %v", name, err)
		}
	}
}
