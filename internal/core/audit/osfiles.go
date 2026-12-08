package audit

import (
	"context"
	"errors"
	"fmt"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// isOSTag is whether a build term names an operating system: every GOOS that
// go build knows (go/build's syslist at the go go.mod pins), unix, and the
// wasm architecture, whose only systems are js and wasip1.
func isOSTag(t string) bool {
	switch t {
	case "aix", "android", "darwin", "dragonfly", "freebsd", "hurd", "illumos", "ios", "js", "linux", "nacl",
		"netbsd", "openbsd", "plan9", "solaris", "wasip1", "windows", "zos", "unix", "wasm":
		return true
	}
	return false
}

// isArch is whether a file-name element is a GOARCH go build knows.
func isArch(t string) bool {
	switch t {
	case "386", "amd64", "amd64p32", "arm", "armbe", "arm64", "arm64be", "loong64", "mips", "mipsle", "mips64",
		"mips64le", "mips64p32", "mips64p32le", "ppc", "ppc64", "ppc64le", "riscv", "riscv64", "s390", "s390x",
		"sparc", "sparc64", "wasm":
		return true
	}
	return false
}

// nameNamesAnOS is the file-name half, read as go build reads a name
// (goodOSArchFile): cut at its first dot, past its first element and before
// _test, the last element is a GOOS (or wasm, or
// unix and other by convention), or the last two are a GOOS and a GOARCH. A
// GOARCH alone names no system.
func nameNamesAnOS(name string) bool {
	stem, _, _ := strings.Cut(name, ".")
	parts := strings.Split(stem, "_")
	if n := len(parts); n > 1 && parts[n-1] == "test" {
		parts = parts[:n-1]
	}
	parts = parts[min(1, len(parts)):]
	n := len(parts)
	if n >= 1 && (isOSTag(parts[n-1]) || parts[n-1] == "other") {
		return true
	}
	return n >= 2 && isOSTag(parts[n-2]) && isArch(parts[n-1])
}

// NamesAnOS reports whether a Go file of that name and text names an operating
// system: by its name, as go build reads one (nameNamesAnOS), or by a build
// line whose expression has an operating-system term, negated or not, among
// the line comments go/parser finds before the package clause, a block comment
// that holds the word package included. A word of the body, a feature tag and
// a build line after the clause name none. A file that does not parse as far
// as its package clause, or whose //go:build line go build refuses, is an
// error, never a pass.
func NamesAnOS(name string, body []byte) (bool, error) {
	if nameNamesAnOS(name) {
		return true, nil
	}
	f, err := parser.ParseFile(token.NewFileSet(), name, body, parser.PackageClauseOnly|parser.ParseComments)
	if f == nil || !f.Package.IsValid() {
		if err == nil {
			err = errors.New("no package clause")
		}
		return false, fmt.Errorf("%s does not parse as far as its package clause: %w", name, err)
	}
	for _, g := range f.Comments {
		for _, c := range g.List {
			if c.End() > f.Package {
				continue
			}
			if yes, err := lineNamesAnOS(name, c.Text); yes || err != nil {
				return yes, err
			}
		}
	}
	return false, nil
}

// lineNamesAnOS is whether one comment before the package clause is a build
// line naming an operating system. A //go:build line go build refuses is an
// error; a +build line it refuses is skipped, as go build skips one.
func lineNamesAnOS(name, text string) (bool, error) {
	if !constraint.IsGoBuild(text) && !constraint.IsPlusBuild(text) {
		return false, nil
	}
	e, err := constraint.Parse(text)
	if err != nil {
		if constraint.IsGoBuild(text) {
			return false, fmt.Errorf("%s carries a //go:build line go build refuses: %w", name, err)
		}
		return false, nil
	}
	return namesTag(e), nil
}

// namesTag is whether a build expression has an operating-system term.
func namesTag(e constraint.Expr) bool {
	switch x := e.(type) {
	case *constraint.TagExpr:
		return isOSTag(x.Tag)
	case *constraint.NotExpr:
		return namesTag(x.X)
	case *constraint.AndExpr:
		return namesTag(x.X) || namesTag(x.Y)
	case *constraint.OrExpr:
		return namesTag(x.X) || namesTag(x.Y)
	}
	return false
}

// readOSFiles is the file-name and build-line half of arch.ports.24: the Go
// files of the repository outside its host layer that name an operating
// system, or that go/parser cannot read as far as their package clause, less
// those a live exemption row names by path and those of a unit whose
// exemption lifts the rule. With no config, or no such row, the repository has
// no host layer and every such file is a finding. A slot of the Source the
// config spares when no unit declares its kind is a finding too, since only
// that kind spares one, and so is each folder or file it spares in a unit
// that does not declare the kind (sparedOutside).
func readOSFiles(_ context.Context, in Input, c config) (verdict, string) {
	settings, why := settingsOf(c)
	if why != "" {
		return nil, why
	}
	layer := hostLayer(settings[strings.ToLower(c.Host)])
	named, unknown, err := osFiles(in.Repo, layer)
	if err != nil {
		return nil, "the repository's Go files could not be listed: " + err.Error()
	}
	var mismatch string
	switch sp := sparedSlots(settings, c.Slots); {
	case len(sp) == 0 || c.SlotKind == "":
	case !slices.Contains(in.Kinds, c.SlotKind):
		mismatch = strings.Join(sp, ", ") + plural(sp, " spares", " spare") + " files, and no unit of the project declares the kind " +
			c.SlotKind + ", the one kind that spares them: declare the kind, or set " + plural(sp, "it", "each") +
			` to ["$all"] and give each file that names a system a row of gate/exemptions.yaml`
	default:
		if mismatch, err = sparedOutside(in, settings, c.Slots, c.SlotKind); err != nil {
			return nil, "the repository's Go files could not be listed: " + err.Error()
		}
	}
	return func(b Binding) string {
		if b.Key != KindOSFiles {
			return "the " + KindOSFiles + " reader holds no key " + b.Key
		}
		return joinFindings(osFinding(unwaived(in, b.Rule, named), unwaived(in, b.Rule, unknown), layer), mismatch)
	}, ""
}

// joinFindings is the findings that are not empty, joined by "; ".
func joinFindings(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "; ")
}

