package project

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// The project's files beside the pin are held to the same rules
// (store.schemas.2, cli.config.2): the format member is judged first, every
// member the format does not name is refused by name, and every refusal names
// the file and the line, in a *FileError. A format newer than this gragas
// reads is a *NewerFile naming both, and a format below 1 is refused.

// FileError is a project file refused: its file, its line (0 for the whole
// file) and what is wrong.
type FileError struct{ Finding }

func (e *FileError) Error() string { return e.String() }

// NewerFile is a project file written in a format newer than this gragas
// reads. It names the file, both formats and the line of the format key, and
// ends "not ready".
type NewerFile struct {
	// Path is the file, relative to the project root.
	Path string
	// Line is the line of its format key.
	Line int
	// Name is what the file is, as "the lock".
	Name  string
	Found int64
	Reads int
}

func (e *NewerFile) Error() string {
	return fmt.Sprintf("%s:%d: %s is format %d, and this gragas reads %s format %d: install a gragas that reads %s format %d",
		e.Path, e.Line, e.Name, e.Found, e.Name, e.Reads, e.Name, e.Found)
}

// Word is the closing word a newer file ends on.
func (e *NewerFile) Word() model.Word { return model.NotReady }

// reader is one project file being read: its path, for the refusals.
type reader struct {
	file string
}

// refuse is a refusal of the file at line. What it quotes of the file's own
// words is written with each character a screen does not show escaped
// (model.Shown).
func (r reader) refuse(line int, format string, args ...any) error {
	return &FileError{finding(r.file, line, format, args...)}
}

// Nameable says whether a record of the project can name the file at s.
func Nameable(s string) bool { return inProject(s) }

// inProject is whether s names a path inside the project: relative,
// slash-separated and clean, never the root itself, and with no backslash
// or colon, which another system reads as a separator or a volume.
func inProject(s string) bool {
	return fs.ValidPath(s) && s != "." && !strings.ContainsAny(s, `\:`)
}
