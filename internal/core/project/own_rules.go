package project

// A project's own rules: the two members of the pin that name them.

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"
)

// The pin's members for the project's own rules, and what a refusal calls the
// rulebook's entry, which has a name of its own.
const (
	ownKey    = "own"
	nameKey   = "name"
	entryWhat = "a rulebook's entry"
)

// own is the pin's own and name, both or neither: the folder of the project's
// own rules and the word their ids begin with.
func (r pinReader) own() (folder, name string, err error) {
	rawFolder, hasFolder := r.doc[ownKey]
	rawName, hasName := r.doc[nameKey]
	switch {
	case !hasFolder && !hasName:
		return "", "", nil
	case !hasName:
		return "", "", r.refuse(r.lines[ownKey], "has own and no name: name the word the ids of your own rules begin with, as acme")
	case !hasFolder:
		return "", "", r.refuse(r.lines[nameKey], "has name and no own: it is the word your own rules' ids begin with; write own, their folder, or take name out")
	}
	folder, ok := rawFolder.(string)
	if !ok {
		return "", "", r.refuse(r.lines[ownKey], "own must be the folder of your own rules, a string, and it is %s", kindOf(rawFolder))
	}
	if why := ownFault(folder); why != "" {
		return "", "", r.refuse(r.lines[ownKey], "own %s", why)
	}
	name, ok = rawName.(string)
	switch {
	case !ok:
		return "", "", r.refuse(r.lines[nameKey], "name must be the word your own rules' ids begin with, a string, and it is %s", kindOf(rawName))
	case !partWord().MatchString(name):
		return "", "", r.refuse(r.lines[nameKey], "name %s begins no rule's id: write small letters alone, as acme", asJSON(name))
	case name == "gragas":
		return "", "", r.refuse(r.lines[nameKey], "name gragas is gragas's own: name your project")
	}
	return folder, name, nil
}

// partWord is the first word of a rule's id, as the rulebook's contract has it.
func partWord() *regexp.Regexp { return regexp.MustCompile(`^[a-z]+$`) }

// ownFault is what is wrong with own as a folder inside the project, "" for
// none. A link that leads out is refused where the folder is opened.
func ownFault(own string) string {
	switch {
	case own == "":
		return "is empty: write the folder of your own rules"
	case own == ".":
		return "is the project's own folder: write one folder inside it"
	case strings.Contains(own, ":"):
		return "is an address: write a folder of the project"
	case strings.HasPrefix(own, "/"):
		return "is absolute: write the folder relative to the project"
	case slices.Contains(strings.Split(own, "/"), ".."):
		return "leaves the project: write a folder inside it, with no .. step"
	case !fs.ValidPath(own):
		return "is not a clean path: write it slash-separated, with no empty or . step and no slash at the end"
	}
	return ""
}
