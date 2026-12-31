package plugintest

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// The read-back of a tool that has one config for the whole repository
// (build.readback.scope): the built files at the root are read once for each
// target and compared with the entries of all packages together. What a folder
// gets and did not ask for has to stand in not_done, one row for each key.

// spill is a key a folder gets and did not ask for as it is read back.
type spill struct{ folder, key string }

// repository reads one build golden back once for all its packages, where a
// recording of runs stands for the files at the root. It returns why C23 cannot
// run, or "". A file built in a folder is wrong with no recording too.
func (t *tally) repository(ctx context.Context, name string, req *plugin.BuildRequest, r plugin.BuildResponse, runs []recording) string {
	rec, ok := recordedFor(ctx, t.plugin, req.ToolVersion, targetsOf(req.Packages...), runs, builtFor(r, ""))
	if !ok {
		t.what = append(t.what, inFolders(name, r)...)
		for _, pkg := range req.Packages {
			t.passed = append(t.passed, notCompared(name, pkg.Folder, req.ToolVersion))
		}
		return ""
	}
	if why := noPlace(rec, name, req.ToolVersion); why != "" {
		return why
	}
	t.compared += len(req.Packages)
	red, lines := t.rule.readRepository(ctx, t.plugin, name, req, rec, r)
	t.what, t.said = append(t.what, red...), append(t.said, lines...)
	return ""
}

// inFolders names each file built in a folder, which a tool with one config for
// the repository does not read.
func inFolders(name string, r plugin.BuildResponse) (what []string) {
	for _, f := range r.Files {
		if f.Role == plugin.RoleBuilt && f.Folder != "" {
			what = append(what, fmt.Sprintf("case %s: %s is built in folder %s, and the manifest's readback says the tool has one config for the repository", name, plugin.Shown(f.Path), plugin.Shown(f.Folder)))
		}
	}
	return what
}

// readRepository reads the built files at the root back and says where they
// differ from the union of the packages' entries, or give a folder what
// not_done does not say.
func (rb readbackRule) readRepository(ctx context.Context, p Caller, name string, req *plugin.BuildRequest, rec recording, r plugin.BuildResponse) ([]string, []string) {
	var said []string
	what, built := inFolders(name, r), builtFor(r, "")
	targets := map[plugin.Target]bool{}
	for _, pkg := range req.Packages {
		for _, e := range pkg.Entries {
			targets[e.Target] = true
		}
	}
	spills := map[spill][]string{}
	for _, t := range slices.Sorted(maps.Keys(targets)) {
		cfg, have := rec.split(ctx, p, req.ToolVersion, t, built)
		got, err := p.Entries(ctx, plugin.EntriesRequest{ToolVersion: req.ToolVersion, Config: cfg, Have: have, Target: t})
		if err != nil {
			what = append(what, fmt.Sprintf("case %s: reading the built files back for %s failed: %v", name, t, err))
			continue
		}
		held := rb
		held.fromFile = len(req.Inputs) > 0
		red, lines := held.union(name, t, req.Packages, got.Entries, spills)
		what, said = append(what, red...), append(said, lines...)
	}
	return append(what, unsaid(name, spills, r.NotDone)...), said
}

// union compares the entries read back for target t with those of all
// packages, and adds to spills what a folder gets and did not ask for, with
// the rules a not_done row for it may name.
func (rb readbackRule) union(name string, t plugin.Target, pkgs []plugin.BuildPackage, got []plugin.Entry, spills map[spill][]string) (what, said []string) {
	on := map[string]plugin.Entry{}
	for _, e := range got {
		if e.On {
			on[e.Key] = e
		}
	}
	if !rb.severity {
		what = severityNotPlaced(name, t, got)
	}
	what = append(what, exceptRead(name, t, got, rb.except)...)
	keys := map[string]bool{}
	// the severities any entry of the target asks for, of any key
	raised := map[int]bool{}
	for _, pkg := range pkgs {
		for _, e := range pkg.Entries {
			if e.Target != t || e.Trial {
				continue
			}
			keys[e.Key] = true
			if e.Off == nil || !*e.Off {
				raised[rb.rank(e.Severity)] = true
			}
		}
	}
	u := unionAt{rb: rb, name: name, t: t, pkgs: pkgs, raised: raised, spills: spills}
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		g, ok := on[k]
		delete(on, k)
		red, note := u.key(k, g, ok)
		what, said = append(what, red...), append(said, note...)
	}
	return append(what, rb.unasked(name, t, pkgs, on)...), said
}

// unionAt is the union of the packages' entries for one target.
type unionAt struct {
	rb     readbackRule
	name   string
	t      plugin.Target
	pkgs   []plugin.BuildPackage
	raised map[int]bool
	spills map[spill][]string
}

