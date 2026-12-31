package format

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The files and folders of a book below its folder, those of the form that is
// not read among them, which the loader refuses by name; and the schemas.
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

	termsSchema     = "v3/terms.schema.json"
	sourcesSchema   = "v3/sources.schema.json"
	decisionsSchema = "v3/decisions.schema.json"
	historySchema   = "v3/history.schema.json"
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
	prose *[]proseItem
}

// droppedByTheNextRelease is the finding of a file no loader reads any more.
const droppedByTheNextRelease = "no longer read: its entries would be dropped by the next release; remove it, or move what it holds you want kept"

// skipNamed is the finding of the old list of rules left out, which names the
// way that works.
const skipNamed = "no longer read: a rulebook leaves a base's rule out with a line of skip in " + RulebookFile + "; write one for each rule, then remove this file"

// dropped is a finding for each of names that the rulebook's folder holds.
func (r reader) dropped(names ...string) {
	for _, name := range names {
		file := join(r.dir, name)
		if r.exists(file) {
			msg := droppedByTheNextRelease
			if name == ExclusionsFile {
				msg = skipNamed
			}
			r.add(file, 0, msg)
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
