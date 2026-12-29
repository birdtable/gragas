package link_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// cleanCheckers is a rulebook at its repository's root, an overlay that
// imports shared-go: a row for its own checker code, whose folder holds it, a
// row for an import's by reference, a binding that names its own, and the
// parent's and the import's checker code handed in. Every finding below is one
// change of it.
func cleanCheckers() link.CheckerCode {
	return link.CheckerCode{
		Table:   "checkers.jsonl",
		Named:   []string{"own-plugin", "shared-analyzer"},
		Listing: []string{"checkers/own-plugin/plugin.so", "checkers/own-plugin/testdata/case.txt"},
		Rows: []model.CheckerRecord{
			{Name: "own-plugin", Tool: "lint-a", Publisher: "alex", Licence: "Apache-2.0"},
			{Name: "shared-analyzer", Tool: "lint-a", Publisher: "sam", From: "shared-go"},
		},
		Book: model.Book{
			Identity: model.RulebookIdentity{
				Name: "acme-go", Extends: &model.Extends{Rulebook: "base-go", Version: "1.0.0"},
				Imports: []model.Import{{Rulebook: "shared-go", Version: "2.0.0"}},
			},
			Rules: []model.Rule{{ID: "acme.errors.1", Bindings: []model.Binding{{Tool: "lint-a", Key: "own", Checker: "own-plugin"}}}},
		},
		Parent:  &link.Imported{Rulebook: "base-go", Code: []model.CheckerArtifact{{Name: "parent-plugin", Publisher: "pat", Tool: "lint-a"}}},
		Imports: []link.Imported{{Rulebook: "shared-go", Code: []model.CheckerArtifact{{Name: "shared-analyzer", Publisher: "sam", Tool: "lint-a"}}}},
	}
}

// putRow puts r in the table, in the place of the row of its name.
func putRow(in *link.CheckerCode, r model.CheckerRecord) {
	in.Rows = slices.DeleteFunc(in.Rows, func(have model.CheckerRecord) bool { return have.Name == r.Name })
	in.Rows = append(in.Rows, r)
	if !slices.Contains(in.Named, r.Name) {
		in.Named = append(in.Named, r.Name)
	}
}

// putOwn gives the rulebook checker code of its own by name: its row, and its
// code in its folder.
func putOwn(in *link.CheckerCode, name string) {
	putRow(in, model.CheckerRecord{Name: name, Tool: "lint-a", Publisher: "alex", Licence: "Apache-2.0"})
	in.Listing = append(in.Listing, "checkers/"+name+"/plugin.so")
}

// putRef is a row that takes name from another rulebook, by publisher.
func putRef(in *link.CheckerCode, name, from, publisher string) {
	putRow(in, model.CheckerRecord{Name: name, Tool: "lint-a", Publisher: publisher, From: from})
}

// takeOut takes every file at or below path out of the folder.
func takeOut(in *link.CheckerCode, path string) {
	in.Listing = slices.DeleteFunc(in.Listing, func(p string) bool { return p == path || strings.HasPrefix(p, path+"/") })
}

// dropChecker takes name's folder and its row out.
func dropChecker(in *link.CheckerCode, name string) {
	takeOut(in, "checkers/"+name)
	in.Rows = slices.DeleteFunc(in.Rows, func(r model.CheckerRecord) bool { return r.Name == name })
	in.Named = slices.DeleteFunc(in.Named, func(n string) bool { return n == name })
}

// carry has the import at i carry the checker code name by publisher.
func carry(in *link.CheckerCode, i int, name, publisher string) {
	in.Imports[i].Code = append(in.Imports[i].Code, model.CheckerArtifact{Name: name, Publisher: publisher, Tool: "lint-a"})
}

// unCarry has the import at i carry name no more.
func unCarry(in *link.CheckerCode, i int, name string) {
	in.Imports[i].Code = slices.DeleteFunc(in.Imports[i].Code, func(a model.CheckerArtifact) bool { return a.Name == name })
}

