package link

import (
	"errors"
	"fmt"
	"path"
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
	// suffixBasePath has a folder of the project named from the repository's
	// root, as the tool writes it, for a folder a rule does not hold in. It
	// goes on an excluded place only: a folder matched wherever it lies would let
	// go more than the project named, the whole of a checkout whose path holds
	// it.
	suffixBasePath = "base-path"
)

// basePath is what the tool puts the repository's root for, where the built
// file has its paths count from there.
const basePath = "${base-path}"

// PlaceNamed is what a line of fills names, without its "!" and its suffix.
func PlaceNamed(named string) string {
	out, _, _ := strings.Cut(strings.TrimPrefix(named, "!"), "|")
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

// Standing is places with each told the folder the project lies in below the
// repository's root, "" or "." at the root itself.
func Standing(places map[string]Place, folder string) map[string]Place {
	out := make(map[string]Place, len(places))
	for id, p := range places {
		p.Below = folder
		out[id] = p
	}
	return out
}

// Unplaced is places with each told why the folder the project lies in cannot
// be told.
func Unplaced(places map[string]Place, why error) map[string]Place {
	out := make(map[string]Place, len(places))
	for id, p := range places {
		p.Unplaced = why
		out[id] = p
	}
	return out
}

// knownSuffix refuses a suffix nobody knows, |base-path on a place the line
// does not exclude and any other on one it does, where the line at has one.
func knownSuffix(at, suffix string, suffixed, excluded bool) error {
	switch {
	case !suffixed:
		return nil
	case suffix == suffixBasePath && !excluded:
		return fmt.Errorf("fills %s has the suffix |%s, a suffix for an excluded place only: a place that is not excluded takes |%s", at, suffix, suffixFiles)
	case suffix == suffixBasePath:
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
func (s *spot) suffix(suffix string, place Place) error {
	// a glob reads these as more than themselves, and would let go more
	if suffix == suffixBasePath && strings.ContainsAny(place.Below, globMarks) {
		return fmt.Errorf("fills %s: the project's folder %q holds a mark a glob reads, so |%s can't be said of it", s.at, place.Below, suffix)
	}
	out := make([]string, 0, 2*len(s.values))
	for _, v := range s.values {
		folder, ok := folderOf(v)
		if !ok {
			return fmt.Errorf("fills %s: the place %s has %q, which is no folder/**, so |%s can't be said of it", s.at, s.named, v, suffix)
		}
		switch suffix {
		case suffixFiles:
			out = append(out, "**/"+v)
			continue
		case suffixBasePath:
			if place.Unplaced != nil {
				return fmt.Errorf("fills %s: %w", s.at, place.Unplaced)
			}
			out = append(out, basePath+"/"+path.Join(place.Below, v))
			continue
		}
		if place.Import == nil {
			return errors.New("fills " + s.at + ": no module is read here, so |imports can't be filled")
		}
		pkg, err := place.Import(folder)
		if err != nil {
			return fmt.Errorf("fills %s: %w", s.at, err)
		}
		out = append(out, pkg+"$", pkg+"/")
	}
	s.values = out
	// a folder is two values as imports, so a list even for a place of one
	s.one = s.one && suffix != suffixImports
	return nil
}

// globMarks are what a glob does not read as itself.
const globMarks = `*?[]{}\`

// folderOf is the folder of a value written folder/**, a plain path below the
// project's root.
func folderOf(v string) (string, bool) {
	folder, ok := strings.CutSuffix(v, "/**")
	// no part empty, "." or "..": not the root, not above it, one way to write it
	odd := func(part string) bool { return part == "" || part == "." || part == ".." }
	return folder, ok && !strings.ContainsAny(folder, globMarks) && !slices.ContainsFunc(strings.Split(folder, "/"), odd)
}
