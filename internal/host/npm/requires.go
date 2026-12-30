package npm

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// aliasRangeRE is a whole range of versions, as an alias without a package's name may write one: numbers, never a word.
var aliasRangeRE = regexp.MustCompile(`^` + aliasVersion + `(( +| +- +| *\|\| *)` + aliasVersion + `)*$`)

const aliasVersion = `(\*|([~^]|[<>]=?|=)? *v?[0-9]+(\.([0-9]+|[xX*])){0,2}(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?)`

// packageRE is the form of a package's name: a scope or none, then one name. A text with a colon, one more slash or @, or
// white space is an address, a path or nothing npm installs, and may hold a login.
var packageRE = regexp.MustCompile(`^(@` + namePart + `/)?` + namePart + `$`)

const namePart = `[^.@/\\:\s\pZ\pC][^@/\\:\s\pZ\pC]*`

// Requires answers what the package.json of those bytes requires, as the port says: every name of its four tables, one
// row for each way a name is required. An error names the file and no text of it.
func (Reader) Requires(p string, data []byte) (model.DependencyManifest, bool, error) {
	if path.Base(p) != File {
		return model.DependencyManifest{}, false, nil
	}
	if len(data) > maxManifest {
		return model.DependencyManifest{}, false, &model.ManifestNotRead{Path: p, Why: tooLargeWhy()}
	}
	out, err := requires(data)
	if err != nil {
		return model.DependencyManifest{}, false, &model.ManifestNotRead{Path: p, Why: err.Error()}
	}
	return out, true, nil
}

func requires(data []byte) (model.DependencyManifest, error) {
	out := model.DependencyManifest{Ecosystem: model.EcosystemNode}
	doc, err := decode(data)
	if err != nil {
		return out, errors.New("not a package.json") // the parser's words quote the file
	}
	if out.Name, err = ownName(doc); err != nil {
		return out, err
	}
	rows := map[model.Requirement]bool{}
	for _, key := range []string{"dependencies", "devDependencies", "optionalDependencies", "peerDependencies"} {
		names, err := table(doc, key)
		if err != nil {
			return out, errors.New(key + " is no object of texts")
		}
		for name, spec := range names {
			row, err := requirement(name, spec)
			if err != nil {
				return out, fmt.Errorf("%s: %w", key, err)
			}
			rows[row] = true
		}
	}
	out.Requires = slices.SortedFunc(maps.Keys(rows), func(a, b model.Requirement) int {
		return slices.Compare([]string{a.Name, a.InPlace, string(a.From)}, []string{b.Name, b.InPlace, string(b.From)})
	})
	return out, nil
}

// ownName is the name a package.json gives itself, "" where it gives none or one that is no package's: npm installs such
// a project, and no manifest can require it.
func ownName(doc map[string]json.RawMessage) (string, error) {
	var name string
	if raw, ok := doc["name"]; ok {
		if err := json.Unmarshal(raw, &name); err != nil {
			return "", errors.New("name is no text")
		}
	}
	if !packageRE.MatchString(name) {
		return "", nil
	}
	return name, nil
}

// requirement is one name of a table by the kind of its spec. A range and a tag hold neither a colon nor a slash. An
// alias that is one word is a package's name, as npm reads it, also where another tool takes it for a tag: npm:latest.
func requirement(name, spec string) (model.Requirement, error) {
	row := model.Requirement{Name: name, From: model.FromRegistry}
	if name == "" {
		return row, errors.New("a dependency has no name")
	}
	if !packageRE.MatchString(name) {
		return model.Requirement{}, errors.New("a dependency's name is no package's")
	}
	spec = strings.TrimSpace(spec)
	if alias, ok := strings.CutPrefix(spec, "npm:"); ok {
		// the first character may be a scope's own @
		at := strings.LastIndex(alias, "@")
		if at <= 0 && aliasRangeRE.MatchString(alias) {
			return row, nil // a range of the package itself
		}
		if at > 0 {
			alias = alias[:at]
		}
		if !packageRE.MatchString(alias) || strings.ContainsAny(alias, "^~<>=*|") {
			return row, errors.New("an alias names no package")
		}
		if alias != name {
			row.InPlace = alias
		}
		return row, nil
	}
	starts := func(with ...string) bool {
		return slices.ContainsFunc(with, func(s string) bool { return strings.HasPrefix(spec, s) })
	}
	switch {
	case starts("catalog:"): // a version the workspace keeps in one place
	case starts("workspace:"):
		row.From = model.FromWorkspace
	case starts("file:", "link:", "portal:", "./", "../", "~/", "/") || packed(spec) && !strings.Contains(spec, ":"):
		row.From = model.FromFolder
	case strings.ContainsAny(spec, ":/"):
		row.From = model.FromAddress
	}
	return row, nil
}

// packed is whether the spec is the name of a packed package's file.
func packed(spec string) bool {
	low := strings.ToLower(spec)
	return slices.ContainsFunc([]string{".tgz", ".tar.gz", ".tar"}, func(end string) bool { return strings.HasSuffix(low, end) })
}
