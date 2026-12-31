package format

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// Foreign is a rulebook a book is composed of, its parent or an import, as
// coreapi hands it in: its name and release, its part slugs and its rules.
// Only the ids and aliases of the rules are read; their prose is display only
// (arch.ports.19). Format fetches nothing: the caller reads the book from the
// releases cache (arch.ports.8, A10).
type Foreign struct {
	Rulebook string
	Version  string
	Parts    []string
	Rules    []model.Rule
	// CheckerCode is the checker code the rulebook carries, by name and
	// publisher, which the importer declares to bring it (S3), read from the
	// release's bundle.
	CheckerCode []model.CheckerArtifact
}

// Composed is what a book is composed of beyond itself, each one handed in
// when the caller holds it: the parent at the pin of extends, and the imports
// at theirs. A pinned book left out is not checked against, and says so,
// naming why when the caller gives it.
type Composed struct {
	Parent  *Foreign
	Imports []Foreign
	// ParentWhy is why the parent was left out, "" for none given: a release
	// refused or not fetched, in the reader's words. Display only.
	ParentWhy string
	// ImportWhy is why each import left out was, by "rulebook version".
	// Display only.
	ImportWhy map[string]string
	// ParentFetch is the line that fetches the parent left out, when it was
	// left out only because the releases cache does not hold it: the fix its
	// notice names. "" names none.
	ParentFetch string
	// ParentRefused says the parent left out was refused: its release does
	// not hold to the recorded fingerprint or to its digest list, which a fetch
	// does not mend. It is a finding, not a notice.
	ParentRefused bool
	// BesideRulebook says the book is a project's own folder, set beside the
	// rulebook its pin names: a tightening may name a rule the book does not
	// hold, which the join with that rulebook checks.
	BesideRulebook bool
	// ImportRefused says which imports left out were refused, by "rulebook
	// version".
	ImportRefused map[string]bool
	// ParentWay is what mends a parent refused that no content hash mends,
	// in the reader's words, "" for one that the field's hash mends. Display
	// only.
	ParentWay string
	// ImportWay is ParentWay of each import refused, by "rulebook version".
	ImportWay map[string]string
}

// ErrNotThePin is a book handed in that the identity does not pin: another
// name or another release, or a book with no pin at all. It is the caller's
// mistake, and no check is run against it.
var ErrNotThePin = errors.New("a rulebook handed in is not one the identity pins")

// positions are where the contract's subjects stand in the files read, kept
// by Load for Contracts.
type positions struct {
	// rules is the file and line of each rule.
	rules map[model.RuleID]ref
	// tightens are the bindings that name a rule they tighten.
	tightens []ref
	// imports is the line of each import's parts in the identity.
	imports []int
	// extends and imported are the files the pins stand in, "" for the
	// identity file: a rulebook kept as tables holds each pin in its own.
	extends, imported string
}

// TableFiles are the files of a rulebook kept as tables that the contract
// checks name, which the caller takes from the contract context.
type TableFiles struct {
	Extends, Imports string
}

// TableContracts is Contracts for a rulebook kept as tables, whose places are
// its table files: sites is where each rule's row is, by entity (rule:<id>).
func TableContracts(l Loaded, c Composed, sites map[string]Site, files TableFiles) ([]Finding, []Finding, error) {
	at := &positions{rules: map[model.RuleID]ref{}, extends: join(l.Dir, files.Extends), imported: join(l.Dir, files.Imports)}
	for _, r := range l.Book.Rules {
		s := sites["rule:"+string(r.ID)]
		at.rules[r.ID] = ref{id: r.ID, file: s.File, line: s.Line, what: "rule"}
		for _, b := range r.Bindings {
			if b.Tightens != "" {
				// a binding stands on its rule's line
				at.tightens = append(at.tightens, ref{id: b.Tightens, file: s.File, line: s.Line, what: "tightens"})
			}
		}
	}
	l.at = at
	return Contracts(l, c)
}

