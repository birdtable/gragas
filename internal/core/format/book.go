package format

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// The files of a book below its folder, and the schemas that hold them.
const (
	TermsFile      = "terms.yaml"
	SourcesFile    = "sources.yaml"
	DecisionsFile  = "decisions.yaml"
	ExclusionsFile = "exclusions.yaml"
	HistoryFile    = "history.jsonl"
	BindingsDir    = "bindings"
	ProposalsDir   = "proposals"
	// TranslationsDir is a folder of the old form that only the tables loader
	// names.
	TranslationsDir = "translations"

	rulesSchema      = "v3/rules.schema.json"
	termsSchema      = "v3/terms.schema.json"
	sourcesSchema    = "v3/sources.schema.json"
	decisionsSchema  = "v3/decisions.schema.json"
	exclusionsSchema = "v3/exclusions.schema.json"
	historySchema    = "v3/history.schema.json"
)

// reader reads the files of one book. Each file is read and parsed once.
type reader struct {
	tree   port.Tree
	schema port.Schema
	root   model.Root
	dir    string
	out    *Loaded
	// ids is where each rule id and alias was first used, file:line.
	ids map[model.RuleID]string
	// refs and slugs are the places that name a rule and a decision, checked
	// once everything is read.
	refs  *[]ref
	slugs *[]slugRef
	// cites are the rules' citations, checked once sources.yaml and
	// decisions.yaml are read.
	cites *[]citeRef
	prose *[]proseItem
	opts  Options
}

// loadRest reads everything the structure names, and the entity files beside
// it, into out. A file with a problem adds findings and the rest is still
// read. Only a failure of the port is an error.
func (r reader) loadRest(st model.Structure) error {
	for _, l := range st.Layers {
		for _, p := range l.Parts {
			if err := r.rules(l.Slug, p); err != nil {
				return err
			}
		}
	}
	var err error
	if r.out.Book.Terms, err = readList(r, TermsFile, termsSchema, "terms", termOf); err != nil {
		return err
	}
	if r.out.Book.Sources, err = readList(r, SourcesFile, sourcesSchema, "sources", doubled(r, "source", SourcesFile, sourceOf)); err != nil {
		return err
	}
	if r.out.Book.Decisions, err = readList(r, DecisionsFile, decisionsSchema, "decisions", doubled(r, "decision", DecisionsFile, r.decisionRefs)); err != nil {
		return err
	}
	r.leftovers()
	if err := r.history(); err != nil {
		return err
	}
	if err := r.ruleMaps(); err != nil {
		return err
	}
	if err := r.lockedIDs(); err != nil {
		return err
	}
	r.checkRefs()
	r.lint()
	return nil
}

// doubled reads the entries of name with conv and lists a slug written
// twice: two branches that each ran rule new took one id, and each wrote the
// source and decision slugs rule new makes from it. The later entry's place
// is kept, by entity, for the renumber that gives it a slug of its own. A
// slug written three times keeps the second entry here, while the renumber
// reads the third as the later: its change is then refused on Before, and
// never written to the wrong entry. A slug that is not one rule new makes is
// no id's, and is the person's to change: the finding names it and says so.
func doubled[T any](r reader, what, name string, conv func(*ordered.Map) T) func(*ordered.Map) T {
	first := map[string]int{}
	file := join(r.dir, name)
	return func(m *ordered.Map) T {
		slug := m.Str("slug")
		line, ok := first[slug]
		if !ok {
			first[slug] = m.Line
			return conv(m)
		}
		fix := "keep one " + what + " " + slug + ", or give the later one a slug of its own and change what names it to match"
		if generated(slug) {
			fix = "once the merge is committed, renumber the later rule that took the id with gragas rule renumber <id>: it gives that rule's " + what + " a slug of its new id"
		}
		r.out.Findings = append(r.out.Findings, Finding{File: file, Line: m.Line,
			Msg: fmt.Sprintf("the %s %s is written twice (first on line %d); a slug is used once", what, slug, line), Fix: fix})
		if _, kept := r.out.Doubled[what+":"+slug]; !kept {
			r.out.Doubled[what+":"+slug] = Site{File: file, Line: m.Line}
		}
		return conv(m)
	}
}

// generated is whether slug is one rule new makes from a rule's id: own-<id>
// or decide-<id>, the id's dots written as dashes.
func generated(slug string) bool {
	return strings.HasPrefix(slug, "own-") || strings.HasPrefix(slug, "decide-")
}

// decisionRefs reads a decision and keeps the rules it cites to be checked.
func (r reader) decisionRefs(m *ordered.Map) model.Decision {
	d := decisionOf(m)
	if d.Cites != nil {
		line := m.Sub("cites").KeyLine("rules")
		for _, id := range d.Cites.Rules {
			*r.refs = append(*r.refs, ref{id: id, file: join(r.dir, DecisionsFile), line: line, what: "cites"})
		}
	}
	return d
}

