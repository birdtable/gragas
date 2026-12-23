package coreapi

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/model"
)

// MaxQueryPaths is the most paths one query is asked about.
const MaxQueryPaths = 100_000

// queryName says whether a parameter may be called name: a word the query's
// text can hold after a $ as it stands.
func queryName(name string) bool {
	for i, r := range name {
		letter := 'a' <= r && r <= 'z'
		if !letter && (i == 0 || r != '_' && (r < '0' || r > '9')) {
			return false
		}
	}
	return name != ""
}

// QueryParams reads each text, typed as name=value, as a parameter.
func QueryParams(typed []string) ([]model.QueryParam, error) {
	var out []model.QueryParam
	seen := map[string]bool{}
	for _, t := range typed {
		name, value, ok := strings.Cut(t, "=")
		// judged whole, before the cut at the =: such a word is not quoted
		unquoted := ShownWord(t) != t || holdsLogin(t)
		switch {
		case !ok && unquoted:
			return nil, &model.QueryUsage{Msg: "--param takes name=value, and a word given has no equals sign"}
		case !queryName(name) && unquoted:
			return nil, &model.QueryUsage{Msg: "--param: a word given is not a name: a name is lower-case letters, digits and underscores, a letter first"}
		case !ok:
			return nil, &model.QueryUsage{Msg: fmt.Sprintf("--param takes name=value, and %q has no equals sign", t)}
		case !queryName(name):
			return nil, &model.QueryUsage{Msg: fmt.Sprintf("--param %q is not a name: a name is lower-case letters, digits and underscores, a letter first", name)}
		case name == model.QueryFiles:
			return nil, &model.QueryUsage{Msg: "--param cannot be named files: $files is the list of the paths given with --file or --files-from"}
		case seen[name]:
			return nil, &model.QueryUsage{Msg: fmt.Sprintf("--param %s is given twice", name)}
		}
		seen[name] = true
		out = append(out, model.QueryParam{Name: name, Value: value})
	}
	return out, nil
}

// queryPaths are the paths asked, each typed from the folder here, as the store
// has a project's files: from folder, both below the repository's root. A path
// no file there can have is refused, and none is opened: a path is a value of
// the query. nil stays nil, so a query learns whether paths were given.
func queryPaths(asked []string, here, folder string) ([]string, error) {
	if asked == nil {
		return nil, nil
	}
	if len(asked) > MaxQueryPaths {
		return nil, &model.QueryRefused{Msg: fmt.Sprintf("a query is asked about at most %d paths", MaxQueryPaths)}
	}
	out := make([]string, 0, len(asked))
	for _, a := range asked {
		refuse := func(why string) error {
			return &model.QueryRefused{Msg: fmt.Sprintf("the path %q %s", ShownWord(a), why)}
		}
		rel := path.Join(here, a)
		switch {
		case ShownWord(a) != a || holdsLogin(a) || holdsLogin(rel):
			// not refuse, which quotes the path
			return nil, &model.QueryRefused{Msg: "a path given holds an address, which no file here has"}
		case a == "":
			return nil, refuse("is empty")
		case !utf8.ValidString(a) || strings.ContainsFunc(a, model.Unshowable):
			return nil, refuse("holds a character that cannot be shown")
		case strings.HasPrefix(a, "/"):
			return nil, refuse("is absolute: give it from the working folder")
		case !fs.ValidPath(rel):
			return nil, refuse("leaves the repository")
		}
		if folder != "" {
			below, ok := strings.CutPrefix(rel, folder+"/")
			if !ok {
				return nil, refuse("is not below the project's folder " + folder)
			}
			rel = below
		}
		out = append(out, rel)
	}
	return out, nil
}
