package proof_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// TestAListOfModulePathsRefusals reads a project's list of module paths, changed at one place each.
//
// Risk: a line that takes no module, or each of them, stands in the list and nobody is told; or a refusal says a
// private name.
func TestAListOfModulePathsRefusals(t *testing.T) {
	t.Parallel()
	const blank = "line 2: a blank, a *, a backslash or a character that does not print"
	for name, c := range map[string]struct{ text, want string }{
		"two lines":                 {"example.org/team\n@team\n", ""},
		"no line end":               {"example.org/team\n@team", ""},
		"as large as may be":        {strings.Repeat("a", 1<<20), ""},
		"too large":                 {strings.Repeat("a", 1<<20+1), "over 1 MiB"},
		"no byte":                   {"", "holds nothing"},
		"a line end alone":          {"\n", "line 1: an empty line"},
		"an empty line":             {"example.org/team\n\n@team\n", "line 2: an empty line"},
		"an empty line at the end":  {"example.org/team\n\n", "line 2: an empty line"},
		"a line twice":              {"example.org/acme\n@team\nexample.org/acme\n", "line 3: a line that is there already"},
		"a blank":                   {"example.org/team\nexample.org/acme tool\n", blank},
		"a blank at the end":        {"example.org/team\nexample.org/acme \n", blank},
		"a tab":                     {"example.org/team\n\texample.org/acme\n", blank},
		"a carriage return":         {"example.org/team\nexample.org/acme\r\n", blank},
		"a star":                    {"example.org/team\nexample.org/acme/*\n", blank},
		"a backslash":               {"example.org/team\nexample.org\\acme\n", blank},
		"a space that has no width": {"example.org/team\nexample.org/acme\u200b\n", blank},
		"no UTF-8":                  {"example.org/team\nexample.org/acme\xff\n", blank},
		"a / at the start":          {"example.org/team\n/acme\n", "line 2: a / at its start or its end"},
		"a / at the end":            {"example.org/team\nexample.org/acme/\n", "line 2: a / at its start or its end"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := proof.ReadModuleList("supply/private.txt", []byte(c.text))
			held(t, name, err, c.want)
		})
	}
}

// TestAPrefixOfAListEndsWhereAPartOfThePathEnds asks a list for modules beside, at and under its lines.
//
// Risk: a dependency is passed over because its name begins as a private one does.
func TestAPrefixOfAListEndsWhereAPartOfThePathEnds(t *testing.T) {
	t.Parallel()
	l, err := proof.ReadModuleList("supply/private.txt", []byte("example.org/team\n@team\n"))
	if err != nil || l.Len() != 2 {
		t.Fatalf("got %d lines and %v, want 2", l.Len(), err)
	}
	for module, want := range map[string]struct{ has, under bool }{
		"example.org/team":          {true, true},
		"example.org/team/tool":     {false, true},
		"example.org/team/tool/v2":  {false, true},
		"example.org/teamwork":      {false, false},
		"example.org":               {false, false},
		"www.example.org/team/tool": {false, false},
		"@team/kit":                 {false, true},
		"@teamwork/kit":             {false, false},
		"team":                      {false, false},
	} {
		if has, under := l.Has(module), l.Under(module); has != want.has || under != want.under {
			t.Errorf("%s: has %t, under %t, want %t and %t", module, has, under, want.has, want.under)
		}
	}
	var none *proof.ModuleList
	if none.Len() != 0 || none.Has("example.org/team") || none.Under("example.org/team") {
		t.Error("no list takes a module")
	}
}