// Contracts checks the overlay and import contracts of a loaded book against
// the books it is composed of (S3, S4, S34):
//
//   - an overlay defines no rule under a parent's id or alias, and adds none
//     in a part the parent holds: the parent and the overlay are one chain,
//     one id space;
//   - an import names only parts the imported rulebook holds; an import is
//     namespaced by its rulebook's name, so the importer's own rule may share
//     an id with an imported one;
//   - a tightening, a binding's tightens or a bindings/ record's subject,
//     names a rule of the parent or of an imported part: not the book's own,
//     not one two of them hold, since the id cannot say which is meant;
//   - a bindings/ record names its subject on its first line.
//
// A pinned book not handed in is a notice naming what was not checked
// against it, a Finding of the kind Loaded.Notices holds: it never changes
// the closing word (cli.output.9: a check that did not run says so, and is
// not a pass). A book handed in that the identity does not pin is
// ErrNotThePin. A book whose identity did not load is not checked.
func Contracts(l Loaded, c Composed) ([]Finding, []Finding, error) {
	id := l.Book.Identity
	if id.Name == "" {
		return nil, nil, nil
	}
	idFile := join(l.Dir, RulebookFile)
	ck := contract{beside: c.BesideRulebook, l: l, idFile: idFile, extendsFile: idFile, importsFile: idFile, holders: map[model.RuleID][]string{}}
	if at := l.at; at != nil && at.extends != "" {
		ck.extendsFile, ck.importsFile = at.extends, at.imported
	}
	if err := ck.pins(c); err != nil {
		return nil, nil, err
	}
	for _, r := range l.Book.Rules {
		for _, x := range append([]model.RuleID{r.ID}, r.Aliases...) {
			ck.hold(x, ck.holderOf(r))
		}
	}
	if ck.parent != nil {
		ck.foreign(*ck.parent, "the parent "+named(*ck.parent), nil)
		ck.overlay()
	}
	for i, im := range id.Imports {
		if f := ck.imports[i]; f != nil {
			ck.foreign(*f, "the import "+named(*f), im.Parts)
			ck.parts(i, im, *f)
		}
	}
	for _, t := range ck.subjects() {
		ck.subject(t)
	}
	return ck.findings, ck.notices, nil
}

// contract is one run of Contracts.
type contract struct {
	l      Loaded
	idFile string
	// extendsFile and importsFile are where the pins stand.
	extendsFile, importsFile string
	parent                   *Foreign
	imports                  []*Foreign
	unread, beside           bool
	holders                  map[model.RuleID][]string
	findings                 []Finding
	notices                  []Finding
}

// pins matches each book handed in to the pin it is for, and gives a notice
// for each pin with none.
func (ck *contract) pins(c Composed) error {
	id := ck.l.Book.Identity
	switch e := id.Extends; {
	case e == nil && c.Parent != nil:
		return fmt.Errorf("%w: the parent %s, and %s extends no rulebook", ErrNotThePin, named(*c.Parent), ck.extendsFile)
	case e != nil && c.Parent == nil:
		ck.unread = true
		if c.ParentRefused {
			ck.refused(Finding{File: ck.extendsFile, Fix: c.ParentWay}, "parent", e.Rulebook+" "+e.Version, c.ParentWhy, "extends.content_hash", "the overlay contract against it was not checked")
			break
		}
		ck.notice("parent not fetched: %s %s%s, so the overlay contract against it was not checked: no rule is checked against the parent's ids and parts, and no tightening of the parent's rules is checked", e.Rulebook, e.Version, because(c.ParentWhy))
		ck.notices[len(ck.notices)-1].Fix = c.ParentFetch
		ck.notices[len(ck.notices)-1].File = ck.extendsFile
	case e != nil:
		if c.Parent.Rulebook != e.Rulebook || c.Parent.Version != e.Version {
			return fmt.Errorf("%w: the parent %s, and %s extends %s %s", ErrNotThePin, named(*c.Parent), ck.extendsFile, e.Rulebook, e.Version)
		}
		ck.parent = c.Parent
	}
	ck.imports = make([]*Foreign, len(id.Imports))
	for i := range c.Imports {
		f := &c.Imports[i]
		at := slices.IndexFunc(id.Imports, func(im model.Import) bool { return im.Rulebook == f.Rulebook && im.Version == f.Version })
		if at < 0 || ck.imports[at] != nil {
			return fmt.Errorf("%w: the import %s, which %s does not pin once", ErrNotThePin, named(*f), ck.importsFile)
		}
		ck.imports[at] = f
	}
	for i, im := range id.Imports {
		if ck.imports[i] == nil {
			ck.unread = true
			if name := im.Rulebook + " " + im.Version; c.ImportRefused[name] {
				ck.refused(Finding{File: ck.importsFile, Line: ck.importLine(i), Fix: c.ImportWay[name]}, "import", name, c.ImportWhy[name], fmt.Sprintf("imports[%d].content_hash", i), "the import contract against it was not checked")
				continue
			}
			ck.notice("import not fetched: %s %s%s, so the import contract against it was not checked: its parts %s are not checked to exist, and no tightening of its rules is checked", im.Rulebook, im.Version, because(c.ImportWhy[im.Rulebook+" "+im.Version]), strings.Join(im.Parts, ", "))
			ck.notices[len(ck.notices)-1].File = ck.importsFile
		}
	}
	return nil
}