// secondImport is other-go, imported and handed in beside shared-go.
func secondImport(in *link.CheckerCode) {
	in.Book.Identity.Imports = append(in.Book.Identity.Imports, model.Import{Rulebook: "other-go", Version: "1.0.0"})
	in.Imports = append(in.Imports, link.Imported{Rulebook: "other-go"})
}

// bind has the rulebook's one rule name the checker code name.
func bind(in *link.CheckerCode, name string) { in.Book.Rules[0].Bindings[0].Checker = name }

// checkerPlants are the findings about checker code, each as one change of the
// clean rulebook and what its findings say.
func checkerPlants() map[string]struct {
	plant func(in *link.CheckerCode)
	says  []string
} {
	return map[string]struct {
		plant func(in *link.CheckerCode)
		says  []string
	}{
		"code no row lists": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/stray/stray.so", "checkers/stray/more.so")
		}, []string{"checker code in checkers/stray/ has no declaration, so a consumer's tools would load code the rulebook does not declare (fix: give it a row in checkers.jsonl by its name, tool, publisher and tests"}},
		"code with a row, in a rulebook a folder down": {func(in *link.CheckerCode) {
			in.Named = nil
		}, []string{"checker code in checkers/own-plugin/ stands in the rulebook's own folder, and its row in checkers.jsonl declares checkers/own-plugin/ at the repository's root (fix: move it to checkers/own-plugin/ at the repository's root"}},
		"code straight under checkers/": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/loose.so")
		}, []string{"stands straight under checkers/"}},
		"a repository's folder in an artifact": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/own-plugin/.git/HEAD", "checkers/own-plugin/.git/config")
		}, []string{"checkers/own-plugin/.git: a repository's own .git stands under checkers/"}},
		"a linked checkout's file below an artifact, in capitals": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/own-plugin/testdata/.GIT")
		}, []string{"checkers/own-plugin/testdata/.GIT: a repository's own .git stands under checkers/"}},
		"a .git straight under checkers/": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/.git/plugin.so")
		}, []string{"checkers/.git: a repository's own .git stands under checkers/"}},
		"a .git in the folder of a row by reference": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/shared-analyzer/.git")
		}, []string{"checkers/shared-analyzer/.git: a repository's own .git stands under checkers/"}},
		"a binding that names no row": {func(in *link.CheckerCode) {
			bind(in, "ghost-plugin")
		}, []string{"acme.errors.1's lint-a binding names the checker code ghost-plugin, which the rulebook does not declare"}},
		"a binding of another tool": {func(in *link.CheckerCode) {
			in.Book.Rules[0].Bindings[0].Tool = "lint-b"
		}, []string{"names the checker code own-plugin, which is declared for lint-a"}},
		"an import's check with no row": {func(in *link.CheckerCode) {
			dropChecker(in, "shared-analyzer")
		}, []string{"the import shared-go brings the checker code shared-analyzer by sam, and this rulebook does not declare it"}},
		"an import's second check, with no row": {func(in *link.CheckerCode) {
			in.Imports[0].Code = append(in.Imports[0].Code, model.CheckerArtifact{Name: "shared-policy", Publisher: "sam", Tool: "lint-c"})
		}, []string{"the import shared-go brings the checker code shared-policy by sam, and this rulebook does not declare it"}},
		"an import's check by another publisher": {func(in *link.CheckerCode) {
			putRef(in, "shared-analyzer", "shared-go", "kim")
		}, []string{"brings the checker code shared-analyzer by sam, and this rulebook does not declare it", "shared-analyzer by kim is declared from shared-go, which carries no such artifact"}},
		"a row from a rulebook it does not import": {func(in *link.CheckerCode) {
			in.Book.Identity.Imports = nil
		}, []string{"shared-analyzer is declared from shared-go, which the rulebook neither extends nor imports"}},
		"the rulebook's own check by its parent's name": {func(in *link.CheckerCode) {
			putOwn(in, "parent-plugin")
		}, []string{"parent-plugin is the parent base-go's checker code, and an overlay holds a name its parent carries only by reference from the parent"}},
		"a row from an import under the parent's name": {func(in *link.CheckerCode) {
			carry(in, 0, "parent-plugin", "sam")
			putRef(in, "parent-plugin", "shared-go", "sam")
			bind(in, "parent-plugin")
		}, []string{"parent-plugin is the parent base-go's checker code, and an overlay holds a name its parent carries only by reference",
			"parent-plugin is carried by the parent base-go and by shared-go; a rulebook can hold one"}},
		"a row from the parent by another publisher": {func(in *link.CheckerCode) {
			putRef(in, "parent-plugin", "base-go", "kim")
		}, []string{"parent-plugin is the parent base-go's checker code, and an overlay holds a name its parent carries only by reference",
			"parent-plugin by kim is declared from base-go, which carries no such artifact by that publisher"}},
		"a name the parent and an import both carry": {func(in *link.CheckerCode) {
			carry(in, 0, "parent-plugin", "sam")
		}, []string{"parent-plugin is carried by the parent base-go and by shared-go; a rulebook can hold one"}},
		"the rulebook's own check by an import's name": {func(in *link.CheckerCode) {
			carry(in, 0, "own-plugin", "sam")
		}, []string{"checkers.jsonl: own-plugin is this rulebook's own and also shared-go's; a rulebook can hold one"}},
		"code no row lists, under an import's name": {func(in *link.CheckerCode) {
			carry(in, 0, "shared-policy", "sam")
			in.Listing = append(in.Listing, "checkers/shared-policy/policy.so")
		}, []string{"checkers/shared-policy/ holds this rulebook's code with no declaration, and shared-policy is also shared-go's; a rulebook can hold one"}},
		"code no row lists, under the parent's name": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/parent-plugin/p.so")
		}, []string{"checker code in checkers/parent-plugin/ has no declaration, so a consumer's tools would load code the rulebook does not declare, under the name of the parent base-go's checker code"}},
		"a name handed in for code no row lists, under the parent's name": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/parent-plugin/p.so")
			in.Named = append(in.Named, "parent-plugin")
		}, []string{"checker code in checkers/parent-plugin/ has no declaration, so a consumer's tools would load code the rulebook does not declare, under the name of the parent base-go's checker code"}},
		"a name two imports carry, declared from one": {func(in *link.CheckerCode) {
			secondImport(in)
			carry(in, 1, "shared-analyzer", "kim")
		}, []string{"shared-analyzer is declared from shared-go and is also other-go's artifact; a rulebook can hold one"}},
		"a name two imports carry, with no row": {func(in *link.CheckerCode) {
			secondImport(in)
			carry(in, 0, "shared-policy", "sam")
			carry(in, 1, "shared-policy", "kim")
		}, []string{"shared-policy is carried by shared-go and other-go; a rulebook can hold one"}},
	}
}

