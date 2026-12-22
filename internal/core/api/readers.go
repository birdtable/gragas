package coreapi

import (
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// ReadersFile is the file of the Assets port that says which tool configs
// gragas check reads, and how.
const ReadersFile = "audit/readers.yaml"

// Reader is one row of that file: a tool, the names its config may have at a
// repository's root, and the kind of read. Host is the os-files kind's key of
// the config whose files list spares the host layer. Slots are, for the
// os-files and os-boundary kinds, the keys of the config's lists of files
// that only a project of the kind SlotKind spares; the row gives both or
// neither. Folders, Extensions, ReadAs and Refused are the entry-folders
// kind's (audit.Source).
type Reader struct {
	Tool     string
	Files    []string
	Kind     string
	Host     string
	Slots    []string
	SlotKind string

	Folders    string
	Extensions []string
	ReadAs     string
	Refused    []string
	// Exclusions and Directive are the row's counted: the key
	// paths, from the config's root, of the lists whose items exclude code
	// from the tool, and the word of a Go comment that silences it at its
	// line. They are the tool's plugin's to give, in its manifest's counted;
	// the row holds them until the plugin is read.
	Exclusions [][]string
	Directive  string
	// Loosening is the row's counted scalars: each a key path
	// and the values at it that exclude more than the tool's default.
	Loosening []Loosening
	// FoldKeys is the row's counted.fold_keys: the tool reads a
	// config's keys without their case.
	FoldKeys bool
}

// Readers is the table of tool configs the check reads, loaded once by the
// entry point. When the file cannot be read, Refused says why and Rows is
// empty: the tool configs are then not checked, never half checked. The zero
// Readers holds none and refuses nothing, as in a build whose Assets port
// answers port.ErrUnavailable.
type Readers struct {
	Rows    []Reader
	Refused string
}

// LoadReaders reads the readers file from the Assets port.
func LoadReaders(a port.Assets) Readers {
	data, err := a.Read(ReadersFile)
	switch {
	case errors.Is(err, port.ErrUnavailable):
		return Readers{}
	case err != nil:
		return Readers{Refused: fmt.Sprintf("%s could not be read: %v", ReadersFile, err)}
	}
	rows, err := readerRows(data)
	if err != nil {
		return Readers{Refused: fmt.Sprintf("%s: %v", ReadersFile, err)}
	}
	return Readers{Rows: rows}
}

// readerRows is the rows of the document: each names a tool, a kind and one or
// more bare file names. A tool is named twice only by rows of the os-files
// and os-boundary kinds, whose one key is their kind, and never twice with
// one kind.
func readerRows(data []byte) ([]Reader, error) {
	v, err := ordered.ParseStrict(data)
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
	r := Reader{Tool: m.Str("tool"), Kind: m.Str("kind"), Host: m.Str("host"), SlotKind: m.Str("slot_kind"),
		Folders: m.Str("folders"), ReadAs: m.Str("read_as")}
	for key, into := range map[string]*[]string{"extensions": &r.Extensions, "refused": &r.Refused} {
		for _, v := range m.List(key) {
			text, isText := v.(string)
			if !isText || text == "" {
				return Reader{}, fmt.Errorf("an item of %s is not a text", key)
			}
			*into = append(*into, text)
		}
	}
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
	if err := countedOf(&r, m); err != nil {
		return Reader{}, err
	}
	return r, checkReader(r)
}

// checkReader holds a row to its shape: a tool, a kind, and file names that
// are names at the root, never paths; slots and a slot kind together or not
// at all, and only on a kind that reads the whole repository.
func checkReader(r Reader) error {
	if r.Tool == "" || r.Kind == "" || len(r.Files) == 0 {
		return errors.New("it needs a tool, a kind and a list of files")
	}
	if (len(r.Slots) == 0) != (r.SlotKind == "") {
		return errors.New("it gives slots and a slot_kind together, or neither")
	}
	if len(r.Slots) > 0 && !(audit.Source{Kind: r.Kind}).WholeRepo() {
		return fmt.Errorf("the kind %s has no slots", r.Kind)
	}
	for _, f := range r.Files {
		if !bareName(f) {
			return fmt.Errorf("the file %q is not a name at the root", f)
		}
	}
	return checkFolders(r)
}

func bareName(f string) bool {
	return f != "" && f != "." && f != ".." && !strings.ContainsAny(f, `/\`)
}

// checkFolders holds the entry-folders kind's members to it: the kind gives
// folders, extensions and read_as, refused if it has any, and no other kind
// gives one of the four.
func checkFolders(r Reader) error {
	given := r.Folders != "" || len(r.Extensions) > 0 || r.ReadAs != "" || len(r.Refused) > 0
	switch {
	case r.Kind != audit.KindEntryFolders && given:
		return fmt.Errorf("the kind %s has no folders", r.Kind)
	case r.Kind != audit.KindEntryFolders:
		return nil
	case r.Folders == "" || len(r.Extensions) == 0 || !bareName(r.ReadAs):
		return errors.New("it needs folders, extensions and a read_as that is a file name")
	}
	return nil
}
