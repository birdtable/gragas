package coreapi

import (
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// ReadersFile is the file of the Assets port that says which tool configs
// gragas check reads, and how.
const ReadersFile = "audit/readers.json"

// Reader is one row of that file: a tool, the names its config may have at a
// repository's root, and the kind of read. Host is the os-files kind's key of
// the config whose files list spares the host layer. Slots are, for the
// os-files and os-boundary kinds, the keys of the config's lists of files
// that only a project of the kind SlotKind spares; the row gives both or
// neither.
type Reader struct {
	Tool     string
	Files    []string
	Kind     string
	Host     string
	Slots    []string
	SlotKind string
	// Exclusions and Directive are the row's counted: the key
	// paths, from the config's root, of the lists whose items exclude code
	// from the tool, and the word of a Go comment that silences it at its
	// line. They are the tool's plugin's to give, in its manifest's counted;
	// the row holds them until the plugin is read.
	Exclusions [][]string
	Directive  string
	Forms      []model.CommentForm
	// Ignores is the row's counted.ignore_files: the names of the files
	// whose lines leave things out of what the tool reads.
	Ignores []string
	// Patterns is the row's counted.ignore_patterns and nested_patterns.
	Patterns patternFiles
	// IgnoreFlags is the row's counted.ignore_flags: the flags of the tool
	// that name another ignore list.
	IgnoreFlags []string
	// Lists is the row's comment_lists: by a form's kind, how the list of
	// entries follows its word. It is gragas's own knowledge of the tool, no
	// plugin's: a form with none silences everything of the tool.
	Lists map[string]string
	// Loosening is the row's counted scalars: each a key path
	// and the values at it that exclude more than the tool's default.
	Loosening []Loosening
	// FoldKeys is the row's counted.fold_keys: the tool reads a
	// config's keys without their case.
	FoldKeys bool
	// sets is the row's sets: how the tool's config switches its linters on
	// and off, nil for none.
	sets *audit.Sets
	// RuleFiles is the row's rule_files: the files are a project config that
	// names the folders of the tool's rule files.
	RuleFiles *model.RuleFiles
	// Project, Beside and Target are the row's, as audit.Source states them.
	Project bool
	Beside  []string
	Target  string
}

// Readers is the table of tool configs the check reads, loaded once by the
// entry point. When the file cannot be read, Refused says why and Rows is
// empty: the tool configs are then not checked, never half checked. The zero
// Readers holds none and refuses nothing, as in a build whose Assets port
// answers port.ErrUnavailable.
type Readers struct {
	Rows    []Reader
	Refused string
	// Folders is the file's folders: by tool, the folder its paths are counted
	// from in a project that lies in a folder of its repository (toolFolders).
	Folders map[string]string
	// Shown is the file's shown_in_folders (shownTools).
	Shown []string
	// Words are what the check looks for in a project's own files
	// (LoadCIWords).
	Words CIWords
}

// LoadReaders reads the readers file from the Assets port.
func LoadReaders(a port.Assets) Readers {
	data, err := a.Read(ReadersFile)
	switch {
	case errors.Is(err, port.ErrUnavailable):
		return Readers{}
	case err != nil:
		return Readers{Refused: fmt.Sprintf("%s could not be read: %v", ReadersFile, err), Words: LoadCIWords(a)}
	}
	rows, err := readerRows(data)
	var folders map[string]string
	if err == nil {
		folders, err = toolFolders(data)
	}
	var shown []string
	if err == nil {
		shown, err = shownTools(data, folders)
	}
	if err != nil {
		return Readers{Refused: fmt.Sprintf("%s: %v", ReadersFile, err), Words: LoadCIWords(a)}
	}
	return Readers{Rows: rows, Folders: folders, Shown: shown, Words: LoadCIWords(a)}
}

// readerRows is the rows of the document: each names a tool, a kind and one or
// more bare file names, none for a tool that takes no config file. A tool is named twice only by rows of the os-files
// and os-boundary kinds, whose one key is their kind, and never twice with
// one kind.
func readerRows(data []byte) ([]Reader, error) {
	v, err := project.ParseTable(data)
	doc, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return nil, fmt.Errorf("it is no mapping: %w", err)
	}
	var rows []Reader
	for i, m := range ordered.Maps(doc.List("readers")) {
		r, err := readerRow(m)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", i+1, err)
		}
		for _, o := range rows {
			if o.Tool == r.Tool && (o.Kind == r.Kind || !(audit.Source{Kind: o.Kind}).WholeRepo() || !(audit.Source{Kind: r.Kind}).WholeRepo()) {
				return nil, fmt.Errorf("row %d: the tool %s is named twice", i+1, r.Tool)
			}
		}
		rows = append(rows, r)
	}
	if len(rows) == 0 {
		return nil, errors.New("it holds no readers")
	}
	return rows, nil
}

