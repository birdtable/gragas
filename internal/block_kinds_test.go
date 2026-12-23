package internal

// A block a command hands the root is masked by its kind, so a kind the mask
// does not know is printed whole.

import (
	"go/ast"
	"slices"
	"strings"
	"testing"
)

// wordlessBlocks are the block kinds maskedBlock leaves as they are, with why.
func wordlessBlocks() map[string]string {
	return map[string]string{
		"DryRunFooter": "names a flag of the product",
		"Closing":      "made by end from the ending, which is masked",
	}
}

// blockKinds is each block kind of the model that maskedBlock neither masks nor
// is named as wordless.
func blockKinds(all []source, wordless map[string]string) []string {
	var kinds, masked []string
	for _, s := range all {
		for _, decl := range s.file.Decls {
			f, ok := decl.(*ast.FuncDecl)
			if !ok || s.test {
				continue
			}
			if s.pkg == "internal/model" && f.Name.Name == "block" && f.Recv != nil {
				if id, ok := f.Recv.List[0].Type.(*ast.Ident); ok {
					kinds = append(kinds, id.Name)
				}
			}
			if strings.HasSuffix(s.path, "cli/root/screen_masked.go") && f.Name.Name == "maskedBlock" {
				ast.Inspect(f, func(n ast.Node) bool {
					if c, ok := n.(*ast.CaseClause); ok {
						for _, e := range c.List {
							if sel, ok := e.(*ast.SelectorExpr); ok {
								masked = append(masked, sel.Sel.Name)
							}
						}
					}
					return true
				})
			}
		}
	}
	var out []string
	if len(kinds) == 0 {
		out = append(out, "no block kind was found")
	}
	for _, k := range kinds {
		if wordless[k] == "" && !slices.Contains(masked, k) {
			out = append(out, "the block kind "+k+" is not masked by maskedBlock: add its case, or name it wordless")
		}
	}
	return out
}

func TestABlockKindTheMaskDoesNotKnowFails(t *testing.T) {
	t.Parallel()
	s := parse(t, "internal/model", "screen.go", `package model

func (Heading) block() {}
func (Aside) block()   {}
`)
	mask := parse(t, "internal/cli/root", "screen_masked.go", `package root

func maskedBlock(b model.Block) {
	switch b.(type) {
	case model.Heading:
	}
}
`)
	fires(t, blockKinds([]source{s, mask}, wordlessBlocks()), "block kind Aside is not masked")
}
