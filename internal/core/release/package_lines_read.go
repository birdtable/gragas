package release

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
)

const (
	// maxPackageJSON is the bytes a project's package.json may have.
	maxPackageJSON = 1 << 20
	// devDependencies is the one key of package.json a plan changes.
	devDependencies = "devDependencies"
	// partOfRange is one version of a range, whole or in part.
	partOfRange = `(\^|~|[<>]=?|=)? *v?([0-9]+|[xX*])(\.([0-9]+|[xX*])){0,2}(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?`
)

var plainRangeRE = regexp.MustCompile(`^` + partOfRange + `(( +| +- +| *\|\| *)` + partOfRange + `)*$`)

// askedPackage is one package of a tool's install line.
type askedPackage struct{ tool, name, version string }

// toolPackages are the packages of each tool's line, and the tools whose line
// is refused whole.
func toolPackages(tools []ToolWords) ([]askedPackage, []ToolRefused) {
	var out []askedPackage
	var refused []ToolRefused
	for _, t := range tools {
		if len(t.Words) == 0 {
			continue
		}
		asked, why := linePackages(t)
		if why != "" {
			refused = append(refused, ToolRefused{t.Tool, why})
			continue
		}
		out = append(out, asked...)
	}
	return out, refused
}

// linePackages are the packages of one install line, or why the line is not
// taken: only npm install, to be saved for development, with flags known here
// and packages at one exact version.
func linePackages(t ToolWords) (out []askedPackage, why string) {
	if len(t.Words) < 2 || t.Words[0] != "npm" || t.Words[1] != "install" {
		return nil, "its line does not begin with npm install"
	}
	saved := false
	for _, w := range t.Words[2:] {
		switch w {
		case "--save-dev", "-D":
			saved = true
			continue
		case "--save-exact", "-E", "--legacy-peer-deps":
			continue
		}
		at := strings.LastIndex(w, "@")
		if at < 1 || !PackageName(w[:at]) || !ExactVersion(w[at+1:]) {
			return nil, fmt.Sprintf("its line holds %s, which is no package at one exact version and no flag gragas knows", word(w))
		}
		a := askedPackage{t.Tool, w[:at], w[at+1:]}
		if slices.ContainsFunc(out, func(o askedPackage) bool { return o.name == a.name }) {
			return nil, "its line names " + a.name + " twice"
		}
		out = append(out, a)
	}
	switch {
	case !saved:
		return nil, "its line does not save the packages for development"
	case len(out) == 0:
		return nil, "its line names no package"
	}
	return out, ""
}

// packageFile is a project's package.json, read.
type packageFile struct {
	top canon.Object
	dev map[string]string
}

// packageFileIn reads data strictly: one object, no key twice in it, and under
// devDependencies, where it has the key, an object of texts.
func packageFileIn(data []byte) (packageFile, error) {
	if len(data) > maxPackageJSON {
		return packageFile{}, fmt.Errorf("%s has more than %d bytes", PackageFile, maxPackageJSON)
	}
	v, err := canon.Decode(data)
	if err != nil {
		return packageFile{}, fmt.Errorf("%s can't be read: %w", PackageFile, err)
	}
	top, ok := v.(canon.Object)
	if !ok {
		return packageFile{}, fmt.Errorf("%s holds no object", PackageFile)
	}
	out := packageFile{top: top, dev: map[string]string{}}
	under, there := top[devDependencies]
	if !there {
		return out, nil
	}
	packages, ok := under.(canon.Object)
	if !ok {
		return packageFile{}, fmt.Errorf("the %s of %s is no object", devDependencies, PackageFile)
	}
	for _, name := range canon.SortedKeys(packages) {
		value, ok := packages[name].(canon.String)
		if !ok {
			return packageFile{}, fmt.Errorf("the %s of %s give %s no text", devDependencies, PackageFile, word(name))
		}
		out.dev[name] = string(value)
	}
	return out, nil
}

// stands is l with how its package stands in the file.
func (f packageFile) stands(l PackageLine) PackageLine {
	has, there := f.dev[l.Name]
	l.Has, l.Under = has, f.elsewhere(l.Name)
	switch {
	case l.Under != "":
		l.State = PackageElsewhere
	case !there:
		l.State = PackageAdded
	case has == l.Version:
		l.State = PackageSame
	case !plainRangeRE.MatchString(has):
		l.State = PackageKept
	default:
		l.State = PackageDiffers
	}
	return l
}

// gone are the packages of was that no tool asks for any more and that still
// stand under devDependencies.
func (f packageFile) gone(was, asked []askedPackage) []PackageLine {
	var out []PackageLine
	for _, w := range was {
		has, there := f.dev[w.name]
		if there && !slices.ContainsFunc(asked, func(a askedPackage) bool { return a.name == w.name }) {
			out = joined(out, w)
			at := slices.IndexFunc(out, func(l PackageLine) bool { return l.Name == w.name })
			out[at].State, out[at].Has = PackageGone, has
		}
	}
	return out
}

// elsewhere is the other key of the file that names the package, empty where
// none does.
func (f packageFile) elsewhere(name string) string {
	for _, key := range []string{"dependencies", "peerDependencies", "optionalDependencies"} {
		if under, ok := f.top[key].(canon.Object); ok {
			if _, there := under[name]; there {
				return key
			}
		}
	}
	for _, key := range []string{"overrides", "resolutions"} {
		if overridden(f.top[key], name) {
			return key
		}
	}
	if pnpm, ok := f.top["pnpm"].(canon.Object); ok && overridden(pnpm["overrides"], name) {
		return "pnpm.overrides"
	}
	return ""
}

// overridden is whether a key of v, at any depth, names the package.
func overridden(v canon.Value, name string) bool {
	under, ok := v.(canon.Object)
	if !ok {
		return false
	}
	for _, key := range canon.SortedKeys(under) {
		if namesPackage(key, name) || overridden(under[key], name) {
			return true
		}
	}
	return false
}

// namesPackage is whether key, a path of packages with or without a version
// behind each, ends in the package name.
func namesPackage(key, name string) bool {
	for from := 0; ; from++ {
		i := strings.Index(key[from:], name)
		if i < 0 {
			return false
		}
		from += i
		after := key[from+len(name):]
		if (after == "" || after[0] == '@') && stepBegins(key[:from]) {
			return true
		}
	}
}

// stepBegins is whether a package's name begins behind before: at the start, or
// behind a mark between two packages. The "/" behind a scope is no such mark.
func stepBegins(before string) bool {
	step, slash := strings.CutSuffix(before, "/")
	if !slash {
		return before == "" || strings.HasSuffix(before, ">")
	}
	return !strings.HasPrefix(step[strings.LastIndexAny(step, "/>")+1:], "@")
}
