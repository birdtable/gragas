// Package format is the format context: it finds a rulebook in a repository
// and reads its files into the model (docs/architecture.md section 7.1). This
// part finds the folder and reads the identity, rulebook.json;
// the rules, terms and guides come in later parts. It reaches files only
// through the Tree port and checks them only through the Schema port, imports
// no other context (arch.ports.8) and holds no host, address or path of its
// own (code.config.1): the docs base comes from the identity.
package format

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// NamesNoticeFile is the entity of the notice that says the names check did
// not run.
const NamesNoticeFile = "names check"

// NamesUnlisted is that notice's words where no names list was given.
const NamesUnlisted = "the names check did not run: no names list was given; set the names-file key or GRAGAS_NAMES_FILE"

// Two files of the form that is not read, which the loader refuses by name,
// and the schemas of the identity and the structure.
const (
	IdentityFile    = "rulebook.yaml"
	StructureFile   = "structure.yaml"
	identitySchema  = "v3/identity.schema.json"
	structureSchema = "v3/structure.schema.json"
)

// ErrNoBook is a repository with no rulebook.json anywhere in it.
var ErrNoBook = errors.New("no " + RulebookFile + " here")

// ErrTwoBooks is a repository with more than one rulebook.json. A rulebook may
// sit anywhere in a repository, but only one, so which is the book is never a
// guess.
var ErrTwoBooks = errors.New("more than one " + RulebookFile)

// NotReady is a file written in a format newer than this engine reads. The run
// ends "not ready", naming both versions, and reads nothing else of the file.
type NotReady struct {
	// File is the file, relative to the root, slash-separated.
	File string
	// Found is the format version the file says it is written in.
	Found int
	// Reads is the newest format version this engine reads.
	Reads int
}

func (e *NotReady) Error() string {
	return fmt.Sprintf("%s is written in format %d and this engine reads up to format %d; update the engine", e.File, e.Found, e.Reads)
}

// Finding is one problem in a file a person wrote: the file, relative to the
// root, the 1-based line (0 when none is known) and a sentence saying what is
// wrong and what to do.
type Finding struct {
	File string
	Line int
	Msg  string
	// Fix is the change to offer, "" when there is none to name.
	Fix string
	// Prose is whether the prose lint made it of a statement it does not
	// hold: the one finding migrate's read-back counts and does not refuse.
	Prose bool
	// Names is whether the names check made it (NamesIn): a caller tells a
	// names finding by this mark, never by its words.
	Names bool
	// of is the rule a finding of a load from tables is of, "" for none:
	// CheckTables puts it at that rule's site.
	of model.RuleID
}

func (f Finding) String() string {
	s := f.File + ": " + f.Msg
	if f.Line > 0 {
		s = fmt.Sprintf("%s:%d: %s", f.File, f.Line, f.Msg)
	}
	if f.Fix != "" {
		s += " (fix: " + f.Fix + ")"
	}
	return s
}

// Loaded is a book read from a repository: where it was found, what was read
// of it and what is wrong with it. A book with findings is partial: the
// identity or the structure that failed is the zero value.
type Loaded struct {
	// Dir is the folder of rulebook.json, relative to the root, "" for the
	// root itself, slash-separated.
	Dir string
	// Book is what was read.
	Book model.Book
	// Findings are the problems, in the order of the files read.
	Findings []Finding
	// Notices are what a check says that is not a problem: a check that did
	// not run, and why.
	Notices []Finding
	// Sites is where each rule is written, by entity (rule:<id>), so a delta
	// can be rendered into its file.
	Sites map[string]Site
	// Clashed is where the first rule of Book.Clashed with each id is written,
	// by that id: the rule a renumber gives a new id, which Sites does not
	// hold, since it names the rule that kept the id.
	Clashed map[model.RuleID]Site
	// Held is how many migrated rules the prose lint holds: each statement
	// that still has the digest its conversion recorded.
	Held int
	// Files are the book's own files: each file the load read, from the
	// root, in the order it first read each. A file in the book's folder
	// that the load never reads (a person's notes, build output, a file git
	// ignores) is not one of them.
	Files []string
	// Checkers are the rows of the table of checker code, in name order, in a
	// book loaded from the tables. Nothing here holds them to the folders.
	Checkers []model.CheckerRecord
	// at is where the subjects of the contract checks stand, for Contracts.
	at *positions
}

// skipped is whether a file's path lies where the go tool does not look for
// packages: below a folder named testdata, or one whose name starts with "."
// or "_". A rulebook there is a fixture or a hidden copy, never the book.
func skipped(file string) bool {
	folders := strings.Split(file, "/")
	for _, f := range folders[:len(folders)-1] {
		if f == "testdata" || strings.HasPrefix(f, ".") || strings.HasPrefix(f, "_") {
			return true
		}
	}
	return false
}

// Find answers the folder, relative to root, that holds the one rulebook.yaml
// of the repository, "" when it is the root's own. A rulebook.yaml below a
// testdata folder, or a folder starting with "." or "_", is not a book (the
// set the go tool skips). Of what is left the shallowest wins, the one with
// the fewest path segments: a deeper one is an embedded fixture, not a book,
// and nothing reports it. None is ErrNoBook, and two at the shallowest depth
// are ErrTwoBooks naming both.
func Find(tree port.Tree, root model.Root) (string, error) {
	return findFolder(tree, root, IdentityFile)
}

// FindTables is Find for the store form: the folder that holds the one file
// named file, which the caller takes from the contract context's TableFiles
// for the rulebook table (this context does not name the tables, arch.ports.6).
// Nothing reads a row to find the folder. The same folders are skipped and the
// same errors answered as Find. A rulebook kept in rulebook.json is found with the
// tables' book by one depth rule, and both in one folder are two books.
func FindTables(tree port.Tree, root model.Root, file string) (string, error) {
	if file == "" || strings.Contains(file, "/") {
		return "", fmt.Errorf("the rulebook's table file %q is not a file name", file)
	}
	names := []string{file}
	if file == "rulebook.jsonl" {
		names = append(names, RulebookFile)
	}
	return findFolder(tree, root, names...)
}

// findFolder is the folder, relative to root, of the one file that bears one of
// names.
func findFolder(tree port.Tree, root model.Root, names ...string) (string, error) {
	entries, err := tree.List(root, "", model.Every)
	if err != nil {
		return "", fmt.Errorf("list the repository: %w", err)
	}
	var found []string
	depth := 0
	for _, e := range entries {
		if e.Dir || !slices.Contains(names, path.Base(e.Path)) || skipped(e.Path) {
			continue
		}
		d := strings.Count(e.Path, "/")
		switch {
		case len(found) == 0 || d < depth:
			found, depth = []string{e.Path}, d
		case d == depth:
			found = append(found, e.Path)
		}
	}
	switch len(found) {
	case 0:
		return "", ErrNoBook
	case 1:
		dir := path.Dir(found[0])
		if dir == "." {
			dir = ""
		}
		return dir, nil
	}
	// The folder of the first is answered with the error, so a caller can
	// tell how deep the two are.
	dir := path.Dir(found[0])
	if dir == "." {
		dir = ""
	}
	return dir, fmt.Errorf("%w: %s and %s; keep one", ErrTwoBooks, found[0], found[1])
}

func join(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}