// refused is the finding of a pinned release refused: the role and name of
// the pin, why in the reader's words ("refused (cause): what was seen"), the identity field that holds its
// content hash, what was not checked, and at the line of the pin, 0 for none,
// and what mends it, "" for that field held to the maintainer's hash.
// A fetch does not mend a refused release, so it is a finding, not the
// notice of one not fetched. A pin in a table of its own holds its hash in the
// column content_hash, whatever field names it in the identity file.
func (ck *contract) refused(at Finding, role, name, why, field, unchecked string) {
	if at.File != ck.idFile {
		field = "content_hash in " + at.File
	}
	ck.findings = append(ck.findings, Finding{File: at.File, Line: at.Line,
		Msg: fmt.Sprintf("the %s %s was %s, so %s", role, name, cmp.Or(why, "refused"), unchecked),
		Fix: cmp.Or(at.Fix, "hold "+field+" to the content hash the "+role+"'s maintainer gives for "+name) + ", then fetch it again with a change run with --apply"})
}

// importLine is the line of the parts of the identity's import i, 0 when
// the load kept none.
func (ck *contract) importLine(i int) int {
	if at := ck.l.at; at != nil && i < len(at.imports) {
		return at.imports[i]
	}
	return 0
}

// because is why a pin was not read, as its notice says it: "" for none.
func because(why string) string {
	if why == "" {
		return ""
	}
	return " (" + why + ")"
}

// foreign records the ids and aliases of f's rules, those in parts alone when
// parts is not nil, as held by who.
func (ck *contract) foreign(f Foreign, who string, parts []string) {
	for _, r := range f.Rules {
		if parts != nil && !slices.Contains(parts, partOf(r.ID)) {
			continue
		}
		for _, x := range append([]model.RuleID{r.ID}, r.Aliases...) {
			ck.hold(x, who)
		}
	}
}

// holderOf is who holds a rule the book carries: the book itself, or, for
// one it imported, the import whose parts hold the rule's part, named as
// foreign names it, so the import handed in is the same holder and not a
// second one. An imported rule is borrowed, and a record tightens it as it
// tightens a parent's (S34, S70); it is never the book's own.
func (ck *contract) holderOf(r model.Rule) string {
	if r.Origin != model.Imported {
		return "this rulebook"
	}
	for _, im := range ck.l.Book.Identity.Imports {
		if slices.Contains(im.Parts, partOf(r.ID)) {
			return "the import " + im.Rulebook + " " + im.Version
		}
	}
	return "an import"
}

func (ck *contract) hold(id model.RuleID, who string) {
	if !slices.Contains(ck.holders[id], who) {
		ck.holders[id] = append(ck.holders[id], who)
	}
}

