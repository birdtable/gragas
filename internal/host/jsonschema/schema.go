// Package jsonschema checks documents against JSON Schemas, through
// santhosh-tekuri/jsonschema, the one package that imports it. Nothing is
// fetched, and a schema is read from the repository.
package jsonschema

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// maxSchemaErrors is how many schema errors one file reports.
const maxSchemaErrors = 10

// maxMessage is the longest schema message kept, in characters.
const maxMessage = 200

// schemaBase is the URL the schemas are registered under. Nothing is fetched.
const schemaBase = "file:///rulebook/schema/"

// validator checks documents against one schema.
type validator struct {
	schema *jsonschema.Schema
	// raw is the schema as written, to order errors at one place by the
	// order of the keywords in the schema.
	raw any
}

// schemaFinding is one schema error at a place in the document.
type schemaFinding struct {
	path    []string
	rank    int
	seq     int
	message string
}

// Problem is one schema error: the source line of its place, 0 when none is
// known, and what it says.
type Problem struct {
	Line int
	Msg  string
}

// Set is the compiled schemas, by file name.
type Set struct {
	byName map[string]*validator
}

// Validate checks doc against the schema file named schema.
func (s *Set) Validate(schema string, doc any) []Problem { return s.validate(schema, doc, nil) }

// validate is Validate with each word of doc said as say does, or as it is
// where say is nil.
func (s *Set) validate(schema string, doc any, say func(string) string) []Problem {
	if say == nil {
		say = func(word string) string { return word }
	}
	v, ok := s.byName[schema]
	if !ok {
		return []Problem{{Msg: "schema " + schema + " was not compiled"}}
	}
	return v.validate(doc, say)
}

// Compile reads each named schema from dir in src and compiles it. A schema
// may refer to another only by a name in the same list.
func Compile(src fs.FS, dir string, names ...string) (*Set, error) {
	files := make([]model.File, 0, len(names))
	for _, name := range names {
		data, err := fs.ReadFile(src, path.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("read schema %s: %w", name, err)
		}
		files = append(files, model.File{Path: name, Data: data})
	}
	return compile(files)
}

// compile compiles the schemas in files, each named by its Path.
func compile(files []model.File) (*Set, error) {
	c := jsonschema.NewCompiler()
	raws := map[string]any{}
	names := make([]string, 0, len(files))
	for _, f := range files {
		name, data := f.Path, f.Data
		names = append(names, name)
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("parse schema %s: %w", name, err)
		}
		if err := c.AddResource(schemaBase+name, doc); err != nil {
			return nil, fmt.Errorf("add schema %s: %w", name, err)
		}
		raw, err := ordered.ParseYAML(data)
		if err != nil {
			return nil, fmt.Errorf("read schema %s for keyword order: %w", name, err)
		}
		raws[name] = raw
	}
	out := &Set{byName: map[string]*validator{}}
	for _, name := range names {
		s, err := c.Compile(schemaBase + name)
		if err != nil {
			return nil, fmt.Errorf("compile schema %s: %w", name, err)
		}
		out.byName[name] = &validator{schema: s, raw: raws[name]}
	}
	return out, nil
}

// validate returns the schema errors in doc, sorted by place, as
// "schema at <place>: <message>" with the source line of the place.
func (v *validator) validate(doc any, say func(string) string) []Problem {
	err := v.schema.Validate(ordered.Plain(doc))
	if err == nil {
		return nil
	}
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return []Problem{{Msg: "schema: " + err.Error()}}
	}
	var found []schemaFinding
	v.collect(ve, doc, say, &found)
	slices.SortStableFunc(found, func(a, b schemaFinding) int {
		if c := comparePath(a.path, b.path); c != 0 {
			return c
		}
		if c := cmp.Compare(a.rank, b.rank); c != 0 {
			return c
		}
		return cmp.Compare(a.seq, b.seq)
	})
	out := make([]Problem, 0, min(len(found), maxSchemaErrors))
	for _, f := range found[:min(len(found), maxSchemaErrors)] {
		way := make([]string, len(f.path))
		for i, k := range f.path {
			way[i] = say(k)
		}
		place := say(strings.Join(way, "/"))
		if len(f.path) == 0 {
			place = "top"
		}
		out = append(out, Problem{
			Line: ordered.LineAt(doc, f.path),
			Msg:  "schema at " + place + ": " + truncate(f.message, maxMessage),
		})
	}
	return out
}

