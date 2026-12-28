package plugintest

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// scope is the files a preset asks one entry in: the globs its rules hold in,
// none for everywhere, and the globs left out, both from the package's folder.
// why says why a read-back cannot be compared with them, "" where it can.
type scope struct {
	files, exempt []string
	off           bool
	why           string
}

// scopesOf is the scope of each key of target t that the package asks for in
// some files alone. A key with an item that holds everywhere is asked
// everywhere. A key with several items holds in the files of all of them.
func scopesOf(pkg plugin.BuildPackage, t plugin.Target) map[string]scope {
	items := map[string][]plugin.BuildEntry{}
	for _, e := range pkg.Entries {
		if e.Target == t && !e.Trial {
			items[e.Key] = append(items[e.Key], e)
		}
	}
	out := map[string]scope{}
	for key, of := range items {
		if slices.ContainsFunc(of, func(e plugin.BuildEntry) bool { return len(e.Files) == 0 && len(e.Exempt) == 0 }) {
			continue
		}
		out[key] = scopeOf(pkg.Folder, of)
	}
	return out
}

// scopeOf is the scope of one key's items, none of which holds everywhere.
func scopeOf(folder string, of []plugin.BuildEntry) scope {
	var files, exempt []string
	offs := 0
	for _, e := range of {
		files, exempt = append(files, e.Files...), append(exempt, e.Exempt...)
		if e.Off != nil && *e.Off {
			offs++
		}
	}
	s := scope{off: offs == len(of)}
	if offs > 0 && !s.off {
		s.why = "its rules are on in some files and off in others"
	}
	if len(of) > 1 && len(exempt) > 0 {
		s.why = "its rules are asked in different files with some left out"
	}
	var below, belowOut bool
	s.files, below = fromFolder(folder, files)
	s.exempt, belowOut = fromFolder(folder, exempt)
	if !below || !belowOut {
		s.why = "a glob of the preset is not below the package's folder"
	}
	return s
}

// fromFolder is globs, which count from the repository's root, as they count
// from folder, where a read-back's exceptions count from. ok is false for a
// glob that does not say its files from there.
func fromFolder(folder string, globs []string) ([]string, bool) {
	var out []string
	for _, g := range globs {
		if folder != "" && !strings.HasPrefix(g, "**/") {
			rest, ok := strings.CutPrefix(g, folder+"/")
			if !ok {
				return nil, false
			}
			g = rest
		}
		out = append(out, g)
	}
	return set(out), true
}

// set is globs sorted, each once.
func set(globs []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(globs)))
}

// inFiles is what the entries read back say of the keys asked in some files
// alone. A key read back with the files asked is handed on as an entry that
// holds, with what it has in those files and no exception, so diff compares it
// as it does the rest. A key read back with other files is wrong, and one that
// cannot be compared is said; both leave want and got.
func inFiles(name string, t plugin.Target, scopes map[string]scope, want []plugin.PresetEntry, got []plugin.Entry, needed bool) (w []plugin.PresetEntry, g []plugin.Entry, red, said []string) {
	drop := map[string]bool{}
	read := map[string]bool{}
	for _, e := range got {
		s, ok := scopes[e.Key]
		if !ok {
			g = append(g, e)
			continue
		}
		in, wrong, unread := e, "", s.why
		switch {
		case s.off && s.why == "" && !e.On && len(e.Except) == 0:
			// off with no exception is off in its files, whatever a read can say
		case !needed && e.Except != nil:
			g = append(g, e) // exceptRead says what is wrong with it
			drop[e.Key] = true
			continue
		case !needed:
			unread = "the manifest's needs does not name entry-except, so a read says no files"
		case unread == "":
			in, wrong, unread = readIn(s, e)
		}
		switch {
		case unread != "":
			said = append(said, fmt.Sprintf("case %s: %s of %s: not compared, %s", name, plugin.Shown(e.Key), t, unread))
			drop[e.Key] = true
		case wrong != "":
			red = append(red, fmt.Sprintf("case %s: %s of %s %s", name, plugin.Shown(e.Key), t, wrong))
			drop[e.Key] = true
		default:
			g = append(g, in)
		}
	}
	for _, p := range want {
		if _, ok := scopes[p.Key]; ok {
			if drop[p.Key] || read[p.Key] {
				continue
			}
			read[p.Key] = true
		}
		w = append(w, p)
	}
	g = slices.DeleteFunc(g, func(e plugin.Entry) bool { return drop[e.Key] && (needed || e.Except == nil) })
	return w, g, red, slices.Sorted(maps.Keys(setOf(said)))
}

