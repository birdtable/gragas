package audit

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pathglob"
)

// Against is how one setting of an entry stands against a binding that is on:
// weaker says what is weaker, unjudged why no word can be given, and both ""
// is held. The same scale judges an entry and each of its exceptions.
type Against func(b Binding, e plugin.Entry) (weaker, unjudged string)

// TrackedFiles is every file the repository tracks, by its path from the project's
// root. Known is false where the list is not held whole, which is never read
// as a repository that tracks nothing. Submodules are the folders whose files
// the list does not name.
type TrackedFiles struct {
	Paths      []string
	Known      bool
	Submodules []string
}

// show is text of the project as check prints it: as in.Shown makes it, else
// escaped.
func (in Input) show(text string) string {
	if in.Shown == nil {
		return plugin.Shown(text)
	}
	return in.Shown(text)
}

// judgeSettings is what an entry that holds its binding's key says beyond on
// and off: the findings of its own setting and of each exception, what has no
// word, and the weakening exceptions that reach no tracked file today. A
// finding of the rule's is waived by its name, as any other is. file is the
// config the entry was read from, whose folder an exception's globs count
// from.
func judgeSettings(in Input, c config, b Binding, e plugin.Entry, res *Result) {
	if in.Against == nil {
		return
	}
	// an entry that is off is judged by judgeEntry, and has no word of its own
	// here
	if e.On && !b.Off {
		switch w, u := in.Against(b, e); {
		case w != "":
			saysWeaker(in, c, b, w, res)
		case u != "":
			saysUnjudged(in, c, b, u, res)
		}
	}
	judgeExcepts(in, c, b, e, res)
}

func settingSays(c config, b Binding, missing string) Finding {
	return Finding{Rule: b.Rule, Tool: b.Tool, Key: b.Key, File: c.File, Missing: missing}
}

// saysWeaker adds a weaker setting to res, as waived where its rule is.
func saysWeaker(in Input, c config, b Binding, missing string, res *Result) {
	unlessWaived(in, b.Rule, settingSays(c, b, missing), res, &res.Findings)
}

// saysUnjudged adds what of a setting could not be judged to res, as waived
// where its rule is: a waiver is the way out for a setting with a good reason.
func saysUnjudged(in Input, c config, b Binding, missing string, res *Result) {
	unlessWaived(in, b.Rule, settingSays(c, b, missing), res, &res.Unjudged)
}

// unlessWaived adds f to the list into, or to res's exempt where rule is
// waived.
func unlessWaived(in Input, rule string, f Finding, res *Result, into *[]Finding) {
	if until, ok := lookup(in, rule, f.File); ok {
		res.Exempt = append(res.Exempt, Exempt{f, until})
		return
	}
	*into = append(*into, f)
}

// judgeExcepts is judgeSettings of the exceptions alone.
func judgeExcepts(in Input, c config, b Binding, e plugin.Entry, res *Result) {
	if in.Against == nil {
		return
	}
	say := func(missing string) Finding { return settingSays(c, b, missing) }
	weaker := func(missing string) { saysWeaker(in, c, b, missing, res) }
	unjudged := func(why string) { saysUnjudged(in, c, b, why, res) }
	base := path.Join(in.Dir, path.Dir(c.File))
	if base == "." {
		base = ""
	}
	for _, x := range e.Except {
		if x.Partial != nil && *x.Partial {
			at := "a place it does not name"
			if x.At != nil {
				at = in.show(*x.At)
			}
			unjudged(b.Key + " has a setting that was not read whole, at " + at)
			continue
		}
		w, u := holdsThere(in, b, e, x)
		if w == "" && u == "" {
			continue
		}
		where := exceptPaths(x, in.show)
		reached, why := in.reachesOnce(base, x)
		switch {
		case why != "":
			unjudged(b.Key + " " + where + ": " + why)
		case w != "" && reached && !b.Off && ownerOf(in, b, base, x) != nil:
			o := ownerOf(in, b, base, x)
			res.Given = append(res.Given, say(b.Key+" "+where+" "+w+": given to "+in.show(o.Named)+o.Since))
		case w != "" && reached:
			missing := b.Key + " " + where + " " + w
			weaker(missing)
			if _, waived := lookup(in, b.Rule, c.File); !waived && !b.Off && x.On != nil && !*x.On {
				*in.off = append(*in.off, offRow{say(missing), where, b.Soft})
			}
		case w != "":
			res.Unmatched = append(res.Unmatched, say(b.Key+" "+where+" "+w+", and matches no tracked file today"))
		case reached:
			unjudged(b.Key + " " + where + ": " + u)
		default:
			res.Unmatched = append(res.Unmatched, say(b.Key+" "+where+" is not judged, and matches no tracked file today"))
		}
	}
}

// reachKey is what reaches answers from beside the list of tracked files and
// show, which are the same within one read of one config.
type reachKey struct {
	base    string
	outside bool
	globs   string
}