// TestTheRowsOfATableDeclareTheCheckerCode (gates.plants.1): the clean control
// has no finding and a declaration for each row; each plant turns on its
// finding, and only it, and no advice names a file a rulebook doesn't have.
// Risk: checker code a consumer's tools load that no row lists, or a row that
// takes another rulebook's check under a publisher it doesn't have there.
func TestTheRowsOfATableDeclareTheCheckerCode(t *testing.T) {
	t.Parallel()
	decls, found := link.Checkers(cleanCheckers())
	if len(found) != 0 {
		t.Fatalf("the clean control has findings: %+v", found)
	}
	want := []model.Checker{
		{Format: model.FormatVersion, Name: "own-plugin", Tool: "lint-a", Publisher: "alex", Licence: "Apache-2.0"},
		{Format: model.FormatVersion, Name: "shared-analyzer", Tool: "lint-a", Publisher: "sam", From: "shared-go"},
	}
	if !slices.Equal(decls, want) {
		t.Fatalf("the rows declare %+v, want %+v", decls, want)
	}
	for name, c := range checkerPlants() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := cleanCheckers()
			c.plant(&in)
			_, found := link.Checkers(in)
			var said []string
			for _, f := range found {
				line := f.Entity + ": " + f.Msg + " (fix: " + f.Fix + ")"
				said = append(said, line)
				if strings.Contains(line, "checker.yaml") || strings.Contains(line, "rulebook.yaml") {
					t.Errorf("the finding names a file no rulebook has: %s", line)
				}
			}
			if len(said) != len(c.says) {
				t.Fatalf("got %d findings, want %d:\n%s", len(said), len(c.says), strings.Join(said, "\n"))
			}
			for _, w := range c.says {
				if !slices.ContainsFunc(said, func(line string) bool { return strings.Contains(line, w) }) {
					t.Errorf("no finding says %q:\n%s", w, strings.Join(said, "\n"))
				}
			}
		})
	}
}

