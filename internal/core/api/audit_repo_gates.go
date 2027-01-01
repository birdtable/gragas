package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The four keys judged on what the gates run, through every call.

// gateTargets answers the follower for a task or a make target of the
// repository repo.
func gateTargets(words project.Words, sources []audit.Source, say func(string) string) func(fs.FS) func(tool, name string) (audit.Target, string) {
	return func(repo fs.FS) func(string, string) (audit.Target, string) {
		read := func(file string) ([]byte, error) { return fs.ReadFile(repo, file) }
		return audit.GateTargets(audit.TierInput{Repo: repo, Sources: sources, Say: say}, words.MakeTargets(read))
	}
}

func gateKeys() []string {
	return []string{audit.KeyCached, audit.KeySelected, audit.KeyGolden, audit.KeyOwnScripts}
}

// gatesReach is what the gates of one tree reach.
type gatesReach struct {
	linters []string
	tracked []string
	read    func(string) (string, error)
	texts   []audit.GateText
	out     audit.Followed
}

// trackedFS is a tree with the tracked files alone, and their folders.
type trackedFS struct {
	fs.FS
	held map[string]bool
}

func trackedOnly(repo fs.FS, tracked []string) fs.FS {
	held := map[string]bool{".": true}
	for _, p := range tracked {
		for ; p != "." && !held[p]; p = path.Dir(p) {
			held[p] = true
		}
	}
	return trackedFS{repo, held}
}