// overlay is S4's first half: no rule of the book is a parent's, by id or
// alias, and none is added in a part the parent holds. Each rule has one
// finding at most, and a rule that has one is not the book's own to a
// tightening, so the one breach is not found again at each tightening of it.
func (ck *contract) overlay() {
	p := *ck.parent
	ids := map[model.RuleID]bool{}
	for _, r := range p.Rules {
		for _, x := range append([]model.RuleID{r.ID}, r.Aliases...) {
			ids[x] = true
		}
	}
	for _, r := range ck.l.Book.Rules {
		at := ck.at(r.ID)
		if x, ok := firstOf(append([]model.RuleID{r.ID}, r.Aliases...), ids); ok {
			ck.add(at, fmt.Sprintf("%s is the parent %s's rule %s, and an overlay never edits a parent's rule in place: tighten it with a binding whose tightens names it, or exclude it with a decision and add a rule of your own in a part of your own", r.ID, named(p), x))
			ck.disown(r)
			continue
		}
		if part := partOf(r.ID); slices.Contains(p.Parts, part) {
			ck.add(at, fmt.Sprintf("%s is added in the part %s, which the parent %s holds, and an overlay adds rules only in parts of its own", r.ID, part, named(p)))
			ck.disown(r)
		}
	}
}

// disown takes the ids of r from the book's own, r being a finding already.
func (ck *contract) disown(r model.Rule) {
	for _, x := range append([]model.RuleID{r.ID}, r.Aliases...) {
		ck.holders[x] = slices.DeleteFunc(ck.holders[x], func(w string) bool { return w == "this rulebook" })
	}
}

// parts is the import contract: every part an import names is a part of the
// imported rulebook.
func (ck *contract) parts(i int, im model.Import, f Foreign) {
	line := ck.importLine(i)
	for _, part := range im.Parts {
		if !slices.Contains(f.Parts, part) {
			ck.findings = append(ck.findings, Finding{File: ck.importsFile, Line: line, Msg: fmt.Sprintf("imports the part %s, which %s does not hold: name a part it has (%s)", part, named(f), strings.Join(f.Parts, ", "))})
		}
	}
}

// subjects are every tightening's subject: each binding's tightens.
func (ck *contract) subjects() []ref {
	var out []ref
	if at := ck.l.at; at != nil {
		out = append(out, at.tightens...)
	}
	return out
}

// subject checks one tightening's subject: one rule of the parent or of an
// imported part, and not the book's own. A subject held by none, while a
// pinned book was not handed in, may be that book's and is not judged: the
// notice already says so.
func (ck *contract) subject(t ref) {
	who := ck.holders[t.id]
	id := ck.l.Book.Identity
	switch {
	case slices.Contains(who, "this rulebook"):
		ck.add(t, fmt.Sprintf("%s names %s, this rulebook's own rule: a tightening names a rule of the parent or of an import, and an own rule is bound in place", t.what, t.id))
	case len(who) > 1:
		ck.add(t, fmt.Sprintf("%s names %s, which %s all hold, so it cannot say which is meant", t.what, t.id, strings.Join(who, " and ")))
	case len(who) == 1, ck.beside:
	case id.Extends == nil && len(id.Imports) == 0:
		ck.add(t, fmt.Sprintf("%s names %s, and this rulebook extends none and imports none, so it has no rule to tighten but its own", t.what, t.id))
	case !ck.unread:
		ck.add(t, fmt.Sprintf("%s names %s, which neither the parent nor an imported part holds", t.what, t.id))
	}
}

func (ck *contract) at(id model.RuleID) ref {
	if at := ck.l.at; at != nil {
		if r, ok := at.rules[id]; ok {
			return r
		}
	}
	return ref{file: ck.idFile}
}

func (ck *contract) add(at ref, msg string) {
	ck.findings = append(ck.findings, Finding{File: at.file, Line: at.line, Msg: msg})
}

func (ck *contract) notice(format string, args ...any) {
	ck.notices = append(ck.notices, Finding{File: ck.idFile, Msg: fmt.Sprintf(format, args...)})
}

// partOf is the part of a rule id, its first word.
func partOf(id model.RuleID) string {
	p, _, _ := strings.Cut(string(id), ".")
	return p
}

// firstOf is the first of ids in set.
func firstOf(ids []model.RuleID, set map[model.RuleID]bool) (model.RuleID, bool) {
	for _, x := range ids {
		if set[x] {
			return x, true
		}
	}
	return "", false
}

func named(f Foreign) string { return f.Rulebook + " " + f.Version }
