package coreapi_test

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
)

const (
	// after a character a screen does not show, a name joins its escape
	hiddenName  = "\u202e" + madeUpName
	madeUpLogin = "https://someone:madeupsecret@example.test/r"
	aHash       = "t2:0000000000000000000000000000000000000000000000000000000000000000"
)

// pinWith is a canonical pin with the value of one member, or a whole member,
// replaced.
func pinWith(t *testing.T, key, source, tags, version string) string {
	t.Helper()
	return `{"format":1,` + key + `"rulebooks":[{"name":"x","source":` + source + `,"version":` + version + `}],"tags":` + tags + "}\n"
}

// refusedPins is a pin for each place a refusal quotes a word of it, the word
// being v.
func refusedPins(t *testing.T, v string) map[string]string {
	t.Helper()
	q := func(s string) string { return `"` + s + `"` }
	source, tags, one := q("https://example.test/r.git"), `["part:go"]`, q("1.0.0")
	list := `["` + v + `"]`
	const entry = `"rulebooks":[{"name":"x","source":"r"}],"tags":["part:go"]`
	return map[string]string{
		"format":                         `{"format":` + q(v) + `,` + entry + "}\n",
		"an unknown member":              `{"format":1,` + entry + `,` + q(v) + ":1}\n",
		"an unknown member of the entry": onePin(`"name":"x","source":"r",`+q(v)+`:1`, `"part:go"`),
		"a member named twice":           "{" + q(v) + ":1," + q(v) + ":2}\n",
		"a version not a string":         pinWith(t, "", source, tags, list),
		"a version starting at v":        pinWith(t, "", source, tags, q("v"+v)),
		"a version that is none":         pinWith(t, "", source, tags, q(v)),
		"a key":                          pinWith(t, `"key":`+q(v)+`,`, source, tags, one),
		"tags not a list":                pinWith(t, "", source, q(v), one),
		"a tag not a string":             pinWith(t, "", source, "["+list+"]", one),
		"a tag with no dimension":        pinWith(t, "", source, list, one),
		"a source":                       pinWith(t, "", q(v), tags, one),
	}
}

// TestARefusalHidesAListedName: each word a refusal of the pin or of the checks
// file quotes is masked before it is escaped. Risk: the refusal says a listed
// name behind a character that joins it to its escape.
func TestARefusalHidesAListedName(t *testing.T) {
	t.Parallel()
	e := explainWorld(t, nil)
	e.SeedOutside("/names", madeUpHash())
	refusals := map[string]func() error{
		"a rule of the checks file": func() error {
			_, err := project.ParseHeldChecks(checksFile, []byte(jsonLine(`{"format":1,"checks":[{"rule":"`+hiddenName+`","command":"","wired":{"file":".husky/pre-commit"}}]}`)))
			return err
		},
		"a member of the lock twice": func() error {
			_, err := project.ReadLockRecord(".gragas/lock.json", []byte(`{"`+hiddenName+`":1,"`+hiddenName+`":2}`+"\n"))
			return err
		},
		"a version of the lock": func() error {
			_, err := project.ReadLockRecord(".gragas/lock.json", []byte(`{"format":3,"release":"x","version":"`+hiddenName+`"}`+"\n"))
			return err
		},
		"two refused files": func() error {
			twice := []byte(`{"` + hiddenName + `":1,"` + hiddenName + `":2}` + "\n")
			_, baselines := project.ParseBaselines(".gragas/baselines.json", twice)
			_, checks := project.ParseHeldChecks(checksFile, twice)
			return errors.Join(baselines, checks)
		},
		// the reader says where by a pointer, which writes a / as ~1
		"a member named twice below one with a slash": func() error {
			_, err := project.ParseBaselines(".gragas/baselines.json", []byte(`{"a/`+madeUpName+`":{"x":1,"x":2}}`+"\n"))
			return err
		},
		"a member of the pin named twice below another": func() error {
			_, err := project.ParsePin(e.Ports().FileNames, ".gragas/pin.json", []byte(`{"a/`+madeUpName+`":{"x":1,"x":2}}`+"\n"))
			return err
		},
		"two refused files said in one": func() error {
			twice := []byte(`{"` + hiddenName + `":1,"` + hiddenName + `":2}` + "\n")
			_, baselines := project.ParseBaselines(".gragas/baselines.json", twice)
			_, checks := project.ParseHeldChecks(checksFile, twice)
			return fmt.Errorf("%w; %w", baselines, checks)
		},
		"a member of the checks file twice": func() error {
			_, err := project.ParseHeldChecks(checksFile, []byte(`{"`+hiddenName+`":1,"`+hiddenName+`":2}`+"\n"))
			return err
		},
	}
	for where, pin := range refusedPins(t, hiddenName) {
		refusals[where] = func() error {
			_, err := project.ParsePin(e.Ports().FileNames, ".gragas/pin.json", []byte(pin))
			return err
		}
	}
	for where, refused := range refusals {
		for list, namesFile := range map[string]string{"the list": "/names", "a list that cannot be read": "/broken"} {
			if namesFile == "/broken" {
				e.SeedOutside("/broken", "re:(\n")
			}
			err := refused()
			if err == nil {
				t.Errorf("%s: not refused", where)
				continue
			}
			got := coreapi.MaskedRefusal(e.Ports().Owned, namesFile, err).Error()
			// the refusal of a key quotes nothing of its value, and the pin's of
			// a member named twice says the member and none that it is below
			unsaid := where == "a key" || where == "a member of the pin named twice below another"
			if strings.Contains(got, madeUpName) || !strings.Contains(got, "<name>") && !unsaid {
				t.Errorf("%s, with %s: %q", where, list, got)
			}
		}
	}
}

