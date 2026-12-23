package tool

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
)

// The scratch folder is named by a path, and what stands at a name can change
// between two steps. So Bind keeps the identity of the folder it found there,
// and every step reaches the folder through a root that is held to it.

// scratchStood is the scratch folder of sc, whose identity is folder, and the
// made folder it is a folder of. One that does not resolve is kept with no real
// path, which no held step is given.
func scratchStood(sc model.Scratch, folder fs.FileInfo) []stood {
	at := found("the scratch folder", sc.Dir)
	at.info = folder
	if sc.Made == "" {
		return []stood{at}
	}
	return []stood{at, found("the made folder", sc.Made)}
}

// boundFolder opens the folder at dir, slash-separated, and answers its
// identity, read from the open folder so that no later look at the name changes
// it. With was set, any other folder there is refused, however the name reaches
// it.
func boundFolder(dir string, was fs.FileInfo) (_ *os.Root, _ fs.FileInfo, err error) {
	name := filepath.FromSlash(dir)
	fail := func(err error) error { return fmt.Errorf("the scratch folder %s: %w", hosttrust.Quote(dir), err) }
	changed := refused("the scratch folder "+hosttrust.Quote(dir)+" is no longer the folder the runner was bound to", "run the command again")
	root, err := os.OpenRoot(name)
	if err != nil {
		return nil, nil, fail(err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, root.Close())
		}
	}()
	f, err := root.Open(".")
	if err != nil {
		return nil, nil, fail(err)
	}
	got, err := f.Stat()
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, nil, fail(err)
	}
	if was != nil && !os.SameFile(was, got) {
		return nil, nil, changed
	}
	return root, got, nil
}
