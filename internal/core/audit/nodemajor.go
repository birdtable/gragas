package audit

import (
	"cmp"
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// The one-Node-major check reads what a repository's tracked files say about
// the Node it runs on: a version file, package.json's engines.node and
// @types/node, a Node image of a Dockerfile and setup-node's inputs. It reads
// every tracked folder and needs no layout. A host's deploy settings are not
// read.

// NodeFile is a tracked file that may declare a Node major.
type NodeFile struct{ Path, Text string }

// NodeMajorFile says whether the tracked path p may declare a Node major.
func NodeMajorFile(p string) bool {
	switch base := path.Base(p); base {
	case ".nvmrc", ".node-version", "package.json", "action.yml", "action.yaml":
		return true
	default:
		return nodeDockerfile(base) || nodeWorkflow(p)
	}
}

func nodeDockerfile(base string) bool {
	if base == "Dockerfile" || base == "Containerfile" || strings.HasSuffix(base, ".Dockerfile") {
		return true
	}
	return strings.HasPrefix(base, "Dockerfile.") && !strings.HasSuffix(base, ".md")
}

func nodeWorkflow(p string) bool {
	return path.Dir(p) == ".github/workflows" && (strings.HasSuffix(p, ".yml") || strings.HasSuffix(p, ".yaml"))
}

// majorSpan is a run of majors, both ends in it.
type majorSpan struct{ lo, hi int }

// nodeSaid is one declaration that was read: where, what it says, and the
// majors it holds.
type nodeSaid struct {
	path, what string
	line       int
	spans      []majorSpan
}

func (d nodeSaid) agrees(e nodeSaid) bool {
	return slices.ContainsFunc(d.spans, func(x majorSpan) bool {
		return slices.ContainsFunc(e.spans, func(y majorSpan) bool { return max(x.lo, y.lo) <= min(x.hi, y.hi) })
	})
}

type nodeRead struct {
	said   []nodeSaid
	unread []string
}

// declare takes the text what of a declaration, as a range of versions.
func (r *nodeRead) declare(file string, line int, what, text string) {
	spans, ok := nodeSpans(text)
	if !ok {
		r.skip(file, line, what+" "+strconv.Quote(text)+" names no major that can be read")
		return
	}
	r.said = append(r.said, nodeSaid{path: file, line: line, what: what + " " + strconv.Quote(text), spans: spans})
}

func (r *nodeRead) skip(file string, line int, why string) {
	r.unread = append(r.unread, fmt.Sprintf("%s:%d: %s", file, line, why))
}

// CheckNodeMajor holds the declarations of the files to one Node major. A
// declaration that is a range agrees with each major it holds, so only two
// with no major in common are a finding. Fewer than two that can be read is a
// row, never a pass, and so is each declaration that cannot be read.
func CheckNodeMajor(rules RepoRules, files []NodeFile) ([]Finding, []NotChecked) {
	var r nodeRead
	files = slices.Clone(files)
	slices.SortFunc(files, func(a, b NodeFile) int { return cmp.Compare(a.Path, b.Path) })
	for _, f := range files {
		r.file(f)
	}
	var out []Finding
	for i, d := range r.said {
		if j := slices.IndexFunc(r.said[:i], func(e nodeSaid) bool { return !d.agrees(e) }); j >= 0 {
			e := r.said[j]
			out = append(out, found(rules, KeyNodeMajor, d.path, d.line,
				fmt.Sprintf("%s and %s of %s:%d hold no Node major in common", d.what, e.what, e.path, e.line)))
		}
	}
	var rows []NotChecked
	for _, why := range r.unread {
		rows = append(rows, Unjudged(KeyNodeMajor, why))
	}
	if len(r.said) < 2 {
		rows = append(rows, Unjudged(KeyNodeMajor, fmt.Sprintf(
			"fewer than two declarations of a Node version were read (%d), so no two were compared; a host's deploy settings are not read", len(r.said))))
	}
	return sorted(out), rows
}

func (r *nodeRead) file(f NodeFile) {
	switch base := path.Base(f.Path); {
	case base == ".nvmrc" || base == ".node-version":
		r.versionFile(f)
	case base == "package.json":
		r.packageJSON(f)
	case nodeDockerfile(base):
		r.dockerfile(f)
	default:
		r.actions(f)
	}
}

var nodeExact = regexp.MustCompile(`^v?\d+(\.(\d+|x|\*)){0,2}$`)

func (r *nodeRead) versionFile(f NodeFile) {
	for i, l := range strings.Split(f.Text, "\n") {
		l, _, _ = strings.Cut(l, "#")
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if !nodeExact.MatchString(l) {
			r.skip(f.Path, i+1, "the version "+strconv.Quote(l)+" names no major that can be read")
			return
		}
		r.declare(f.Path, i+1, "the version", l)
		return
	}
}

// document is the mapping f's text holds, a row where it holds none.
func (r *nodeRead) document(f NodeFile) *ordered.Map {
	v, err := ordered.ParseYAML([]byte(f.Text))
	m, ok := v.(*ordered.Map)
	if err != nil || !ok {
		r.skip(f.Path, 1, "the file could not be read as a mapping")
		return nil
	}
	return m
}

func (r *nodeRead) packageJSON(f NodeFile) {
	m := r.document(f)
	if m == nil {
		return
	}
	for _, at := range [][2]string{{"engines", "node"}, {"dependencies", "@types/node"}, {"devDependencies", "@types/node"}} {
		sub := m.Sub(at[0])
		if sub == nil {
			continue
		}
		if v, ok := sub.Get(at[1]); ok {
			r.declare(f.Path, sub.KeyLine(at[1]), at[0]+"."+at[1], fmt.Sprint(v))
		}
	}
}

var fromLine = regexp.MustCompile(`(?i)^\s*FROM\s+(?:--\S+\s+)*(\S+)`)

var imageMajor = regexp.MustCompile(`^(\d+)(\.\d+)*(-.*)?$`)

func (r *nodeRead) dockerfile(f NodeFile) {
	for i, l := range strings.Split(f.Text, "\n") {
		m := fromLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		ref, _, _ := strings.Cut(m[1], "@")
		if strings.Contains(ref, "$") {
			r.skip(f.Path, i+1, "the image "+strconv.Quote(m[1])+" is named by a build argument")
			continue
		}
		name, tag, _ := strings.Cut(ref, ":")
		if path.Base(name) != "node" || name != "node" && path.Base(path.Dir(name)) != "library" {
			continue
		}
		if major := imageMajor.FindStringSubmatch(tag); major != nil {
			r.declare(f.Path, i+1, "the image's Node", major[1])
		} else {
			r.skip(f.Path, i+1, "the image "+strconv.Quote(m[1])+" names no Node major")
		}
	}
}

// actions reads setup-node's inputs in the steps of a workflow's jobs and of
// a composite action.
func (r *nodeRead) actions(f NodeFile) {
	m := r.document(f)
	if m == nil {
		return
	}
	var steps []any
	if runs := m.Sub("runs"); runs != nil {
		steps = append(steps, runs.List("steps")...)
	}
	if jobs := m.Sub("jobs"); jobs != nil {
		for _, name := range jobs.Keys() {
			if job := jobs.Sub(name); job != nil {
				steps = append(steps, job.List("steps")...)
			}
		}
	}
	for _, step := range ordered.Maps(steps) {
		if with := step.Sub("with"); with != nil && strings.HasPrefix(step.Str("uses"), "actions/setup-node@") {
			r.setupNode(f.Path, with)
		}
	}
}

func (r *nodeRead) setupNode(file string, with *ordered.Map) {
	if v, ok := with.Get("node-version"); ok && fmt.Sprint(v) != "" {
		r.declare(file, with.KeyLine("node-version"), "setup-node's node-version", fmt.Sprint(v))
		return
	}
	// A version file of the names read here is a declaration of its own.
	if v := with.Str("node-version-file"); v != "" && !slices.Contains([]string{".nvmrc", ".node-version", "package.json"}, path.Base(v)) {
		r.skip(file, with.KeyLine("node-version-file"), "setup-node reads its version from "+strconv.Quote(v)+", which is not read")
	}
}

var (
	rangeOperator = regexp.MustCompile(`(>=|<=|>|<|=|\^|~)\s+`)
	rangeWord     = regexp.MustCompile(`^(>=|<=|>|<|=|\^|~>|~)?v?(\d+|x|\*)((?:\.(?:\d+|x|\*))*)(-[0-9A-Za-z.-]+)?$`)
)

// nodeSpans is the majors a version range holds, false where it is not a
// range of numbers: a release line's name, a tag, a path or an expression.
func nodeSpans(text string) ([]majorSpan, bool) {
	var out []majorSpan
	for alt := range strings.SplitSeq(text, "||") {
		words := strings.Fields(rangeOperator.ReplaceAllString(alt, "$1"))
		if len(words) == 3 && words[1] == "-" {
			words = []string{">=" + words[0], "<=" + words[2]}
		}
		if len(words) == 0 {
			return nil, false
		}
		span := majorSpan{0, math.MaxInt}
		for _, w := range words {
			s, ok := comparator(w)
			if !ok {
				return nil, false
			}
			span.lo, span.hi = max(span.lo, s.lo), min(span.hi, s.hi)
		}
		out = append(out, span)
	}
	return out, true
}

func comparator(word string) (majorSpan, bool) {
	m := rangeWord.FindStringSubmatch(word)
	if m == nil {
		return majorSpan{}, false
	}
	all := majorSpan{0, math.MaxInt}
	n, err := strconv.Atoi(m[2])
	if err != nil {
		return all, m[2] == "x" || m[2] == "*"
	}
	// whole says the version is its major alone: nothing under it but zeros
	// or wildcards.
	whole := strings.Trim(m[3], ".0x*") == ""
	switch m[1] {
	case ">=":
		return majorSpan{n, all.hi}, true
	case ">":
		if strings.Trim(m[3], ".x*") == "" {
			n++
		}
		return majorSpan{n, all.hi}, true
	case "<=":
		return majorSpan{0, n}, true
	case "<":
		if whole {
			n--
		}
		return majorSpan{0, n}, true
	}
	return majorSpan{n, n}, true
}