// TestNothingFetchedChecksNoImportAndNoParent: with no parent and no import
// handed in, as on a live run until a fetch hands them in, a row from a pinned
// import is read and listed, and only the import's own half is not checked.
func TestNothingFetchedChecksNoImportAndNoParent(t *testing.T) {
	t.Parallel()
	in := cleanCheckers()
	in.Parent, in.Imports = nil, nil
	decls, found := link.Checkers(in)
	if len(found) != 0 || len(decls) != 2 {
		t.Errorf("with nothing fetched: %d declarations, findings %+v", len(decls), found)
	}
}

// TestASkippedImportCheckTurnsTheImportPlantGreen is the plant of the import
// check: the same input with the import's checker code dropped from what is
// handed in reads as clean, so the test above that hands it in is the one
// that holds S3.
func TestASkippedImportCheckTurnsTheImportPlantGreen(t *testing.T) {
	t.Parallel()
	in := cleanCheckers()
	carry(&in, 0, "shared-policy", "sam")
	if _, found := link.Checkers(in); len(found) != 1 {
		t.Fatalf("an import's undeclared artifact gave %d findings, want 1", len(found))
	}
	in.Imports = nil
	if _, found := link.Checkers(in); len(found) != 0 {
		t.Errorf("with the import not handed in, %d findings", len(found))
	}
}

// TestADeclarationFromTheParentIsTheParentsArtifactAndNoShadow: an overlay
// that declares its parent's artifact by reference from the parent, by the
// parent's publisher, and binds a rule to it, has no finding, even when an
// import carries the same name.
// Risk: an overlay rule its parent's checker code could never check.
func TestADeclarationFromTheParentIsTheParentsArtifactAndNoShadow(t *testing.T) {
	t.Parallel()
	in := cleanCheckers()
	putRef(&in, "parent-plugin", "base-go", "pat")
	bind(&in, "parent-plugin")
	carry(&in, 0, "parent-plugin", "sam")
	decls, found := link.Checkers(in)
	if len(found) != 0 || !slices.ContainsFunc(decls, func(c model.Checker) bool { return c.Name == "parent-plugin" && c.From == "base-go" }) {
		t.Errorf("a declaration from the parent: %d declarations, findings %+v", len(decls), found)
	}
}

// fixes are the ways out of a finding, each followed on the planted rulebook.
type fixes = map[string]func(in *link.CheckerCode)

// fromParent declares the parent's artifact from the parent.
func fromParent(in *link.CheckerCode) {
	dropChecker(in, "parent-plugin")
	putRef(in, "parent-plugin", "base-go", "pat")
}

// renameTo is the way out that keeps the rulebook's own code of the folder
// name under a name of its own, bound there where the rule named it.
func renameTo(in *link.CheckerCode, name, own string) {
	dropChecker(in, name)
	putOwn(in, own)
	if in.Book.Rules[0].Bindings[0].Checker == name {
		bind(in, own)
	}
}

