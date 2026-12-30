package store

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// notReady is a load this machine is not set up for, in the words and the step
// a person acts on. It matches port.ErrNotReady.
type notReady struct{ model.Refusal }

// Error holds the step too: an ending made of the words alone still says it.
func (e *notReady) Error() string { return e.Observed() + "; " + e.Hint() }

// Is matches port.ErrNotReady.
func (e *notReady) Is(target error) bool { return target == port.ErrNotReady }

// openable is the not ready of a private folder go-sql's runner opens no file
// in: the name of the folder or of one above it holds ':'. The drive or root the
// path starts at is no such name. The path is not said: the temp folder is what
// the person sets.
func openable(dir string) error {
	for d := dir; d != filepath.Dir(d); d = filepath.Dir(d) {
		if strings.Contains(filepath.Base(d), ":") {
			return colonRefused()
		}
	}
	return nil
}

func colonRefused() error {
	r, err := model.NewRefusal(model.NotReady,
		"the path of the temp folder holds ':', which the database takes in no file's name, so gragas cannot open the rulebook it loads there", nil,
		"set the temp folder (TMPDIR, or TMP on Windows) to a folder whose path holds no ':'")
	if err != nil {
		return fmt.Errorf("model new refusal: %w", err)
	}
	return &notReady{r}
}
