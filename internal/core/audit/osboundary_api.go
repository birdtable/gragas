package audit

import (
	"go/ast"
	"slices"
	"strings"
)

// typeUse is what one declaration shows an importer: whether it names
// syscall or golang.org/x/sys itself (sys), and the unqualified names it
// refers to (refs), of which those that are types of its package are
// followed, since an alias, a field, an embedded type or an exported method
// of one carries what that type names into the declaration that uses it.
type typeUse struct {
	sys  bool
	refs []string
}

// localRefs is the unqualified names n refers to: never the right side of a
// selector, whose left side is another package, nor the name of a field,
// parameter or result, only its type.
func localRefs(n ast.Node) []string {
	var out []string
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			return false
		case *ast.Field:
			out = append(out, localRefs(x.Type)...)
			return false
		case *ast.Ident:
			out = append(out, x.Name)
		}
		return true
	})
	return out
}

// carriedTypes is the package's types that carry syscall or
// golang.org/x/sys to an importer: a type whose exported parts or exported
// methods name one, in any file of the package, or refer to a type that
// carries one, followed until nothing more is found.
func carriedTypes(files []boundaryFile) map[string]bool {
	out := map[string]bool{}
	carries := func(u typeUse) bool {
		return u.sys || slices.ContainsFunc(u.refs, func(r string) bool { return out[r] })
	}
	for grew := true; grew; {
		grew = false
		for _, f := range files {
			for name, u := range f.types {
				if !out[name] && carries(u) {
					out[name], grew = true, true
				}
			}
		}
	}
	return out
}

// sysItems is what a file built for a system of the list, with cgo off or
// on, exports of syscall or golang.org/x/sys: the identifiers whose type
// names one; those whose type refers to a type of the package that carries
// one (carried); and a dot import of one, which leaves no name to tell
// what its exports refer to.
func sysItems(f boundaryFile, carried map[string]bool) []boundaryItem {
	var items []boundaryItem
	if len(f.sysAPI) > 0 {
		items = append(items, boundaryItem{[]string{f.path}, f.path + " exports " + strings.Join(f.sysAPI, ", ") +
			plural(f.sysAPI, " whose type names", " whose types name") + " syscall or golang.org/x/sys"})
	}
	var via []string
	for _, id := range sortedUses(f.uses) {
		if slices.ContainsFunc(f.uses[id].refs, func(r string) bool { return carried[r] }) {
			via = append(via, id)
		}
	}
	if len(via) > 0 {
		items = append(items, boundaryItem{[]string{f.path}, f.path + " exports " + strings.Join(via, ", ") +
			plural(via, " whose type carries", " whose types carry") + " syscall or golang.org/x/sys through a type of its package"})
	}
	if f.dotSys {
		items = append(items, boundaryItem{[]string{f.path}, f.path +
			" imports syscall or golang.org/x/sys with a dot, so which of its exports name them is not known"})
	}
	return items
}

// sortedUses is m's keys in order.
func sortedUses(m map[string]typeUse) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// use is what the nodes of one declaration show an importer.
func (d declReader) use(typ ...ast.Node) typeUse {
	var u typeUse
	for _, n := range typ {
		u.sys = u.sys || namesPackage(n, d.sys)
		u.refs = append(u.refs, localRefs(n)...)
	}
	return u
}

// addType adds what typ shows an importer to the type name's: its exported
// parts, or the signature of one of its exported methods.
func (d declReader) addType(name string, typ ...ast.Node) {
	u, had := d.use(typ...), d.f.types[name]
	d.f.types[name] = typeUse{sys: had.sys || u.sys, refs: append(had.refs, u.refs...)}
}