// rules reads the concern files of one part: <layer>/<part>/rules/<concern>.yaml.
func (r reader) rules(layer string, p model.Part) error {
	base := join(r.dir, layer+"/"+p.Slug+"/rules")
	known := map[string]bool{}
	for _, c := range p.Concerns {
		file := base + "/" + c.Slug + ".yaml"
		known[file] = true
		doc, bad, err := readFile(r.tree, r.schema, r.root, file, rulesSchema, migrations())
		if err != nil {
			return err
		}
		r.out.Findings = append(r.out.Findings, bad...)
		if doc == nil {
			continue
		}
		if got := doc.Str("part"); got != p.Slug {
			r.add(file, lineOfKey(doc, "part"), "part is "+got+" and the file is in the folder of part "+p.Slug)
		}
		if got := doc.Str("concern"); got != c.Slug {
			r.add(file, lineOfKey(doc, "concern"), "concern is "+got+" and the file is named for concern "+c.Slug)
		}
		for _, m := range ordered.Maps(doc.List("rules")) {
			r.addRule(ruleOf(m), m, file, 0)
		}
	}
	if err := r.guide(layer, p); err != nil {
		return err
	}
	entries, err := r.tree.List(r.root, base, model.Every)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.Dir && !known[e.Path] {
			r.add(e.Path, 0, "not a concern of part "+p.Slug+"; name it in structure.yaml or remove it")
		}
	}
	return nil
}

// readList reads a file that holds one list of entities under key. The file is
// optional: a rulebook that has no exclusions has no exclusions.yaml.
func readList[T any](r reader, name, schemaName, key string, conv func(*ordered.Map) T) ([]T, error) {
	file := join(r.dir, name)
	if !r.exists(file) {
		return nil, nil
	}
	doc, bad, err := readFile(r.tree, r.schema, r.root, file, schemaName, migrations())
	if err != nil {
		return nil, err
	}
	r.out.Findings = append(r.out.Findings, bad...)
	if doc == nil {
		return nil, nil
	}
	var out []T
	for _, m := range ordered.Maps(doc.List(key)) {
		out = append(out, conv(m))
	}
	return out, nil
}

// droppedByTheNextRelease is the finding of a file no loader reads any more.
const droppedByTheNextRelease = "no longer read: its entries would be dropped by the next release; remove it, or move what it holds you want kept"

// leftovers is a finding for each file or folder of the deleted authoring
// features that a rulebook still holds: exclusions.yaml, proposals/ and
// bindings/. They are no longer read, so the release that follows would drop
// what they hold without a word; the finding refuses it until the person
// removes them or moves what they want kept.
func (r reader) leftovers() {
	r.dropped(ExclusionsFile, ProposalsDir, BindingsDir)
}

// dropped is a finding for each of names that the rulebook's folder holds.
func (r reader) dropped(names ...string) {
	for _, name := range names {
		file := join(r.dir, name)
		if r.exists(file) {
			r.add(file, 0, droppedByTheNextRelease)
		}
	}
}

// history reads history.jsonl, one entry a line. A blank line is skipped; a
// line with a problem is a finding at its line in the file.
func (r reader) history() error {
	file := join(r.dir, HistoryFile)
	if !r.exists(file) {
		return nil
	}
	data, err := r.tree.Read(r.root, file)
	if err != nil {
		return err
	}
	for i, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		doc, bad, err := parse(r.schema, file, []byte(line), historySchema, migrations())
		if nr, ok := errors.AsType[*NotReady](err); ok {
			return nr
		}
		if err != nil {
			return err
		}
		for _, f := range bad {
			f.Line += i
			if f.Line == i {
				f.Line = i + 1
			}
			r.out.Findings = append(r.out.Findings, f)
		}
		if doc != nil {
			h := historyOf(doc)
			h.Digest = lineDigest([]byte(line))
			r.out.Book.History = append(r.out.Book.History, h)
		}
	}
	return nil
}

// exists asks by a read, which follows no link: a link to nothing is there, and
// the read of it is refused, as a revision refuses it. A folder is there too.
func (r reader) exists(file string) bool {
	_, err := r.tree.ReadWithin(r.root, file, 0, port.AnyName)
	return err == nil || !errors.Is(err, fs.ErrNotExist)
}

func (r reader) add(file string, line int, msg string) {
	r.out.Findings = append(r.out.Findings, Finding{File: file, Line: line, Msg: msg})
}

// ReadHistory is the history of the rulebook in the folder dir under root,
// which is kept beside its tables and is none of them, with a finding for each
// line with a problem. A folder with no history holds none.
func ReadHistory(tree port.Tree, schema port.Schema, root model.Root, dir string) ([]model.HistoryEntry, []Finding, error) {
	var out Loaded
	r := reader{tree: tree, schema: schema, root: root, dir: dir, out: &out}
	if err := r.history(); err != nil {
		return nil, nil, err
	}
	return out.Book.History, out.Findings, nil
}
