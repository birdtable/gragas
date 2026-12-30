package gate

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/ordered"
)

// ErrNoList is a file that should hold a list and holds none, so its count
// would be a 0 nobody read.
var ErrNoList = errors.New("holds no such list")

// ListOf is the list member holds in the file name of fsys, a YAML or JSON
// document with no key written twice. A file with no such list is an error,
// never a count of 0.
func ListOf(fsys fs.FS, name, member string) ([]any, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	v, err := ordered.ParseStrict(data)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if doc, ok := v.(*ordered.Map); ok {
		if list, ok := doc.Val(member).([]any); ok {
			return list, nil
		}
	}
	return nil, fmt.Errorf("%s: %s: %w", name, member, ErrNoList)
}
