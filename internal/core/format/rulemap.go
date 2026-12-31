package format

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// RuleMapDir is the folder of a book's rule maps: rulemap/<name>.json, one
// file toward each rulebook it maps to (S28).
const RuleMapDir = "rulemap"

// notARuleMap is the finding of a YAML file beside the rule maps. It names no
// file, since the name of one may be a word the report must not say.
const notARuleMap = "is not read: a rule map is rulemap/<name>.json; write it as that and take this file out"

const rulemapSchema = "v3/rulemap.schema.json"

// ruleMaps reads each file of rulemap/ in path order. A file is named for the
// rulebook it maps toward; a row's left names a rule of this book, a row
// names its arrival unless its mark is none, and a rule is mapped once. A YAML
// file there is a finding, since no map is read from it.
func (r reader) ruleMaps() error {
	folder := join(r.dir, RuleMapDir)
	// List follows a link to a folder and a revision's does not, so the disk
	// refuses one in the revision's words
	if _, err := r.tree.ReadWithin(r.root, folder, 0, port.AnyName); errors.Is(err, port.ErrOutside) {
		return &fs.PathError{Op: "list", Path: folder, Err: errors.New("is not a folder")}
	}
	entries, err := r.tree.List(r.root, folder, model.Every)
	if err != nil {
		return err
	}
	for _, e := range entries {
		ext := path.Ext(e.Path)
		if !e.Dir && (ext == ".yaml" || ext == ".yml") {
			r.add(e.Path, 0, notARuleMap)
		}
		if e.Dir || ext != ".json" {
			continue
		}
		doc, bad, err := readFile(r.tree, r.schema, r.root, e.Path, rulemapSchema, migrations())
		if err != nil {
			return err
		}
		if doc != nil && r.hiddenMap(e.Path, doc) {
			continue
		}
		r.out.Findings = append(r.out.Findings, bad...)
		if doc == nil {
			continue
		}
		if want := strings.TrimSuffix(path.Base(e.Path), ext); doc.Str("toward") != want {
			r.add(e.Path, lineOfKey(doc, "toward"), "toward is "+doc.Str("toward")+" and the file is named "+want)
		}
		r.out.Book.RuleMaps = append(r.out.Book.RuleMaps, r.ruleMapOf(e.Path, doc))
	}
	return nil
}

// hiddenMap is whether the rule map doc at file names the rulebook it maps
// toward by an address that is not shown, with a finding that says no part of
// it. Nothing else of such a map is said or kept.
func (r reader) hiddenMap(file string, doc *ordered.Map) bool {
	field, why := hiddenField(doc.Str("toward"), doc.Str("source"))
	if why == "" {
		return false
	}
	if field == "rulebook" {
		field = "toward"
	}
	line := lineOfKey(doc, field)
	// a map is named for its toward, so the file's name may hold the address
	if model.SecretFault(strings.TrimSuffix(path.Base(file), path.Ext(file))) != "" {
		file = join(r.dir, RuleMapDir)
	}
	r.add(file, line, notShown(field, why)+"; "+model.SourceMend)
	return true
}

// tableRuleMaps reads into out the rule maps beside the tables of the folder
// dir: a map is a document of its own, which no table holds.
func tableRuleMaps(tree port.Tree, schema port.Schema, root model.Root, dir string, out *Loaded) error {
	var refs []ref
	r := reader{tree: tree, schema: schema, root: root, dir: dir, out: out, refs: &refs}
	if err := r.ruleMaps(); err != nil {
		return err
	}
	r.checkRuleRefs()
	return nil
}

// ruleMapOf reads one rule map and keeps each row's left to be checked.
func (r reader) ruleMapOf(file string, doc *ordered.Map) model.RuleMapDecl {
	d := model.RuleMapDecl{Format: model.FormatVersion, Toward: doc.Str("toward"),
		Version: doc.Str("version"), Source: doc.Str("source"), Fingerprint: model.Digest(doc.Str("fingerprint"))}
	first := map[model.RuleID]int{}
	for _, m := range ordered.Maps(doc.List("rows")) {
		row := model.RuleMapRow{Left: model.RuleID(m.Str("left")), Arrived: model.RuleID(m.Str("arrived")),
			Mark: model.MapMark(m.Str("mark")), Reason: m.Str("reason")}
		*r.refs = append(*r.refs, ref{id: row.Left, file: file, line: m.KeyLine("left"), what: "a rule map row's left"})
		switch {
		case row.Mark == model.MapNone && row.Arrived != "":
			r.add(file, m.KeyLine("arrived"), fmt.Sprintf("the row of %s is marked none and names %s: a rule that nothing arrives at names no arrival", row.Left, row.Arrived))
		case row.Mark != model.MapNone && row.Arrived == "":
			r.add(file, m.Line, fmt.Sprintf("the row of %s is marked %s and names no arrival: name the rule arrived at, or mark the row none", row.Left, row.Mark))
		}
		if line, ok := first[row.Left]; ok {
			r.add(file, m.Line, fmt.Sprintf("%s is mapped twice (first on line %d): a map says once where a rule goes", row.Left, line))
		} else {
			first[row.Left] = m.Line
		}
		d.Rows = append(d.Rows, row)
	}
	return d
}