func (v *validator) collect(e *jsonschema.ValidationError, doc any, say func(string) string, out *[]schemaFinding) {
	if len(e.Causes) > 0 {
		for _, c := range e.Causes {
			v.collect(c, doc, say, out)
		}
		return
	}
	inst := valueAt(doc, e.InstanceLocation)
	node := v.schemaNode(e)
	for _, msg := range messages(e.ErrorKind, inst, say) {
		*out = append(*out, schemaFinding{path: e.InstanceLocation, rank: rank(node, e.ErrorKind.KeywordPath()), seq: len(*out), message: msg})
	}
	// The validator stops at a type error, where the rulebook has always
	// gone on to report an enum the value is not in as well.
	if _, isType := e.ErrorKind.(*kind.Type); isType && node != nil {
		if want, ok := node.Get("enum"); ok {
			if l, ok := want.([]any); ok && !slices.ContainsFunc(l, func(x any) bool { return ordered.Repr(x) == ordered.Repr(inst) }) {
				*out = append(*out, schemaFinding{path: e.InstanceLocation, rank: rank(node, []string{"enum"}), seq: len(*out), message: said(inst, say) + " is not one of " + ordered.Repr(l)})
			}
		}
	}
}

// schemaNode is the schema object, as written, that an error came from.
func (v *validator) schemaNode(e *jsonschema.ValidationError) *ordered.Map {
	_, frag, _ := strings.Cut(e.SchemaURL, "#")
	node := v.raw
	for seg := range strings.SplitSeq(strings.TrimPrefix(frag, "/"), "/") {
		if seg == "" {
			continue
		}
		if s, err := url.PathUnescape(seg); err == nil {
			seg = s
		}
		seg = strings.ReplaceAll(strings.ReplaceAll(seg, "~1", "/"), "~0", "~")
		m, ok := node.(*ordered.Map)
		if !ok {
			return nil
		}
		node, _ = m.Get(seg)
	}
	if m, ok := node.(*ordered.Map); ok {
		return m
	}
	return nil
}

// rank is the position of a keyword in its schema object, -1 when unknown.
func rank(node *ordered.Map, keywordPath []string) int {
	if node == nil || len(keywordPath) == 0 {
		return -1
	}
	return slices.Index(node.Keys(), keywordPath[0])
}

// notSaid stands for a value of which no writing is known to be complete.
const notSaid = "a value that is not shown"

// said is the repr of a value of the document: say lays on each of its texts
// and keys as read, then on the repr, before anything is cut. A value of two
// texts or more is said a second way too, its repr as read: a login split over
// two of them is seen there alone, and a word behind an escape in the repr in
// its own text alone. Where say changes that repr and the two differ, neither
// is given.
func said(v any, say func(string) string) string {
	apart := say(ordered.Repr(words(v, say)))
	if texts(v) < 2 {
		return apart
	}
	return complete(ordered.Repr(v), apart, say)
}

// complete is apart, the writing of two texts or more each said by itself, or
// notSaid where say changes read, their writing as read, into another.
func complete(read, apart string, say func(string) string) string {
	if whole := say(read); whole != read && whole != apart {
		return notSaid
	}
	return apart
}

// keys is the unknown keys of a mapping as a sentence lists them, said as a
// value of the document is.
func keys(props []string, say func(string) string) string {
	read, apart := make([]string, len(props)), make([]string, len(props))
	for i, p := range props {
		read[i], apart[i] = ordered.Repr(p), ordered.Repr(say(p))
	}
	listed := say(strings.Join(apart, ", "))
	if len(props) < 2 {
		return listed
	}
	return complete(strings.Join(read, ", "), listed, say)
}

// texts is how many texts and keys v holds.
func texts(v any) int {
	n := 0
	switch v := v.(type) {
	case string:
		return 1
	case []any:
		for _, x := range v {
			n += texts(x)
		}
	case *ordered.Map:
		for _, k := range v.Keys() {
			n += 1 + texts(v.Val(k))
		}
	}
	return n
}

// words is v with say laid on each of its texts and keys.
func words(v any, say func(string) string) any {
	switch v := v.(type) {
	case string:
		return say(v)
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = words(x, say)
		}
		return out
	case *ordered.Map:
		out := ordered.NewMap(0)
		for _, k := range v.Keys() {
			out.Set(say(k), words(v.Val(k), say), v.KeyLine(k))
		}
		return out
	}
	return v
}