func setOf(lines []string) map[string]bool {
	out := map[string]bool{}
	for _, l := range lines {
		out[l] = true
	}
	return out
}

// exceptions is what the exceptions of one entry say, of each kind: the globs
// of those by files and of those by outside, how many are by outside, how many
// switch the entry on, and whether one is partial.
type exceptions struct {
	files, outside []string
	outsides       int
	ons, offs      int
	partial        bool
}

func exceptionsOf(e plugin.Entry) exceptions {
	var out exceptions
	for _, x := range e.Except {
		if x.Partial != nil && *x.Partial {
			out.partial = true
		}
		if x.On != nil && *x.On {
			out.ons++
		}
		if x.On != nil && !*x.On {
			out.offs++
		}
		if x.Outside != nil {
			out.outsides++
			out.outside = append(out.outside, x.Outside...)
		} else {
			out.files = append(out.files, x.Files...)
		}
	}
	out.files, out.outside = set(out.files), set(out.outside)
	return out
}

const otherFiles = "reads back holding in other files than the preset asks"

// readIn holds the exceptions of one entry read back to the files asked. A
// plugin says them in one of two ways: the entry holds, with exceptions that
// switch it off outside its files and in the files left out; or it is off,
// with an exception that switches it on in its files, or outside the files
// left out. It answers the entry as it holds in the files asked, or what is
// wrong, or why the two cannot be compared.
func readIn(s scope, e plugin.Entry) (in plugin.Entry, wrong, unread string) {
	x := exceptionsOf(e)
	switch {
	case x.partial:
		return e, "", "an exception is read back as partial"
	case s.off && (e.On || x.ons > 0):
		return e, "is bound off in the preset and read back on in some files", ""
	case s.off:
		e.Except = []plugin.Except{}
		return e, "", ""
	case len(e.Except) == 0 && e.On:
		return e, "reads back holding everywhere, and the preset asks it in some files alone", ""
	case len(e.Except) == 0:
		return e, "is in the preset and not read back", ""
	case e.On:
		in, wrong = readOn(s, e, x)
		return in, wrong, ""
	case len(s.files) > 0 && len(s.exempt) > 0:
		return e, "", "it is read back off with exceptions, which do not say whether the files left out are among those it holds in"
	}
	in, wrong = readOff(s, e, x)
	return in, wrong, ""
}

// readOn is readIn of an entry that holds: off outside its files, and off in
// the files left out.
func readOn(s scope, e plugin.Entry, x exceptions) (plugin.Entry, string) {
	if x.offs != len(e.Except) || !slices.Equal(x.files, s.exempt) || x.outsides != min(len(s.files), 1) || !slices.Equal(x.outside, s.files) {
		return e, otherFiles
	}
	e.Except = []plugin.Except{}
	return e, ""
}

// readOff is readIn of an entry that is off but for its exceptions, asked in
// files or with files left out, not both.
func readOff(s scope, e plugin.Entry, x exceptions) (plugin.Entry, string) {
	byFiles := len(s.files) > 0 && x.outsides == 0 && slices.Equal(x.files, s.files)
	outsideLeft := len(s.exempt) > 0 && x.outsides == 1 && len(e.Except) == 1 && slices.Equal(x.outside, s.exempt)
	if x.ons != len(e.Except) || !byFiles && !outsideLeft {
		return e, otherFiles
	}
	held := holding(e, e.Except[0])
	for _, more := range e.Except[1:] {
		if !sameSettings(held, holding(e, more)) {
			return e, "reads back with different settings in the files the preset asks"
		}
	}
	return held, ""
}

func sameSettings(a, b plugin.Entry) bool {
	sev := func(e plugin.Entry) plugin.Severity {
		if e.Severity == nil {
			return ""
		}
		return *e.Severity
	}
	return sev(a) == sev(b) && enc(a.Value) == enc(b.Value) && enc(a.Options) == enc(b.Options)
}

// holding is e as it holds where x applies: what x leaves out is e's own.
func holding(e plugin.Entry, x plugin.Except) plugin.Entry {
	e.On, e.Except = true, []plugin.Except{}
	if x.Severity != nil {
		e.Severity = x.Severity
	}
	if x.Value != nil {
		e.Value = x.Value
	}
	if x.Options != nil {
		e.Options = x.Options
	}
	return e
}