// key compares one key that some package binds with what was read back of
// it, g where ok, and adds what each folder gets of it without asking.
func (u unionAt) key(k string, g plugin.Entry, ok bool) (what, said []string) {
	rb, name, t, pkgs, raised, spills := u.rb, u.name, u.t, u.pkgs, u.raised, u.spills
	// own is what each folder asks outright of k, and askers those that do
	own := map[string]plugin.BuildEntry{}
	var askers []plugin.BuildEntry
	for _, pkg := range pkgs {
		for _, e := range pkg.Entries {
			if e.Target == t && e.Key == k && !e.Trial && (e.Off == nil || !*e.Off) {
				own[pkg.Folder] = e
				askers = append(askers, e)
			}
		}
	}
	// options a package gave and that are read back are that package.s: the others
	// are then compared as they stand, a settings file or none
	given := slices.ContainsFunc(askers, func(a plugin.BuildEntry) bool { return enc(g.Options) == enc(a.Options) })
	rb.fromFile = rb.fromFile && !given
	switch {
	case len(askers) == 0:
		if ok {
			what = append(what, fmt.Sprintf("case %s: %s of %s is bound off in the preset and read back on", name, k, t))
		}
		return what, said
	case !ok:
		what = append(what, fmt.Sprintf("case %s: %s of %s is in the preset and not read back", name, k, t))
		return what, said
	case !slices.ContainsFunc(askers, func(a plugin.BuildEntry) bool { return rb.settings(g, a) }):
		what = append(what, fmt.Sprintf("case %s: %s of %s reads back with a value or options that no package asks for", name, k, t))
		return what, said
	}
	if !given {
		said = append(said, fmt.Sprintf("case %s: %s of %s reads back with options the request does not give; a settings file is among its inputs: not compared", name, k, t))
	}
	top, rules := 0, []string{}
	for _, a := range askers {
		top = max(top, rb.rank(a.Severity))
		rules = append(rules, a.Rules...)
	}
	read := rb.rank(g.Severity)
	switch {
	case read < top:
		what = append(what, fmt.Sprintf("case %s: %s of %s reads back with a weaker severity than a package asks for", name, k, t))
		return what, said
	case read > top && !raised[read]:
		what = append(what, fmt.Sprintf("case %s: %s of %s reads back with a severity that no entry asks for", name, k, t))
		return what, said
	}
	for _, pkg := range pkgs {
		e, asks := own[pkg.Folder]
		at := spill{pkg.Folder, k}
		switch {
		case !asks:
			spills[at] = append(spills[at], rules...)
		case !rb.settings(g, e) || read > rb.rank(e.Severity):
			spills[at] = append(spills[at], e.Rules...)
		}
	}
	return what, said
}

// unasked names the keys read back on that no package binds: a default is the
// tool's own, and a trial excuses its own package alone.
func (rb readbackRule) unasked(name string, t plugin.Target, pkgs []plugin.BuildPackage, on map[string]plugin.Entry) (what []string) {
	for _, k := range slices.Sorted(maps.Keys(on)) {
		if rb.defaults[k] {
			continue
		}
		// a trial excuses its own package alone
		if slices.ContainsFunc(pkgs, func(p plugin.BuildPackage) bool {
			return !slices.ContainsFunc(p.Entries, func(e plugin.BuildEntry) bool { return e.Trial && e.Target == t && e.Key == k })
		}) {
			what = append(what, fmt.Sprintf("case %s: %s of %s is read back and not in the preset", name, k, t))
		}
	}
	return what
}

// settings is whether g holds the value and options of e; options the request
// does not give are not compared where a settings file is among its inputs.
func (rb readbackRule) settings(g plugin.Entry, e plugin.BuildEntry) bool {
	return enc(g.Value) == enc(e.Value) && (enc(g.Options) == enc(e.Options) || rb.fromFile && enc(e.Options) == enc(nil))
}

// rank orders severities, 0 for none and for a plugin that places none.
func (rb readbackRule) rank(s *plugin.Severity) int {
	if s == nil || !rb.severity {
		return 0
	}
	switch *s {
	case plugin.SeverityInfo:
		return 1
	case plugin.SeverityWarning:
		return 2
	case plugin.SeverityError:
		return 3
	}
	return 0
}

// unsaid names each spill that has no not_done row of its own: a row that
// names the folder, the key and one of the rules, and that no other key of the
// folder counts.
func unsaid(name string, spills map[spill][]string, rows []plugin.NotDone) []string {
	at := slices.SortedFunc(maps.Keys(spills), func(a, b spill) int {
		return strings.Compare(a.folder+"\x00"+a.key, b.folder+"\x00"+b.key)
	})
	// taken is the spill each row counts for, folder by folder
	taken := map[string]map[int]spill{}
	var take func(s spill, tried map[int]bool) bool
	take = func(s spill, tried map[int]bool) bool {
		for i, row := range rows {
			if tried[i] || !slices.Contains(row.Folders, s.folder) || !slices.Contains(spills[s], row.Rule) || !names(row.Why, s.key) {
				continue
			}
			tried[i] = true
			if other, used := taken[s.folder][i]; !used || take(other, tried) {
				taken[s.folder][i] = s
				return true
			}
		}
		return false
	}
	var what []string
	for _, s := range at {
		if taken[s.folder] == nil {
			taken[s.folder] = map[int]spill{}
		}
		if !take(s, map[int]bool{}) {
			what = append(what, fmt.Sprintf("case %s: folder %q gets %s, which it does not ask for as it is read back, and no not_done row of its own names the folder, the key and a rule", name, s.folder, plugin.Shown(s.key)))
		}
	}
	return what
}

// names is whether why holds key with no character of a longer key beside it.
func names(why, key string) bool {
	for from := 0; key != ""; {
		i := strings.Index(why[from:], key)
		if i < 0 {
			return false
		}
		start := from + i
		before, after := []rune(why[:start]), []rune(why[start+len(key):])
		if (len(before) == 0 || !model.NamePart(before[len(before)-1])) && (len(after) == 0 || !model.NamePart(after[0])) {
			return true
		}
		from = start + 1
	}
	return false
}

// keysDiffer is whether two packages of req ask outright for different keys.
func keysDiffer(req *plugin.BuildRequest) bool {
	var first []string
	for i, pkg := range req.Packages {
		var keys []string
		for _, e := range pkg.Entries {
			if !e.Trial && (e.Off == nil || !*e.Off) {
				keys = append(keys, string(e.Target)+"\x00"+e.Key)
			}
		}
		slices.Sort(keys)
		keys = slices.Compact(keys)
		if i == 0 {
			first = keys
		} else if !slices.Equal(first, keys) {
			return true
		}
	}
	return false
}