// messages words a schema error of kind k on the value inst as report lines.
func messages(k jsonschema.ErrorKind, inst any, say func(string) string) []string {
	r := said(inst, say)
	switch k := k.(type) {
	case *kind.Required:
		out := make([]string, 0, len(k.Missing))
		for _, p := range k.Missing {
			out = append(out, ordered.Repr(p)+" is a required property")
		}
		return out
	case *kind.AdditionalProperties:
		props := slices.Sorted(slices.Values(k.Properties))
		verb := "were"
		if len(props) == 1 {
			verb = "was"
		}
		return []string{fmt.Sprintf("Additional properties are not allowed (%s %s unexpected)", keys(props, say), verb)}
	case *kind.Type:
		want := make([]string, len(k.Want))
		for i, w := range k.Want {
			want[i] = ordered.Repr(w)
		}
		return []string{r + " is not of type " + strings.Join(want, ", ")}
	case *kind.Enum:
		return []string{r + " is not one of " + ordered.Repr(k.Want)}
	case *kind.Pattern:
		return []string{r + " does not match " + ordered.Repr(k.Want)}
	case *kind.MinLength:
		return []string{r + " " + shortWord(k.Want)}
	case *kind.MinItems:
		return []string{r + " " + shortWord(k.Want)}
	case *kind.Minimum:
		return []string{r + " is less than the minimum of " + k.Want.RatString()}
	default:
		// The library's own sentence, which say never sees. Of the ones
		// these schemas can reach none repeats a value: "format" would, and
		// nothing turns it on. A keyword added to a schema is checked here.
		return []string{k.LocalizedString(message.NewPrinter(language.English))}
	}
}

func shortWord(want int) string {
	if want == 1 {
		return "should be non-empty"
	}
	return "is too short"
}

func valueAt(v any, p []string) any {
	for _, seg := range p {
		switch cur := v.(type) {
		case *ordered.Map:
			v, _ = cur.Get(seg)
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(cur) {
				return nil
			}
			v = cur[i]
		default:
			return nil
		}
	}
	return v
}

// comparePath orders places in a document: numbers as numbers, keys as text.
func comparePath(a, b []string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		ai, aerr := strconv.Atoi(a[i])
		bi, berr := strconv.Atoi(b[i])
		if aerr == nil && berr == nil {
			if c := cmp.Compare(ai, bi); c != 0 {
				return c
			}
			continue
		}
		if c := strings.Compare(a[i], b[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a), len(b))
}

// truncate is s cut between two words within its first n characters.
func truncate(s string, n int) string {
	i := 0
	for j := range s {
		if i == n {
			return model.CutWords(s, j, "...")
		}
		i++
	}
	return s
}

// Schema is the adapter of port.Schema: the schemas main hands it, compiled
// once at start.
type Schema struct {
	set *Set
}

// New compiles the schemas in files, each named by its Path, such as
// "rules.schema.json". A schema may refer to another only by a name in the
// same list. One that does not compile is an error and no Schema.
func New(files []model.File) (*Schema, error) {
	set, err := compile(files)
	if err != nil {
		return nil, err
	}
	return &Schema{set: set}, nil
}

// Check validates doc, one JSON document, against the schema named name. It
// answers at most ten problems sorted by place, and nil when doc is valid. A
// problem says a word of doc as say does, or as it is where say is nil.
func (s *Schema) Check(name string, doc []byte, say func(string) string) ([]model.Problem, error) {
	if !json.Valid(doc) {
		return nil, fmt.Errorf("check against %s: the document is not JSON", name)
	}
	v, err := ordered.ParseYAML(doc)
	if err != nil {
		return nil, fmt.Errorf("check against %s: read the document: %w", name, err)
	}
	return s.checked(name, v, say), nil
}

// CheckParsed is Check for a document already parsed as ordered reads it.
func (s *Schema) CheckParsed(name string, doc any, say func(string) string) []model.Problem {
	return s.checked(name, doc, say)
}

// checked is the problems of the parsed doc, its words said as say does.
func (s *Schema) checked(name string, doc any, say func(string) string) []model.Problem {
	found := s.set.validate(name, doc, say)
	if len(found) == 0 {
		return nil
	}
	out := make([]model.Problem, len(found))
	for i, p := range found {
		out[i] = model.Problem{Line: p.Line, Msg: p.Msg}
	}
	return out
}