func (t trackedFS) Open(name string) (fs.File, error) {
	if !t.held[name] {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	f, err := t.FS.Open(name)
	if err != nil {
		return nil, fmt.Errorf("the tracked tree: %w", err)
	}
	return f, nil
}

// followGates follows the gates among the tracked files of repo. A step that
// was not read for its language stands after every other that was not.
func followGates(a RepoAudit, repo fs.FS, tracked []string) gatesReach {
	// what git does not track is not there in CI, nor at the merge base
	repo = trackedOnly(repo, tracked)
	f := gatesReach{linters: a.Words.read.ScriptLinters, tracked: tracked, read: func(file string) (string, error) { return readCapped(repo, file) }}
	texts, lost := audit.GateTexts(tracked, f.read, a.Words.read.ScriptInterpreters)
	target := func(string, string) (audit.Target, string) { return audit.Target{}, "the task runner was not read" }
	if a.targets != nil {
		target = a.targets(repo)
	}
	f.texts = texts
	f.out = audit.Follow(audit.FollowInput{Gates: texts, Read: f.read, Target: target, GoCheckers: a.Words.read.GoCheckers, Interpreters: a.Words.read.ScriptInterpreters, Tracked: tracked})
	f.out.Lost = append(lost, f.out.Lost...)
	slices.SortStableFunc(f.out.Lost, func(x, y audit.GateLost) int {
		switch {
		case x.Foreign == y.Foreign:
			return 0
		case x.Foreign:
			return 1
		}
		return -1
	})
	return f
}

func (f gatesReach) check(rules audit.RepoRules) ([]audit.Finding, []audit.NotChecked) {
	found, rows := audit.CheckTestSteps(rules, f.out)
	own, more := audit.CheckOwnScripts(rules, f.linters, f.tracked, f.read, f.texts, f.out)
	return append(found, own...), append(rows, more...)
}

// otherCauses is why each key is not judged where the steps in another language
// are left aside: none for a key those steps alone keep from being judged.
func (f gatesReach) otherCauses(rules audit.RepoRules) map[string]string {
	all := f.out.Lost
	isForeign := func(l audit.GateLost) bool { return l.Foreign }
	if i := slices.IndexFunc(all, isForeign); i >= 0 {
		f.out.Lost = all[:i]
	}
	_, rows := f.check(rules)
	out := map[string]string{}
	for _, n := range rows {
		// a test run in another language is not seen, so none seen is no
		// cause of its own beside it
		if n.Why != audit.NoTestRun || !slices.ContainsFunc(audit.LostFor(uncheckedKey(n), all), isForeign) {
			out[uncheckedKey(n)] = n.Why
		}
	}
	return out
}

func uncheckedKey(n audit.NotChecked) string { return strings.TrimPrefix(n.Tool, audit.Program+" ") }

// gates asks the four keys of what the gates run. A key a must rule binds and
// that cannot be judged ends the run, but where steps in another language alone
// keep it: then it is counted, and red where the merge base judged it. Without
// the words no key is judged: a step of another language would pass unnamed.
func (r *repoRun) gates(ctx context.Context, a RepoAudit, tracked []audit.Tracked) {
	if !slices.ContainsFunc(gateKeys(), func(k string) bool { return r.rules.Has(k) }) {
		return
	}
	if why := a.Words.Missing(); why != "" {
		r.noWords(why)
		return
	}
	paths := make([]string, len(tracked))
	for i, t := range tracked {
		paths[i] = t.Path
	}
	head := followGates(a, a.Src, paths)
	found, rows := head.check(r.rules)
	for _, f := range found {
		if a.Exempt != nil && f.File != "" {
			if until, ok := a.Exempt(f.Rule, f.File); ok {
				r.part(f.Key, f.File+" is exempt until "+until)
				continue
			}
		}
		r.Findings = append(r.Findings, f)
	}
	if len(rows) == 0 {
		return
	}
	other := head.otherCauses(r.rules)
	foreign := map[string]string{}
	for _, n := range rows {
		key := uncheckedKey(n)
		why, halts := other[key]
		switch {
		case !slices.Contains(r.must, key):
			r.leftOpen(key)
			r.Rows = append(r.Rows, repoRow{NotChecked: n})
		case halts:
			r.cannot(key, model.CauseFile, why)
		default:
			foreign[key] = n.Why
		}
	}
	r.foreignSteps(ctx, a, foreign)
}

// noWords leaves each key of the gates that a rule binds not judged, for why.
func (r *repoRun) noWords(why string) {
	for _, key := range gateKeys() {
		switch {
		case !r.rules.Has(key):
		case slices.Contains(r.must, key):
			r.cannot(key, model.CauseFile, why)
		default:
			r.leftOpen(key)
			r.Rows = append(r.Rows, repoRow{NotChecked: audit.Unjudged(key, why+"; "+r.rules[key]+" is not judged")})
		}
	}
}

// foreignSteps counts each key that steps in another language keep from being
// judged, each with why, and finds those the merge base judged.
func (r *repoRun) foreignSteps(ctx context.Context, a RepoAudit, foreign map[string]string) {
	if len(foreign) == 0 {
		return
	}
	judged, cause, err := r.judgedAtBase(ctx, a)
	for _, key := range gateKeys() {
		why, ok := foreign[key]
		switch {
		case !ok:
		case err != nil:
			r.cannot(key, cause, "whether the merge base judged it could not be read: "+err.Error())
		case judged[key]:
			r.leftOpen(key)
			r.Findings = append(r.Findings, audit.NotJudgedSince(r.rules, key, why))
		default:
			r.leftOpen(key)
			n := audit.Unjudged(key, why+"; "+r.rules[key]+" is not judged")
			r.Rows = append(r.Rows, repoRow{NotChecked: n, counted: true})
		}
	}
}

// judgedAtBase are the keys the merge base judged: none where there is no merge
// base, or the project had no pin there.
func (r *repoRun) judgedAtBase(ctx context.Context, a RepoAudit) (map[string]bool, model.GateCause, error) {
	base, err := a.mergeBase(ctx)
	if errors.Is(err, port.ErrNoBase) || errors.Is(err, port.ErrNoRev) {
		return nil, "", nil
	}
	if err != nil {
		return nil, model.CauseBase, err
	}
	at, err := newRevTree(ctx, nil, a.History, a.Root, base, false)
	if err != nil {
		return nil, model.CauseHistory, err
	}
	if _, ok := at.files[a.Pin]; a.Pin != "" && !ok {
		return nil, "", nil
	}
	_, rows := followGates(a, revFS{at}, at.paths()).check(r.rules)
	out := map[string]bool{}
	for _, k := range gateKeys() {
		out[k] = !slices.ContainsFunc(rows, func(n audit.NotChecked) bool { return uncheckedKey(n) == k })
	}
	return out, "", nil
}

// wholeChecks are the three checks, and each further key a rule binds.
func (r *repoRun) wholeChecks() []string {
	keys := []string{audit.KeyNames, audit.KeyTracked, audit.KeyCounts}
	for _, k := range append([]string{audit.KeyNodeMajor, audit.KeyRace, audit.KeyScripts}, gateKeys()...) {
		if r.rules.Has(k) {
			keys = append(keys, k)
		}
	}
	return keys
}
