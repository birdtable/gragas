package link

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The suffixes a line of fills may put behind a place, for a tool that takes a
// folder in another form than the project writes it.
const (
	// suffixFiles has a folder's files matched wherever the folder lies, for a
	// tool that matches absolute paths.
	suffixFiles = "files"
	// suffixImports has a folder's packages named as an import of them is
	// written: the folder's own and, as a prefix, those below it.
	suffixImports = "imports"
)

// PlaceNamed is what a line of fills names, without its suffix.
func PlaceNamed(named string) string {
	out, _, _ := strings.Cut(named, "|")
	return out
}

// Importing is places with each given imports as what reads a folder's import
// path.
func Importing(places map[string]Place, imports func(folder string) (string, error)) map[string]Place {
	out := make(map[string]Place, len(places))
	for id, p := range places {
		p.Import = imports
		out[id] = p
	}
	return out
}

// knownSuffix refuses a suffix nobody knows, and any on an excluded place,
// where the line at has one.
func knownSuffix(at, suffix string, suffixed, excluded bool) error {
	switch {
	case !suffixed:
		return nil
	case suffix != suffixFiles && suffix != suffixImports:
		return fmt.Errorf("fills %s has the suffix |%s, which is neither |%s nor |%s", at, suffix, suffixFiles, suffixImports)
	case excluded:
		return fmt.Errorf("fills %s excludes a place and has the suffix |%s: a suffix goes on no excluded place", at, suffix)
	}
	return nil
}

// suffix puts the spot's values in the form its suffix asks. Each value is a
// folder and everything below it, written folder/**.
func (s *spot) suffix(suffix string, imports func(string) (string, error)) error {
	out := make([]string, 0, 2*len(s.values))
	for _, v := range s.values {
		folder, ok := folderOf(v)
		if !ok {
			return fmt.Errorf("fills %s: the place %s has %q, which is no folder/**, so |%s can't be said of it", s.at, s.named, v, suffix)
		}
		if suffix == suffixFiles {
			out = append(out, "**/"+v)
			continue
		}
		if imports == nil {
			return errors.New("fills " + s.at + ": no module is read here, so |imports can't be filled")
		}
		pkg, err := imports(folder)
		if err != nil {
			return fmt.Errorf("fills %s: %w", s.at, err)
		}
		out = append(out, pkg+"$", pkg+"/")
	}
	s.values = out
	// a folder is two values as imports, so a list even for a place of one
	s.one = s.one && suffix == suffixFiles
	return nil
}

// folderOf is the folder of a value written folder/**, a plain path below the
// project's root.
func folderOf(v string) (string, bool) {
	folder, ok := strings.CutSuffix(v, "/**")
	// no part empty, "." or "..": not the root, not above it, one way to write it
	odd := func(part string) bool { return part == "" || part == "." || part == ".." }
	return folder, ok && !strings.ContainsAny(folder, `*?[]{}\`) && !slices.ContainsFunc(strings.Split(folder, "/"), odd)
}