type reachAnswer struct {
	reached bool
	why     string
}

// reachesOnce is reaches, asked once for exceptions that name the same paths;
// with nowhere to keep the answer, it asks each time.
func (in Input) reachesOnce(base string, x plugin.Except) (bool, string) {
	globs := x.Files
	if x.Outside != nil {
		globs = x.Outside
	}
	key := reachKey{base, x.Outside != nil, fmt.Sprintf("%q", globs)}
	if a, ok := in.kept[key]; ok {
		return a.reached, a.why
	}
	reached, why := reaches(in.Tracked, base, x, in.show)
	if in.kept != nil {
		in.kept[key] = reachAnswer{reached, why}
	}
	return reached, why
}

// holdsThere judges what holds under x: the entry, with what x says in place
// of the entry's own.
func holdsThere(in Input, b Binding, e plugin.Entry, x plugin.Except) (weaker, unjudged string) {
	there := e
	if x.On != nil {
		there.On = *x.On
	}
	if x.Severity != nil {
		there.Severity = x.Severity
	}
	if x.Value != nil {
		there.Value = x.Value
	}
	if x.Options != nil {
		there.Options = x.Options
	}
	switch {
	case b.Off && there.On:
		return "is on, and the rulebook binds it off: " + b.Reason, ""
	case b.Off:
		return "", ""
	}
	return in.Against(b, there)
}

// exceptPaths names the paths of x as a person reads them.
func exceptPaths(x plugin.Except, show func(string) string) string {
	globs, word := x.Files, "for "
	if x.Outside != nil {
		globs, word = x.Outside, "outside "
	}
	shown := make([]string, len(globs))
	for i, g := range globs {
		shown[i] = show(g)
	}
	return word + strings.Join(shown, ", ")
}

// Says is x as a person reads it: its paths, as show makes them, and what holds there,
// with what says setting, or that it was not read whole; and that it matches no
// tracked file today, or why that is not known. base is the folder of the
// config, "" for the project's own.
func Says(t TrackedFiles, base string, x plugin.Except, setting string, show func(string) string) string {
	if x.Partial != nil && *x.Partial {
		at := "a place it does not name"
		if x.At != nil {
			at = show(*x.At)
		}
		return "a setting that was not read whole, at " + at
	}
	out := exceptPaths(x, show) + ": " + setting
	switch reached, why := reaches(t, base, x, show); {
	case why != "":
		out += " (" + why + ")"
	case !reached:
		out += " (matches no tracked file today)"
	}
	return out
}

// choiceForm is the start of an extended form, @(a|b) or one like it, which a
// tool may read as a choice where the engine's grammar reads letters.
var choiceForm = regexp.MustCompile(`[@+?!*]\(`)

// reaches is whether x holds for a tracked file below base, or why that is not
// known.
func reaches(t TrackedFiles, base string, x plugin.Except, show func(string) string) (bool, string) {
	// reachesOnce keys its answers on base, files or outside, and the globs:
	// whatever else is read here has to join them.
	if !t.Known {
		return false, "the list of tracked files is not held, so what it reaches is not known"
	}
	globs := x.Files
	if x.Outside != nil {
		globs = x.Outside
	}
	parsed := make([]pathglob.Glob, len(globs))
	for i, g := range globs {
		p, err := pathglob.Parse(g)
		if err != nil || choiceForm.MatchString(g) {
			return false, "the glob " + show(g) + " is none the engine reads"
		}
		parsed[i] = p
	}
	below := func(p string) (string, bool) {
		if base == "" {
			return p, true
		}
		return strings.CutPrefix(p, base+"/")
	}
	for _, p := range t.Paths {
		rel, ok := below(p)
		if ok && slices.ContainsFunc(parsed, func(g pathglob.Glob) bool { return g.Match(rel) }) == (x.Outside == nil) {
			return true, ""
		}
	}
	for _, s := range t.Submodules {
		if rel, ok := below(s); ok && reachesInto(globs, x.Outside != nil, rel) {
			return false, "it reaches into the submodule " + show(s) + ", whose files are not listed"
		}
	}
	return false, ""
}

// reachesInto is whether the paths of an exception may hold a file of the
// folder sub: those outside globs do unless one of them takes in all of sub.
func reachesInto(globs []string, outside bool, sub string) bool {
	if outside {
		return !slices.Contains(globs, "**") && !slices.Contains(globs, sub+"/**")
	}
	folder := strings.Split(sub, "/")
	return slices.ContainsFunc(globs, func(g string) bool {
		parts := strings.Split(g, "/")
		for i, name := range folder {
			switch {
			case i >= len(parts):
				return false
			case strings.Contains(parts[i], "**"):
				return true
			}
			if ok, err := pathglob.Matches(parts[i], name); err != nil || !ok {
				return false
			}
		}
		return len(parts) > len(folder)
	})
}
