package publish

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// docsFields are the fields a docs export gives a host, in the order a profile
// is read. A profile places every one of them (docs/spec.md S49).
func docsFields() []string {
	return []string{
		"title", "description", "type", "status", "owner", "enforced by",
		"rule id", "strength", "standing", "sources", "attribution",
	}
}

// DocsName answers whether name has the form of a profile's name, so that a
// name is never a path.
func DocsName(name string) bool { return docsName.MatchString(name) }

// The closed forms of what a profile writes. None of them can spell an
// expression or a reference.
var (
	docsName      = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	docsColumn    = regexp.MustCompile(`^[a-z_]+\.[a-z_]+$`)
	docsWord      = regexp.MustCompile(`^[A-Za-z0-9 _-]+$`)
	docsDimension = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	docsURL       = regexp.MustCompile(`^(?:[A-Za-z0-9_-]|[/#.]|\{[a-z_]+\.[a-z_]+\})+$`)
	docsHole      = regexp.MustCompile(`\{([a-z_]+\.[a-z_]+)\}`)
)

const docsClosed = "; a profile holds no expression, condition or reference"

// docsReader collects what is wrong with one profile.
type docsReader struct {
	file string
	has  func(column string) bool
	bad  []Finding
}

func (r *docsReader) refuse(line int, format string, args ...any) {
	r.bad = append(r.bad, Finding{File: r.file, Line: line, Msg: fmt.Sprintf(format, args...)})
}

// ReadDocsProfile reads the profile in data, the content of file. has answers
// whether "table.column" is a column of a published table or view. Every
// refusal is a finding that names its line, and a profile with one is not used.
func ReadDocsProfile(file, name string, data []byte, has func(column string) bool) (model.DocsProfile, []Finding) {
	r := &docsReader{file: file, has: has}
	out := model.DocsProfile{Name: name}
	v, err := ordered.ParseStrict(data)
	if err != nil {
		r.refuse(syntaxLine(err), "not a readable profile: %s", detail(err))
		return out, r.bad
	}
	top, ok := v.(*ordered.Map)
	if !ok {
		r.refuse(1, "a profile is an object with fields and urls")
		return out, r.bad
	}
	r.keys(top, "fields", "urls", "nav")
	out.Nav = r.nav(top)
	if fields, ok := r.object(top, "fields"); ok {
		for _, k := range fields.Keys() {
			if !slices.Contains(docsFields(), k) {
				r.refuse(lineOfKey(fields, k), "%q is no exported field; the fields are %s", k, strings.Join(docsFields(), ", "))
			}
		}
		for _, k := range docsFields() {
			if _, present := fields.Get(k); !present {
				r.refuse(lineOfKey(top, "fields"), "the field %q is not placed; a field a host does not take is written as omitted", k)
				continue
			}
			if m, ok := r.object(fields, k); ok {
				out.Fields = append(out.Fields, r.field(k, m))
			}
		}
	}
	if urls, ok := r.object(top, "urls"); ok {
		r.keys(urls, "rule", "guide")
		out.RuleURL = r.url(urls, "rule")
		out.GuideURL = r.url(urls, "guide")
	}
	if len(r.bad) > 0 {
		return model.DocsProfile{Name: name}, r.bad
	}
	return out, nil
}

// nav is the form the profile takes its navigation in, "" when it names none.
func (r *docsReader) nav(m *ordered.Map) model.DocsNav {
	v, present := m.Get("nav")
	if !present {
		return ""
	}
	if s, ok := v.(string); ok {
		switch nav := model.DocsNav(s); nav {
		case model.DocsNavMarkdown, model.DocsNavDocusaurus:
			return nav
		}
	}
	r.refuse(lineOfKey(m, "nav"), "nav is %q or %q", model.DocsNavMarkdown, model.DocsNavDocusaurus)
	return ""
}

// keys refuses a key of m that is none of known.
func (r *docsReader) keys(m *ordered.Map, known ...string) {
	for _, k := range m.Keys() {
		if !slices.Contains(known, k) {
			r.refuse(lineOfKey(m, k), "unknown key %q%s", k, docsClosed)
		}
	}
}

// object is the object under k.
func (r *docsReader) object(m *ordered.Map, k string) (*ordered.Map, bool) {
	v, _ := m.Get(k)
	o, ok := v.(*ordered.Map)
	if !ok {
		r.refuse(lineOfKey(m, k), "%q is missing or is no object", k)
	}
	return o, ok
}

// text is the text under k in the form, "" when k is not written.
func (r *docsReader) text(m *ordered.Map, k string, form *regexp.Regexp) string {
	v, present := m.Get(k)
	if !present {
		return ""
	}
	s, ok := v.(string)
	if !ok || !form.MatchString(s) {
		r.refuse(lineOfKey(m, k), "%q is not written in its plain form%s", k, docsClosed)
		return ""
	}
	return s
}

func (r *docsReader) field(name string, m *ordered.Map) model.DocsField {
	r.keys(m, "place", "column", "value", "dimension")
	f := model.DocsField{
		Name:      name,
		Column:    r.text(m, "column", docsColumn),
		Value:     r.text(m, "value", docsWord),
		Dimension: r.text(m, "dimension", docsDimension),
	}
	place, _ := m.Get("place")
	if s, ok := place.(string); ok {
		f.Place = model.DocsPlace(s)
	}
	_, column := m.Get("column")
	_, value := m.Get("value")
	switch f.Place {
	case model.DocsFrontMatter, model.DocsBody:
		if column == value {
			r.refuse(lineOfKey(m, "place"), "%q takes a column or a value, one of the two", name)
		}
	case model.DocsOmitted:
		if column || value {
			r.refuse(lineOfKey(m, "place"), "%q is omitted, so it takes no column and no value", name)
		}
	default:
		r.refuse(lineOfKey(m, "place"), "the place of %q is %q, %q or %q", name,
			model.DocsFrontMatter, model.DocsBody, model.DocsOmitted)
	}
	if f.Column != "" && !r.has(f.Column) {
		r.refuse(lineOfKey(m, "column"), "%s is no column of a published table or view", f.Column)
	}
	if _, present := m.Get("dimension"); present && f.Column != "rule_tags.tag_id" {
		r.refuse(lineOfKey(m, "dimension"), "a dimension goes with the column rule_tags.tag_id alone")
	}
	return f
}

func (r *docsReader) url(m *ordered.Map, k string) string {
	if _, present := m.Get(k); !present {
		r.refuse(m.Line, "the URL pattern %q is missing", k)
		return ""
	}
	s := r.text(m, k, docsURL)
	if strings.HasPrefix(s, "/") || strings.Contains(s, "..") {
		r.refuse(lineOfKey(m, k), "the URL pattern %q is a path under the docs base URL", k)
	}
	for _, hole := range docsHole.FindAllStringSubmatch(s, -1) {
		if !r.has(hole[1]) {
			r.refuse(lineOfKey(m, k), "%s is no column of a published table or view", hole[1])
		}
	}
	return s
}