// closurePlants are the findings about checker code with every way out their
// fix lines give.
func closurePlants() map[string]struct {
	plant func(in *link.CheckerCode)
	ways  fixes
} {
	return map[string]struct {
		plant func(in *link.CheckerCode)
		ways  fixes
	}{
		"code no row lists": {
			func(in *link.CheckerCode) { in.Listing = append(in.Listing, "checkers/stray-plugin/stray.so") },
			fixes{"give it a row": func(in *link.CheckerCode) { putOwn(in, "stray-plugin") }}},
		"code with a row, in a rulebook a folder down": {
			func(in *link.CheckerCode) { in.Named = nil },
			fixes{"move it to the root": func(in *link.CheckerCode) { takeOut(in, "checkers/own-plugin") }}},
		"a .git in an artifact": {
			func(in *link.CheckerCode) { in.Listing = append(in.Listing, "checkers/own-plugin/.git/HEAD") },
			fixes{"take it out": func(in *link.CheckerCode) { takeOut(in, "checkers/own-plugin/.git") }}},
		"code straight under checkers/": {
			func(in *link.CheckerCode) { in.Listing = append(in.Listing, "checkers/loose.so") },
			fixes{"move it into a folder with a row": func(in *link.CheckerCode) {
				takeOut(in, "checkers/loose.so")
				putOwn(in, "loose-plugin")
			}}},
		"the rulebook's own check by an import's name": {
			func(in *link.CheckerCode) { carry(in, 0, "own-plugin", "sam") },
			fixes{
				"rename yours and declare theirs there": func(in *link.CheckerCode) {
					renameTo(in, "own-plugin", "my-plugin")
					putRef(in, "own-plugin", "shared-go", "sam")
				},
				"drop the import's": func(in *link.CheckerCode) { unCarry(in, 0, "own-plugin") },
			}},
		"an import's check with no row": {
			func(in *link.CheckerCode) { carry(in, 0, "shared-policy", "sam") },
			fixes{"declare it by reference": func(in *link.CheckerCode) { putRef(in, "shared-policy", "shared-go", "sam") }}},
		"a name two imports carry, with no row": {
			func(in *link.CheckerCode) {
				secondImport(in)
				carry(in, 0, "shared-policy", "sam")
				carry(in, 1, "shared-policy", "kim")
			},
			fixes{"declare one and drop the other's": func(in *link.CheckerCode) {
				putRef(in, "shared-policy", "other-go", "kim")
				unCarry(in, 0, "shared-policy")
			}}},
		"a name two imports carry, declared from one": {
			func(in *link.CheckerCode) {
				secondImport(in)
				carry(in, 1, "shared-analyzer", "kim")
			},
			fixes{"drop the other's": func(in *link.CheckerCode) { unCarry(in, 1, "shared-analyzer") }}},
		"a row from no import": {
			func(in *link.CheckerCode) { in.Book.Identity.Imports = nil },
			fixes{
				"import it": func(in *link.CheckerCode) {
					in.Book.Identity.Imports = []model.Import{{Rulebook: "shared-go", Version: "2.0.0"}}
				},
				// Nothing fetches a rulebook the book does not import.
				"declare it as the rulebook's own": func(in *link.CheckerCode) {
					in.Imports = nil
					putOwn(in, "shared-analyzer")
				},
			}},
		"a row from no import, of a name an import carries": {
			func(in *link.CheckerCode) {
				carry(in, 0, "shared-policy", "sam")
				putRef(in, "shared-policy", "ghost-go", "sam")
			},
			fixes{"declare it from the import that carries it": func(in *link.CheckerCode) {
				putRef(in, "shared-policy", "shared-go", "sam")
			}}},
		"an import's check by another publisher": {
			func(in *link.CheckerCode) { putRef(in, "shared-analyzer", "shared-go", "kim") },
			fixes{"declare it by its own": func(in *link.CheckerCode) { putRef(in, "shared-analyzer", "shared-go", "sam") }}},
		// Code of the rulebook's own under a name another carries, with no
		// row, is renamed or the others' are dropped, and nothing is declared
		// by reference over it.
		"code no row lists, under an import's name": {
			func(in *link.CheckerCode) {
				carry(in, 0, "shared-policy", "sam")
				in.Listing = append(in.Listing, "checkers/shared-policy/policy.so")
			},
			fixes{
				"rename yours and declare theirs there": func(in *link.CheckerCode) {
					renameTo(in, "shared-policy", "my-policy")
					putRef(in, "shared-policy", "shared-go", "sam")
				},
				"drop theirs and declare yours": func(in *link.CheckerCode) {
					unCarry(in, 0, "shared-policy")
					putOwn(in, "shared-policy")
				},
			}},
		"code no row lists, under two imports' name": {
			func(in *link.CheckerCode) {
				secondImport(in)
				carry(in, 0, "shared-policy", "sam")
				carry(in, 1, "shared-policy", "kim")
				in.Listing = append(in.Listing, "checkers/shared-policy/policy.so")
			},
			fixes{
				"rename yours, declare one of theirs there and drop the other's": func(in *link.CheckerCode) {
					renameTo(in, "shared-policy", "my-policy")
					putRef(in, "shared-policy", "other-go", "kim")
					unCarry(in, 0, "shared-policy")
				},
				"drop theirs and declare yours": func(in *link.CheckerCode) {
					unCarry(in, 0, "shared-policy")
					unCarry(in, 1, "shared-policy")
					putOwn(in, "shared-policy")
				},
			}},
		// The binding's finding follows the own-code rule too, so each of
		// these binds the rule to the name.
		"bound code no row lists, under the parent's name": {
			func(in *link.CheckerCode) {
				in.Listing = append(in.Listing, "checkers/parent-plugin/p.so")
				bind(in, "parent-plugin")
			},
			fixes{"rename yours": func(in *link.CheckerCode) { renameTo(in, "parent-plugin", "my-plugin") }}},
		"bound code no row lists, under a name the parent and an import carry": {
			func(in *link.CheckerCode) {
				in.Listing = append(in.Listing, "checkers/parent-plugin/p.so")
				carry(in, 0, "parent-plugin", "sam")
				bind(in, "parent-plugin")
			},
			fixes{"rename yours, declare the parent's there and drop the import's": func(in *link.CheckerCode) {
				renameTo(in, "parent-plugin", "my-plugin")
				fromParent(in)
				unCarry(in, 0, "parent-plugin")
			}}},
		"the bound own check, by a name the parent carries": {
			func(in *link.CheckerCode) {
				in.Parent.Code = append(in.Parent.Code, model.CheckerArtifact{Name: "own-plugin", Publisher: "pat", Tool: "lint-a"})
			},
			fixes{"rename yours": func(in *link.CheckerCode) { renameTo(in, "own-plugin", "my-plugin") }}},
		"code no row lists, under the parent's name": {
			func(in *link.CheckerCode) { in.Listing = append(in.Listing, "checkers/parent-plugin/p.so") },
			fixes{"give yours a name of its own": func(in *link.CheckerCode) { renameTo(in, "parent-plugin", "my-plugin") }}},
		"an overlay's own check under a name the parent and an import carry": {
			func(in *link.CheckerCode) {
				putOwn(in, "parent-plugin")
				carry(in, 0, "parent-plugin", "sam")
			},
			fixes{"rename yours, declare the parent's there and drop the import's": func(in *link.CheckerCode) {
				renameTo(in, "parent-plugin", "my-plugin")
				fromParent(in)
				unCarry(in, 0, "parent-plugin")
			}}},
		"an overlay's own check by its parent's name": {
			func(in *link.CheckerCode) { putOwn(in, "parent-plugin") },
			fixes{"give yours a name of its own": func(in *link.CheckerCode) { renameTo(in, "parent-plugin", "my-plugin") }}},
		"a row from an import under the parent's name": {
			func(in *link.CheckerCode) {
				carry(in, 0, "parent-plugin", "sam")
				putRef(in, "parent-plugin", "shared-go", "sam")
			},
			fixes{
				"declare it from the parent": fromParent,
				"drop it and the import's": func(in *link.CheckerCode) {
					dropChecker(in, "parent-plugin")
					unCarry(in, 0, "parent-plugin")
				},
			}},
		"a name the parent and an import both carry": {
			func(in *link.CheckerCode) { carry(in, 0, "parent-plugin", "sam") },
			fixes{
				"declare it from the parent": fromParent,
				"drop the import's":          func(in *link.CheckerCode) { unCarry(in, 0, "parent-plugin") },
			}},
		"a row from the parent by another publisher": {
			func(in *link.CheckerCode) { putRef(in, "parent-plugin", "base-go", "kim") },
			fixes{"declare it by the parent's": fromParent}},
		"a binding that names no row": {
			func(in *link.CheckerCode) { bind(in, "ghost-plugin") },
			fixes{
				"declare it":                 func(in *link.CheckerCode) { putOwn(in, "ghost-plugin") },
				"bind to a tool's own entry": func(in *link.CheckerCode) { bind(in, "") },
			}},
		"a binding that names the parent's artifact undeclared": {
			func(in *link.CheckerCode) { bind(in, "parent-plugin") },
			fixes{"declare it from the parent": fromParent}},
		"a binding of another tool": {
			func(in *link.CheckerCode) { in.Book.Rules[0].Bindings[0].Tool = "lint-b" },
			fixes{
				"bind it with the row's tool": func(in *link.CheckerCode) { in.Book.Rules[0].Bindings[0].Tool = "lint-a" },
				"name an artifact of its tool": func(in *link.CheckerCode) {
					putOwn(in, "b-plugin")
					putRow(in, model.CheckerRecord{Name: "b-plugin", Tool: "lint-b", Publisher: "alex"})
					bind(in, "b-plugin")
				},
			}},
	}
}