// unwaived is the files no live exemption row of the rule names by path, less
// those of a unit whose exemption lifts the rule (UnitLifted). A unit the
// rule's scope leaves out is read as before: the rule is the repository's.
func unwaived(in Input, rule string, files []string) []string {
	var out []string
	for _, f := range files {
		if unitOf(in, rule, f) == UnitLifted {
			continue
		}
		if in.ExemptAt == nil {
			out = append(out, f)
		} else if _, ok := in.ExemptAt(rule, f); !ok {
			out = append(out, f)
		}
	}
	return out
}

// settingsOf is the config's keys folded, or why they are not known; none,
// and no why, when there is no config. The host layer is the folders the
// list at the Source's Host key spares, each written "!**/<folder>/**". A
// file the list spares alone is not the layer, so it needs its own row.
func settingsOf(c config) (folded, string) {
	if !c.Present {
		return nil, ""
	}
	if !configFormat(path.Ext(c.File)) {
		return nil, c.File + " is a format this check does not read, so the host layer is not known"
	}
	return configPaths(c.File, c.Data)
}

// sparedSlots is the slots whose list of files is anything but "$all" alone,
// in the order given. A slot the config does not set is at its default.
func sparedSlots(settings folded, slots []string) []string {
	var out []string
	for _, s := range slots {
		v, ok := settings[strings.ToLower(s)]
		if !ok || atDefault(v) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// sparedOutside is what the slots the config spares spare outside the units
// that declare kind: per slot, each folder an entry "!**/<folder>/**" spares
// at any depth, and each file an entry "!**/<path>" names, that holds a Go
// file of a unit that does not declare kind, by the slash path at which the
// entry matched; and each entry of another form, whose files this check
// cannot place in a unit. Empty when every spared file is of such a unit.
func sparedOutside(in Input, settings folded, slots []string, kind string) (string, error) {
	var spares []*slotSpare
	for _, s := range sparedSlots(settings, slots) {
		spares = append(spares, readSpare(s, settings[strings.ToLower(s)]))
	}
	if len(spares) == 0 {
		return "", nil
	}
	err := fs.WalkDir(in.Repo, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && p != "." && skipped(d.Name()):
			return fs.SkipDir
		case d.IsDir() || !goFile(d.Name()) || slices.Contains(kindsAt(in, p), kind):
			return nil
		}
		for _, sp := range spares {
			sp.match(p)
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("walk the repository: %w", err)
	}
	return spareFinding(spares, kind), nil
}

// slotSpare is what one slot's list spares: the folders of its entries
// "!**/<folder>/**", the paths of its entries "!**/<path>", the entries of
// another form, whether the list leaves out "$all", and where a Go file of a
// unit without the slot's kind matched a folder or path.
type slotSpare struct {
	slot                            string
	folders, files, unread, outside []string
	noAll                           bool
}

// readSpare is the entries of a slot's value v. An entry that is not text,
// an entry that is neither "$all" nor a spare "!...", or a value that is not
// a list, is unread: depguard reads each entry of files as a glob the rule
// applies to, so another entry is a list of its own that narrows the ban to
// what it names. A list without "$all" bans only what it lists and spares
// every other file, so it is noted as such.
func readSpare(slot string, v any) *slotSpare {
	sp := &slotSpare{slot: slot}
	list, isList := v.([]any)
	if !isList {
		sp.unread = append(sp.unread, fmt.Sprint(v))
	}
	sp.noAll = isList && !slices.Contains(list, any("$all"))
	for _, g := range list {
		e, isText := g.(string)
		if !isText {
			sp.unread = append(sp.unread, fmt.Sprint(g))
			continue
		}
		rest, isSpare := strings.CutPrefix(e, "!")
		if !isSpare {
			if e != "$all" {
				sp.unread = append(sp.unread, e)
			}
			continue
		}
		lit, anyDepth := strings.CutPrefix(rest, "**/")
		f, folder := strings.CutSuffix(lit, "/**")
		switch {
		case !anyDepth || f == "" || strings.ContainsAny(f, `*?[]{}\`):
			sp.unread = append(sp.unread, e)
		case folder:
			sp.folders = append(sp.folders, f)
		default:
			sp.files = append(sp.files, f)
		}
	}
	return sp
}

// match notes p, the slash path of a Go file of a unit without the slot's
// kind, at each folder or path of the slot that spares it.
func (sp *slotSpare) match(p string) {
	for _, f := range sp.folders {
		if at := strings.Index("/"+p, "/"+f+"/"); at >= 0 {
			sp.outside = append(sp.outside, ("/" + p)[1:at+1+len(f)])
		}
	}
	for _, f := range sp.files {
		if p == f || strings.HasSuffix(p, "/"+f) {
			sp.outside = append(sp.outside, p)
		}
	}
}

// spareFinding is the finding of what the slots spare outside the units of
// kind, and of the entries no unit can be found for: none when there is none.
func spareFinding(spares []*slotSpare, kind string) string {
	var parts []string
	for _, sp := range spares {
		if sp.noAll {
			parts = append(parts, sp.slot+` leaves out "$all", so it bans only what it lists and spares every other file`)
		}
		if len(sp.outside) > 0 {
			slices.Sort(sp.outside)
			parts = append(parts, sp.slot+" spares "+strings.Join(slices.Compact(sp.outside), ", ")+
				", of a unit that does not declare the kind "+kind)
		}
		if len(sp.unread) > 0 {
			parts = append(parts, sp.slot+" spares "+strings.Join(sp.unread, ", ")+
				`, which this check cannot place in a unit, as only "!**/<folder>/**" and "!**/<path>" are read`)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "; ") + ": only a unit of the kind " + kind + " spares its own folders, " +
		"so declare the kind in that unit's manifest, or drop the entry and give each file that names a system a row of gate/exemptions.yaml"
}

// goFile is whether go build reads a file of that name: a .go file whose
// name starts with neither a dot nor _.
func goFile(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_")
}

// atDefault is whether a slot's value is the list of "$all" alone.
func atDefault(v any) bool {
	list, ok := v.([]any)
	return ok && len(list) == 1 && list[0] == "$all"
}

// osFinding is what is missing when files are named outside the layer, or
// cannot be read far enough to know: none when there are none. A file that
// does not parse is a finding, never a pass and never a not-checked, which
// would leave every other file of the repository unread.
func osFinding(named, unknown, layer []string) string {
	var parts []string
	if len(named) > 0 {
		where := "the repository names no host layer"
		if len(layer) > 0 {
			where = "the host layer is " + strings.Join(layer, ", ")
		}
		parts = append(parts, strings.Join(named, ", ")+plural(named, " names", " name")+
			" an operating system ("+where+")")
	}
	if len(unknown) > 0 {
		parts = append(parts, strings.Join(unknown, ", ")+plural(unknown, " does", " do")+
			" not parse as far as the package clause, or carries a //go:build line go build refuses, so whether it names an operating system is not known")
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "; ") + ": a product has no host layer, so reach what differs between systems through go-proc or go-files, or give each file a row of gate/exemptions.yaml"
}

// plural is one when list holds one item, else many.
func plural(list []string, one, many string) string {
	if len(list) == 1 {
		return one
	}
	return many
}

// hostLayer is the folders a files list spares, each "!**/<folder>/**".
func hostLayer(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, g := range list {
		s, isText := g.(string)
		if !isText {
			continue
		}
		if f, ok := strings.CutPrefix(s, "!**/"); ok {
			if f, ok = strings.CutSuffix(f, "/**"); ok && f != "" && !strings.Contains(f, "*") {
				out = append(out, f)
			}
		}
	}
	return out
}

// osFiles is each Go file of repo outside the folders of layer that names an
// operating system (named), and each that NamesAnOS cannot read far enough to
// know (unknown), sorted. Hidden folders, testdata, vendor and node_modules,
// and files whose names start with a dot or _, are not read, as go build
// reads none of them. A file that cannot be read at all ends the walk, and
// the not-checked it gives names that file alone.
func osFiles(repo fs.FS, layer []string) (named, unknown []string, err error) {
	err = fs.WalkDir(repo, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != "." && (skipped(d.Name()) || inLayer(p+"/", layer)) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_") {
			return nil
		}
		body, err := fs.ReadFile(repo, p)
		if err != nil {
			return fmt.Errorf("read %s: %w", p, err)
		}
		switch yes, perr := NamesAnOS(d.Name(), body); {
		case perr != nil:
			unknown = append(unknown, p)
		case yes:
			named = append(named, p)
		}
		return nil
	})
	slices.Sort(named)
	slices.Sort(unknown)
	if err != nil {
		err = fmt.Errorf("walk the repository: %w", err)
	}
	return named, unknown, err
}

// skipped is whether go build skips a folder of that name.
func skipped(n string) bool {
	return strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_") || n == "testdata" || n == "vendor" || n == "node_modules"
}

// inLayer is whether the slash path p, a folder ending in a slash, is a
// folder of the layer at any depth, as the glob "**/<folder>/**" matches.
func inLayer(p string, layer []string) bool {
	for _, f := range layer {
		if strings.Contains("/"+p, "/"+f+"/") {
			return true
		}
	}
	return false
}
