package porttest

import (
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// sealsPort is the fake of port.Seals: the digests kept in this world.
type sealsPort struct{ w *World }

// SeedSealsRefused makes every method of Seals answer err and change nothing,
// matched as the adapter's would be: port.ErrCarried for a state folder a
// clone carries, any other for one that cannot be read or written. nil ends it.
func (w *World) SeedSealsRefused(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sealsErr = err
}

// SealedNames is the name of every file Seals holds a digest of now, sorted.
func (w *World) SealedNames() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]string, 0, len(w.seals))
	for name := range w.seals {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// sealName refuses a name the adapter would.
func sealName(name string) error {
	if name == "." || !fs.ValidPath(name) {
		return fmt.Errorf("seals: %q names no file of the cache folder: %w", name, fs.ErrInvalid)
	}
	return nil
}

// Seal keeps d for name, in place of the one before.
func (s sealsPort) Seal(name string, d model.Digest) error {
	if err := sealName(name); err != nil {
		return err
	}
	if !d.Formed() {
		return fmt.Errorf("seals: %q is not a digest of the form sha256:<64 hex>: %w", d, fs.ErrInvalid)
	}
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if s.w.sealsErr != nil {
		return s.w.sealsErr
	}
	if s.w.seals == nil {
		s.w.seals = map[string]model.Digest{}
	}
	s.w.seals[name] = d
	return nil
}

// Sealed is the digest kept for name, and fs.ErrNotExist for none.
func (s sealsPort) Sealed(name string) (model.Digest, error) {
	if err := sealName(name); err != nil {
		return "", err
	}
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if s.w.sealsErr != nil {
		return "", s.w.sealsErr
	}
	d, ok := s.w.seals[name]
	if !ok {
		return "", notExist("sealed", name)
	}
	return d, nil
}

// KeepOnly forgets the digest of every file not in names.
func (s sealsPort) KeepOnly(names []string) error {
	for _, name := range names {
		if err := sealName(name); err != nil {
			return err
		}
	}
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if s.w.sealsErr != nil {
		return s.w.sealsErr
	}
	for name := range s.w.seals {
		if !slices.Contains(names, name) {
			delete(s.w.seals, name)
		}
	}
	return nil
}