// TestARefusalHidesALogin: and a login in a quoted word is not shown, with no
// list named.
func TestARefusalHidesALogin(t *testing.T) {
	t.Parallel()
	e := explainWorld(t, nil)
	pins := refusedPins(t, madeUpLogin)
	pins["a comma forgotten below a login"] = `{"` + madeUpLogin + `":{"x":1 "y":2}}` + "\n"
	pins["a member named twice below a login"] = `{"` + madeUpLogin + `":{"x":1,"x":2}}` + "\n"
	// past 100 bytes the reader cuts a pointer in its middle, and the @ with it
	long := "https://someone:madeupsecret" + strings.Repeat("q", 28) + "@example.test/" + strings.Repeat("p", 60)
	pins["a long login, cut by the reader"] = `{"` + long + `":{"x":1,"x":2}}` + "\n"
	for where, pin := range pins {
		_, err := project.ParsePin(e.Ports().FileNames, ".gragas/pin.json", []byte(pin))
		if err == nil || strings.Contains(err.Error(), "madeupsecret") {
			t.Errorf("%s: %v", where, err)
		}
	}
}

// TestEachPartOfAPointerIsHiddenByItself: two patterns, one for each part of a
// pointer, which the baselines' reader says and the pin's does not. Risk: the
// pointer masked for one part is said with the other.
func TestEachPartOfAPointerIsHiddenByItself(t *testing.T) {
	t.Parallel()
	e := explainWorld(t, nil)
	e.SeedOutside("/two", "\\bfoo\\b\norg/bar\n")
	twice := []byte(`{"foo":{"org/bar":{"x":1,"x":2}}}` + "\n")
	_, err := project.ParseBaselines(".gragas/baselines.json", twice)
	got := coreapi.MaskedRefusal(e.Ports().Owned, "/two", err).Error()
	if strings.Contains(got, "foo") || strings.Contains(got, "org") || !strings.Contains(got, "<name>") {
		t.Errorf("%q", got)
	}
	_, err = project.ParsePin(e.Ports().FileNames, ".gragas/pin.json", twice)
	if got := err.Error(); strings.Contains(got, "foo") || strings.Contains(got, "org") || !strings.Contains(got, "is written again") {
		t.Errorf("the pin: %q", got)
	}
}

// TestAWordThatMayHoldASecretStaysHidden: a login in any word is not shown,
// with a list, with none and with one that cannot be read, however JSON writes
// it. Risk: a name written another way is read as no login.
func TestAWordThatMayHoldASecretStaysHidden(t *testing.T) {
	t.Parallel()
	e := explainWorld(t, nil)
	e.SeedOutside("/names", madeUpHash())
	e.SeedOutside("/broken", "re:(\n")
	pins := refusedPins(t, "https://"+madeUpName+":zq1x@example.test/r")
	// JSON's other ways to write a name: an escaped slash, a surrogate pair
	for where, name := range map[string]string{
		"slashes escaped":  `https:\/\/someone:zq1x@example.test\/r`,
		"a surrogate pair": `https://someone:zq1x@example.test/\ud83d\ude00`,
	} {
		pins["a member named twice, "+where] = `{"` + name + `":1,"` + name + `":2}` + "\n"
	}
	for where, pin := range pins {
		for _, namesFile := range []string{"", "/names", "/broken"} {
			_, err := project.ParsePin(e.Ports().FileNames, ".gragas/pin.json", []byte(pin))
			if err == nil {
				t.Errorf("%s: not refused", where)
				continue
			}
			if got := coreapi.MaskedRefusal(e.Ports().Owned, namesFile, err).Error(); strings.Contains(got, "zq1x") {
				t.Errorf("%s, with the list %q: %q", where, namesFile, got)
			}
		}
	}
}

// TestALocksMemberThatIsALoginIsHidden: and one in the name of a member of the
// lock. Risk: the reader's words are said as they stand.
func TestALocksMemberThatIsALoginIsHidden(t *testing.T) {
	t.Parallel()
	_, err := project.ReadLockRecord(".gragas/lock.json", []byte(`{"`+madeUpLogin+`":1}`+"\n"))
	if err == nil || strings.Contains(err.Error(), "madeupsecret") {
		t.Error(err)
	}
}

// TestOnlyOneWayLeadsToTheProjectReaders: a command of this package that calls
// one itself would hand on a refusal unmasked.
func TestOnlyOneWayLeadsToTheProjectReaders(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	readers := []string{"Load", "LoadPin", "ReadRecords", "ParseState", "ParseBaselines", "AtLock", "ScopeOf", "Packages", "Fetch", "FetchPlan", "Place"}
	read := 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "refusals.go" {
			continue
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		read++
		ast.Inspect(file, func(n ast.Node) bool {
			s, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := s.X.(*ast.Ident); ok && x.Name == "project" && slices.Contains(readers, s.Sel.Name) {
				// the ledger hands its parser on as a value and masks where it calls it
				if name == "ledger.go" && strings.HasPrefix(s.Sel.Name, "Parse") {
					return true
				}
				t.Errorf("%s:%s reads with project.%s: use the one in refusals.go", name, strconv.Itoa(set.Position(s.Pos()).Line), s.Sel.Name)
			}
			return true
		})
	}
	if read == 0 {
		t.Fatal("no file was read")
	}
}