// readerRow is one row of the document, held to its shape (checkReader).
func readerRow(m *ordered.Map) (Reader, error) {
	r := Reader{Tool: m.Str("tool"), Kind: m.Str("kind"), Host: m.Str("host"), SlotKind: m.Str("slot_kind")}
	for _, f := range m.List("files") {
		name, isName := f.(string)
		if !isName {
			return Reader{}, errors.New("a file is not a name")
		}
		r.Files = append(r.Files, name)
	}
	for _, s := range m.List("slots") {
		key, isKey := s.(string)
		if !isKey || key == "" {
			return Reader{}, errors.New("a slot is not a key")
		}
		r.Slots = append(r.Slots, key)
	}
	if err := projectOf(&r, m); err != nil {
		return Reader{}, err
	}
	if f := m.Sub("rule_files"); f != nil {
		r.RuleFiles = &model.RuleFiles{Dirs: f.Str("dirs"), Utils: f.Str("utils"), As: f.Str("as")}
		r.RuleFiles.Ext = texts(f.List("ext"))
		r.RuleFiles.Unsure = texts(f.List("unsure"))
	}
	if err := countedOf(&r, m); err != nil {
		return Reader{}, err
	}
	if err := listsOf(&r, m); err != nil {
		return Reader{}, err
	}
	if err := setsOf(&r, m); err != nil {
		return Reader{}, err
	}
	return r, checkReader(r)
}

// How a comment's list follows its word, in a row's comment_lists.
const (
	listColon    = "colon"
	listSpace    = "space"
	listSettings = "settings"
	// listFingerprint is an ignore file's line of one finding:
	// [<commit>:]<file>:<rule>:<line>.
	listFingerprint = "fingerprint"
)

// listsOf reads a row's comment_lists.
func listsOf(r *Reader, m *ordered.Map) error {
	l := m.Sub("comment_lists")
	if l == nil {
		return nil
	}
	r.Lists = map[string]string{}
	for _, kind := range l.Keys() {
		switch how := l.Str(kind); how {
		case listColon, listSpace, listSettings, listFingerprint:
			r.Lists[kind] = how
		default:
			return errors.New("comment_lists holds colon, space, settings or fingerprint")
		}
	}
	return nil
}

// projectOf reads a row's project, beside and target. A project that is no
// true or false, or a beside that is no name, is refused: read as absent, it
// would leave the weaker read in its place.
func projectOf(r *Reader, m *ordered.Map) error {
	if v, given := m.Get("project"); given {
		yes, isBool := v.(bool)
		if !isBool {
			return errors.New("project is true or false")
		}
		r.Project = yes
	}
	for _, v := range m.List("beside") {
		name, isName := v.(string)
		if !isName {
			return errors.New("a file beside is not a name")
		}
		r.Beside = append(r.Beside, name)
	}
	r.Target = m.Str("target")
	return nil
}

// texts is the strings of a list, anything else left out.
func texts(list []any) []string {
	var out []string
	for _, v := range list {
		if s, ok := v.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// checkReader holds a row to its shape: a tool, a kind, and file names that
// are names at the root, never paths; slots and a slot kind together or not
// at all, and only on a kind that reads the whole repository.
func checkReader(r Reader) error {
	if r.Kind == audit.KindNoConfig {
		if r.Tool == "" || len(r.Files) > 0 || r.Host != "" || len(r.Slots) > 0 || r.SlotKind != "" || len(r.Exclusions) > 0 || len(r.Loosening) > 0 || r.Directive != "" || len(r.Forms) > 0 || len(r.Ignores) > 0 || len(r.IgnoreFlags) > 0 || r.Patterns.named() || r.sets != nil {
			return fmt.Errorf("a row of the kind %s names a tool and names no file, key or count", r.Kind)
		}
		return nil
	}
	if r.Kind == kindCountOnly {
		return countOnly(r)
	}
	if r.Tool == "" || r.Kind == "" || len(r.Files) == 0 {
		return errors.New("it needs a tool, a kind and a list of files")
	}
	if (len(r.Slots) == 0) != (r.SlotKind == "") {
		return errors.New("it gives slots and a slot_kind together, or neither")
	}
	if len(r.Slots) > 0 && !(audit.Source{Kind: r.Kind}).WholeRepo() {
		return fmt.Errorf("the kind %s has no slots", r.Kind)
	}
	if err := checkEntriesKeys(r); err != nil {
		return err
	}
	return rootNames(slices.Concat(r.Files, r.Beside))
}

// checkEntriesKeys holds the row's keys that only the kind entries takes.
func checkEntriesKeys(r Reader) error {
	if f := r.RuleFiles; f != nil && (r.Kind != audit.KindEntries || f.Dirs == "" || f.As == "" || len(f.Ext) == 0) {
		return errors.New("rule_files needs dirs, as and ext, on the kind entries")
	}
	if r.Project && r.Kind != audit.KindEntries {
		return errors.New("project is for the kind entries")
	}
	return nil
}
