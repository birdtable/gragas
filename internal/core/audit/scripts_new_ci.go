package audit

import (
	"path"
	"regexp"
	"slices"

	"github.com/birdtable/gragas/internal/ordered"
)

// newCI reads a .gitlab-ci.yml that is new in the change, or one with another
// caller beside it, after the other files have judged: of the scripts found, one that only this read reaches or names is
// a row and no finding. It takes nothing away without a row. What it can't follow
// is a row too, and takes no finding away.
func (r *reach) newCI(found []Finding) (left []Finding, rows []NotChecked) {
	if !r.beside {
		return found, nil
	}
	alone, part := ", which is not judged", "a part of "
	if r.in.NewCI {
		alone, part = ", which is new in this change", "a part of the new "
	}
	first := len(r.kept)
	defer r.reading(GitLabCI)()
	doc := r.document(GitLabCI)
	r.gitlab(doc)
	values := textsOf(doc)
	if doc == nil {
		if text, err := r.in.Read(GitLabCI); err == nil {
			values = []string{text}
		}
	}
	for _, f := range found {
		// a value may be the name of a stage or a folder, so it has to hold the
		// whole name of the file
		whole := wordOf([]string{regexp.QuoteMeta(path.Base(f.File))})
		switch at := namedIn(r.kept[first:], f.File); {
		case r.seen[f.File]:
			rows = append(rows, Unjudged(KeyScripts, f.File+" is called from "+GitLabCI+" alone"+alone))
		case at == GitLabCI || at == "" && slices.ContainsFunc(values, whole.MatchString):
			rows = append(rows, Unjudged(KeyScripts, f.File+" is named in "+GitLabCI+" in a way that is not followed"))
		case at != "":
			rows = append(rows, Unjudged(KeyScripts, f.File+" is named in "+at+", which "+GitLabCI+" alone calls, in a way that is not followed"))
		default:
			left = append(left, f)
		}
	}
	slices.Sort(r.unread)
	for _, why := range slices.Compact(r.unread) {
		rows = append(rows, Unjudged(KeyScripts, part+GitLabCI+" was not followed: "+why))
	}
	return left, rows
}

// textsOf is each text among the values below v.
func textsOf(v any) (texts []string) {
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		for _, e := range v {
			texts = append(texts, textsOf(e)...)
		}
	case *ordered.Map:
		if v == nil {
			return nil
		}
		for _, k := range v.Keys() {
			e, _ := v.Get(k)
			texts = append(texts, textsOf(e)...)
		}
	}
	return texts
}

// gitlab reads the commands and the variables below v, from the root. The other
// values are names, of a stage or an image, and a folder may have the same one.
func (r *reach) gitlab(v any) {
	switch v := v.(type) {
	case []any:
		for _, e := range v {
			r.gitlab(e)
		}
	case *ordered.Map:
		if v == nil {
			return
		}
		for _, k := range v.Keys() {
			e, _ := v.Get(k)
			switch k {
			case "script", "before_script", "after_script", "pre_get_sources_script", "variables":
				r.all(e, "")
			case "include":
				r.cannot(GitLabCI + " takes jobs from another file (include)")
			default:
				r.gitlab(e)
			}
		}
	}
}