// TestEveryCheckerFindingsFixLeavesNoFinding: each finding, planted on
// the clean rulebook, is followed down every way out its fix line gives, each
// from the plant afresh, and each leaves no finding, so no fix sends the
// author to another. The plants hold each name in each place it can collide:
// the parent's, an import's, two imports' and the rulebook's own.
// Risk: a finding whose fix is another finding, which an author can never
// clear.
func TestEveryCheckerFindingsFixLeavesNoFinding(t *testing.T) {
	t.Parallel()
	for name, c := range closurePlants() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			planted := cleanCheckers()
			c.plant(&planted)
			_, found := link.Checkers(planted)
			if len(found) == 0 {
				t.Fatal("the plant gives no finding")
			}
			for _, f := range found {
				// No fix declares by reference, from an import or from the
				// parent, where the rulebook's own code sits, unless it moves
				// that code to a name of its own first.
				byRef := strings.Contains(f.Fix, "by reference") || strings.Contains(f.Fix, "from the parent")
				for _, n := range ownCode(planted) {
					if byRef && strings.Contains(f.Entity+" "+f.Msg+" "+f.Fix, n) && !strings.Contains(f.Fix, "rename yours (") {
						t.Errorf("a fix declares by reference over the rulebook's own code in checkers/%s/: %q", n, f.Fix)
					}
				}
				// Every way out of a plant's one finding is one this test
				// follows. Where a plant gives two, a way out of one need not
				// clear the other, so the ways are those that clear both.
				if ways := strings.Count(f.Fix, ", or ") + 1; len(found) == 1 && ways > len(c.ways) {
					t.Errorf("the fix %q gives %d ways out, and the test follows %d", f.Fix, ways, len(c.ways))
				}
			}
			for way, fix := range c.ways {
				in := cleanCheckers()
				c.plant(&in)
				fix(&in)
				if _, found := link.Checkers(in); len(found) != 0 {
					t.Errorf("%s: after the fix, findings remain: %+v", way, found)
				}
			}
		})
	}
}

// ownCode is each name whose folder under checkers/ holds the rulebook's own
// code: no row declares it, or its row is not one by reference.
func ownCode(in link.CheckerCode) []string {
	var out []string
	for _, p := range in.Listing {
		rest, ok := strings.CutPrefix(p, "checkers/")
		name, _, inFolder := strings.Cut(rest, "/")
		if !ok || !inFolder || slices.Contains(out, name) {
			continue
		}
		if !slices.ContainsFunc(in.Rows, func(r model.CheckerRecord) bool { return r.Name == name && r.From != "" }) {
			out = append(out, name)
		}
	}
	return out
}
