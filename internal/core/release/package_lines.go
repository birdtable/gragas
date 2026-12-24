package release

// The packages a release's plugins ask for, as lines of a project's
// package.json: from the bytes of the file and the install words of each tool,
// what stands there already, what would be added, and the new bytes. Nothing
// here reads or writes a disk, and no installer starts.

import (
	"fmt"
	"slices"
	"strings"
)

// PackageState is how a package of the plan stands to the project's
// package.json.
type PackageState string

const (
	// PackageAdded is a package the project does not have.
	PackageAdded PackageState = "added"
	// PackageSame is one the project has at the release's version.
	PackageSame PackageState = "same"
	// PackageDiffers is one the project has at another version or at a range.
	// It changes only with a yes of its own.
	PackageDiffers PackageState = "differs"
	// PackageKept is one whose value is no plain version or range: a catalog, a
	// workspace, a file, an address or a tag. It never changes.
	PackageKept PackageState = "kept"
	// PackageElsewhere is one that stands under another key of the file than
	// devDependencies. It never changes and never moves.
	PackageElsewhere PackageState = "elsewhere"
	// PackageGone is one the project has for the release it holds and that the
	// next release does not name. It is never removed.
	PackageGone PackageState = "gone"
)

// ToolWords are the install words of one tool, as its plugin's manifest in a
// release gives them. A tool with no words has no line.
type ToolWords struct {
	Tool  string
	Words []string
}

// PackageLine is one package of a plan.
type PackageLine struct {
	State PackageState
	// Tools are the tools that ask for the package.
	Tools []string
	// Name is the package, and Version the one the release names: the held
	// release's where the package is gone.
	Name, Version string
	// Has is the project's value under devDependencies, empty where it has none.
	Has string
	// Under is the other key of package.json the package stands under.
	Under string
}

// ToolRefused is a tool whose whole line is left out of the plan, and why.
type ToolRefused struct {
	Tool, Why string
}

// PackagePlan is what a release's packages change in one package.json.
type PackagePlan struct {
	Lines   []PackageLine
	Refused []ToolRefused
	// GoneUnread is whether a line of either release could not be read, so that
	// no package can be called gone.
	GoneUnread bool
	data       []byte
}

// PlanPackages plans the packages of next, the tools of the release a project
// goes to, in the package.json data. held are the tools of the release it
// holds, none where it holds none. A file that is not one plain object of
// packages is the error, and nothing is planned. The words of the plan and of
// the error hold text of the project and of the plugins.
func PlanPackages(data []byte, next, held []ToolWords) (PackagePlan, error) {
	file, err := packageFileIn(data)
	if err != nil {
		return PackagePlan{}, err
	}
	asked, refused := toolPackages(next)
	was, unread := toolPackages(held)
	out := PackagePlan{Refused: refused, GoneUnread: len(refused)+len(unread) > 0, data: slices.Clone(data)}
	clashed := clashes(asked)
	out.Refused = append(out.Refused, clashed...)
	for _, a := range asked {
		if !slices.ContainsFunc(clashed, func(r ToolRefused) bool { return r.Tool == a.tool }) {
			out.Lines = joined(out.Lines, a)
		}
	}
	for i, l := range out.Lines {
		out.Lines[i] = file.stands(l)
	}
	if !out.GoneUnread {
		out.Lines = append(out.Lines, file.gone(was, asked)...)
	}
	return out, nil
}

// joined is lines with a in them: a line of its own, or its tool on the line
// that names the package already.
func joined(lines []PackageLine, a askedPackage) []PackageLine {
	at := slices.IndexFunc(lines, func(l PackageLine) bool { return l.Name == a.name })
	if at < 0 {
		return append(lines, PackageLine{Tools: []string{a.tool}, Name: a.name, Version: a.version})
	}
	lines[at].Tools = append(lines[at].Tools, a.tool)
	return lines
}

// clashes are the tools that want one package at two versions, each with the
// package and what the other wants. A whole line is left out, never a part.
func clashes(asked []askedPackage) []ToolRefused {
	var out []ToolRefused
	for _, a := range asked {
		at := slices.IndexFunc(asked, func(o askedPackage) bool { return o.name == a.name && o.version != a.version })
		if at < 0 || slices.ContainsFunc(out, func(r ToolRefused) bool { return r.Tool == a.tool }) {
			continue
		}
		out = append(out, ToolRefused{a.tool, fmt.Sprintf("it asks for %s at %s, and %s asks for it at %s", a.name, a.version, asked[at].tool, asked[at].version)})
	}
	return out
}

// Bytes is package.json with the plan in it: each package that is added, and
// each of yes, which are packages that differ. Every other byte is the one the
// plan was made from. A yes for a package that does not differ is refused.
func (p PackagePlan) Bytes(yes ...string) ([]byte, error) {
	for _, name := range yes {
		if !slices.ContainsFunc(p.Lines, func(l PackageLine) bool { return l.Name == name && l.State == PackageDiffers }) {
			return nil, fmt.Errorf("the plan changes no version of %s, so there is no yes to give", word(name))
		}
	}
	var set []PackageLine
	for _, l := range p.Lines {
		if l.State == PackageAdded || l.State == PackageDiffers && slices.Contains(yes, l.Name) {
			set = append(set, l)
		}
	}
	if len(set) == 0 {
		return slices.Clone(p.data), nil
	}
	return withPackages(p.data, set)
}

// quotedPair is a package's line in package.json. Neither text holds a
// character that JSON escapes: PackageName and ExactVersion let none through.
func quotedPair(l PackageLine, colon string) string {
	return strings.Join([]string{`"`, l.Name, `"`, colon, `"`, l.Version, `"`}, "")
}
