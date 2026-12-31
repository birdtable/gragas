package proof

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// PairsDir is the folder of a rulebook's root that holds the example pairs:
// pairs/<rule id>/<n>/ with good.* and bad.*, where further bad examples may
// lie as bad-<n>.* (A56, S44).
const PairsDir = "pairs"

// MostExample is the most bytes one side of a pair may hold, one file or a
// whole tree. A pair is foreign data from a repository: one past the limit is
// a finding, never read whole.
const MostExample = 1 << 20

// MostTreeFiles is the most files one side of a pair may hold when it is a
// tree.
const MostTreeFiles = 64

// MostBadFiles bounds the bad examples of one pair, the first among them,
// since the tool runs once for each.
const MostBadFiles = 16

// Example is one side of a pair. A side that is one file has its name in the
// pair's folder and its whole content; the name is "good" or "bad" and an
// extension, which is the pair's language to the tool that reads it. A side
// that is a tree is the folder good/ or bad/: Name is "good" or "bad", Data is
// nil and Files are its files, by their paths inside it, sorted. A tree is for
// an entry that needs more than one file to fire, and it is placed as the
// project's root.
type Example struct {
	Name  string
	Data  []byte
	Files []model.File
}

// Pair is a rule's example pair as the rulebook holds it: a good side and a
// bad one, both files or both trees, the target the rule says they are, and a
// digest of both that a run keys its result by.
type Pair struct {
	Rule   model.RuleID
	Number int
	Target model.TargetType
	Good   Example
	Bad    Example
	// MoreBad are the examples of bad-<n>.*, by n, which only a pair of files
	// has. The tool has to report every one of them on its own.
	MoreBad []Example
	// Digest covers the name and content of each example, so a cell of one
	// pair never answers for another. A contract document fixes a cell's key,
	// binding and tool version, and this is no part of it.
	Digest model.Digest
	// Own are the paths of the project's examples where they are in place of
	// the rulebook's, and nil for the rulebook's own.
	Own *model.PinExamples
}

// Finding is something wrong in the pairs of a rulebook that does not stop the
// others from loading. A pair whose good example trips the bad check is not
// one: it is a proof result, not a load error.
type Finding struct {
	Rule model.RuleID
	// Pair is the pair's number, or 0 when the finding is about a rule or a
	// binding as a whole.
	Pair int
	Msg  string
}

// String is the finding as a line a person reads.
func (f Finding) String() string { return f.Said(nil) }

// Said is String with the rule's id hidden by say before it is cut.
func (f Finding) Said(say Say) string {
	if f.Pair == 0 {
		return fmt.Sprintf("%s: %s", clip(say, string(f.Rule)), f.Msg)
	}
	return fmt.Sprintf("%s pair %d: %s", clip(say, string(f.Rule)), f.Pair, f.Msg)
}

// Loaded is what LoadPairs found: the pairs that are whole, in the order of
// the rules and then the numbers, and every finding, in the same order.
type Loaded struct {
	Pairs    []Pair
	Findings []Finding
}

// folder is one pairs/<id>/<n>/ as the listing shows it, before it is read.
type folder struct {
	good, bad           []string // the paths of the files named good.* and bad.*
	goodTree, badTree   []string // the paths of the files below good/ and bad/
	goodBytes, badBytes int64    // what the files of a tree hold together
	more                []string // the paths of the further bad examples
	refused             bool     // a file of it has a finding of its own
	say                 Say      // the request's, for the messages of its files
	sides               place    // below it, a node for each side, folder and file of the trees taken
}

// place is one file or folder of a side as its first file spelled it.
type place struct {
	spelled string
	folder  bool
	below   map[string]*place // by Portable key
}

// LoadPairs reads pairs/<rule id>/<n>/ below root for the rules of the book.
// It never reads outside pairs/, and it reads a name only as a rule id from
// rules and a canonical positive number: a folder or file that is neither is
// a finding and is not opened. An absent pairs folder is no pairs, not an
// error. A pair with a missing or doubled side, an over-large file, a number
// its rule does not list, or a folder for no rule is a finding; a binding that
// names no pair, or one that did not load, is a finding. An error is the
// Tree's own failure to list or read.
func LoadPairs(say Say, tree port.Tree, names port.FileNames, root model.Root, rules []model.Rule) (Loaded, error) {
	entries, err := tree.List(root, PairsDir, model.Every)
	if errors.Is(err, fs.ErrNotExist) {
		entries, err = nil, nil
	}
	if err != nil {
		return Loaded{}, fmt.Errorf("list %s: %w", PairsDir, err)
	}
	known := map[model.RuleID]bool{}
	for _, r := range rules {
		known[r.ID] = true
	}
	found, out := gather(say, entries, known, names)
	for _, r := range rules {
		pairs, findings, err := loadRule(say, tree, root, r, found[r.ID])
		if err != nil {
			return Loaded{}, err
		}
		out.Pairs = append(out.Pairs, pairs...)
		out.Findings = append(out.Findings, findings...)
	}
	return out, nil
}

// gather sorts the listed files into folders by rule and number, and returns
// the findings of the names that are not a pair file, or are of no rule, and
// of the files a pair may not hold.
func gather(say Say, entries []model.Entry, known map[model.RuleID]bool, names port.FileNames) (map[model.RuleID]map[int]*folder, Loaded) {
	var out Loaded
	found := map[model.RuleID]map[int]*folder{}
	stray := map[string]bool{}
	note := func(key string, f Finding) {
		if !stray[key] {
			stray[key] = true
			out.Findings = append(out.Findings, f)
		}
	}
	for _, e := range entries {
		if e.Dir {
			continue
		}
		id, n, file, ok := named(e)
		if !ok {
			note(e.Path, Finding{Msg: fmt.Sprintf("%s is not pairs/<rule id>/<n>/good.*, bad.* or bad-<n>.*", clip(say, e.Path))})
			continue
		}
		if !known[id] {
			note(string(id), Finding{Rule: id, Msg: "a pairs folder for a rule the book does not hold"})
			continue
		}
		if found[id] == nil {
			found[id] = map[int]*folder{}
		}
		if found[id][n] == nil {
			found[id][n] = &folder{say: say}
		}
		if why := found[id][n].take(e, file, names); why != "" {
			out.Findings = append(out.Findings, Finding{Rule: id, Pair: n, Msg: why})
		}
	}
	return found, out
}

// take adds the listed file e, which is file inside the folder, or says why a
// pair may not hold it.
func (f *folder) take(e model.Entry, file string, names port.FileNames) (why string) {
	side, inside, tree := strings.Cut(file, "/")
	var keys []string
	plain := true
	if tree {
		keys, plain = portable(names, inside)
	}
	switch {
	case e.Special && sideName(side):
		why = fmt.Sprintf("%s is a link or a special file, and a pair holds files", clip(f.say, file))
	case tree && Confine(inside) != nil:
		why = fmt.Sprintf("%s is not a plain path inside the pair", clip(f.say, file))
	case tree && !plain:
		why = fmt.Sprintf("%s is not a name every system reads as one file", clip(f.say, file))
	case tree && !f.sides.hold(side, inside, keys):
		why = fmt.Sprintf("%s: a file or a folder of its path and another of its side are one name on a disk that folds them", clip(f.say, file))
	case e.Size > MostExample:
		why = fmt.Sprintf("%s is over %d bytes", clip(f.say, file), MostExample)
	case tree && side == "good":
		f.goodTree, f.goodBytes = append(f.goodTree, e.Path), f.goodBytes+e.Size
	case tree:
		f.badTree, f.badBytes = append(f.badTree, e.Path), f.badBytes+e.Size
	default:
		switch side, n, _ := sideOf(file); {
		case side == "good":
			f.good = append(f.good, e.Path)
		case n == 1:
			f.bad = append(f.bad, e.Path)
		default:
			f.more = append(f.more, e.Path)
		}
	}
	f.refused = f.refused || why != ""
	return why
}

// hold walks inside, a path of side with the Portable keys keys, below p and
// keeps each step of it. It is false at a step that is one name with a step
// kept before that is spelled another way, or is a file where that one is a
// folder. The walk is one step a name, so a deep path costs what it is long.
func (p *place) hold(side, inside string, keys []string) bool {
	steps := append([]string{side}, strings.Split(inside, "/")...)
	keys = append([]string{side}, keys...)
	for i, step := range steps {
		next, folder := p.below[keys[i]], i < len(steps)-1
		if next == nil {
			if p.below == nil {
				p.below = map[string]*place{}
			}
			next = &place{spelled: step, folder: folder}
			p.below[keys[i]] = next
		}
		if next.spelled != step || next.folder != folder {
			return false
		}
		p = next
	}
	return true
}

// sideName says whether name, one step below a pair's folder, is a side's: a
// file of it or the folder of its tree.
func sideName(name string) bool {
	stem, _, dotted := strings.Cut(name, ".")
	_, ok := stemOf(stem)
	return name == "good" || name == "bad" || dotted && ok
}

// stemOf reads a side's file name up to its first dot: good and bad count as
// 1, and bad-<n> as n, where n is at least 2 and has no leading zero.
func stemOf(stem string) (int, bool) {
	if stem == "good" || stem == "bad" {
		return 1, true
	}
	digits, ok := strings.CutPrefix(stem, "bad-")
	n, err := strconv.Atoi(digits)
	return n, ok && err == nil && n >= 2 && strconv.Itoa(n) == digits
}

// sideOf splits the file name of an example into its side and its number; ok
// says the name is one and has an extension.
func sideOf(name string) (side string, n int, ok bool) {
	stem, ext, dotted := strings.Cut(name, ".")
	n, ok = stemOf(stem)
	side, _, _ = strings.Cut(stem, "-")
	return side, n, ok && dotted && ext != ""
}

// named is pairPath for a listed entry. A link or a special file under a
// side's name keeps its place, to be refused by name; so does a path inside a
// tree, which take judges.
func named(e model.Entry) (id model.RuleID, n int, file string, ok bool) {
	id, n, file, ok = pairPath(e.Path)
	side, _, tree := strings.Cut(file, "/")
	if !ok || e.Special && sideName(side) || tree && (side == "good" || side == "bad") {
		return id, n, file, ok
	}
	_, _, _, ok = PairFile(e.Path)
	return id, n, file, ok
}

// tooLarge is why a tree of the folder is past a cap, "" when none is.
func (f *folder) tooLarge() string {
	for _, t := range []struct {
		side  string
		files int
		bytes int64
	}{{"good", len(f.goodTree), f.goodBytes}, {"bad", len(f.badTree), f.badBytes}} {
		switch {
		case t.files > MostTreeFiles:
			return fmt.Sprintf("the %s side holds more than %d files", t.side, MostTreeFiles)
		case t.bytes > MostExample:
			return fmt.Sprintf("the %s side is over %d bytes", t.side, MostExample)
		}
	}
	return ""
}

// loadRule reads the folders found for one rule, and reports its bindings.
func loadRule(say Say, tree port.Tree, root model.Root, r model.Rule, folders map[int]*folder) ([]Pair, []Finding, error) {
	listed := map[int]model.TargetType{}
	for _, p := range r.Pairs {
		listed[p.Number] = p.Target
	}
	nums := make([]int, 0, len(folders))
	for n := range folders {
		nums = append(nums, n)
	}
	slices.Sort(nums)
	var pairs []Pair
	var findings []Finding
	loaded := map[int]bool{}
	for _, n := range nums {
		p, why, err := pairOf(tree, root, r.ID, n, folders[n], listed)
		if err != nil {
			return nil, nil, err
		}
		if why != "" {
			findings = append(findings, Finding{Rule: r.ID, Pair: n, Msg: why})
			continue
		}
		loaded[n] = true
		pairs = append(pairs, p)
	}
	for _, b := range r.Bindings {
		switch {
		case b.Pair == 0:
			findings = append(findings, Finding{Rule: r.ID, Msg: fmt.Sprintf("a binding of %s names no pair", clip(say, b.Key))})
		case !loaded[b.Pair]:
			findings = append(findings, Finding{Rule: r.ID, Pair: b.Pair, Msg: fmt.Sprintf("a binding of %s names this pair, which is not there whole", clip(say, b.Key))})
		}
	}
	return pairs, findings, nil
}

// PairEntries are the files and folders below the folder of one rule's pairs, by
// their paths from root. An absent folder is none, not an error.
func PairEntries(tree port.Tree, root model.Root, id model.RuleID) ([]model.Entry, error) {
	entries, err := tree.List(root, PairsDir+"/"+string(id), model.Every)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list the pairs of %s: %w", id, err)
	}
	return entries, nil
}

// PairFile reads a path below a rulebook's root as pairs/<id>/<n>/<file>, where
// the file is good., bad. or bad-<n>. and an extension, or as a file of a tree,
// pairs/<id>/<n>/good/<path> or bad/<path>. file is what follows <n>/. ok is
// false for any other shape, and for a path inside a tree that is not a plain
// one (Confine).
func PairFile(p string) (id model.RuleID, n int, file string, ok bool) {
	id, n, file, ok = pairPath(p)
	if !ok {
		return "", 0, "", false
	}
	side, inside, tree := strings.Cut(file, "/")
	if tree {
		if (side != "good" && side != "bad") || Confine(inside) != nil {
			return "", 0, "", false
		}
		return id, n, file, true
	}
	if _, _, ok := sideOf(file); !ok {
		return "", 0, "", false
	}
	return id, n, file, true
}

// pairPath cuts p into the rule id, the number and what follows of
// pairs/<id>/<n>/<rest>.
func pairPath(p string) (id model.RuleID, n int, rest string, ok bool) {
	parts := strings.SplitN(p, "/", 4)
	if len(parts) != 4 || parts[0] != PairsDir || parts[1] == "" || parts[3] == "" {
		return "", 0, "", false
	}
	n, err := strconv.Atoi(parts[2])
	if err != nil || n < 1 || strconv.Itoa(n) != parts[2] {
		return "", 0, "", false
	}
	return model.RuleID(parts[1]), n, parts[3], true
}

// pairOf reads the files of one folder. why is "" for a whole pair, else the
// sentence of its finding; err is the Tree's failure.
func pairOf(tree port.Tree, root model.Root, id model.RuleID, n int, f *folder, listed map[int]model.TargetType) (Pair, string, error) {
	target, ok := listed[n]
	trees := [2]bool{len(f.goodTree) > 0, len(f.badTree) > 0}
	switch {
	case f.refused:
		return Pair{}, "a file of it is refused", nil
	case !ok:
		return Pair{}, "the rule does not list this pair", nil
	case trees[0] && len(f.good) > 0, trees[1] && len(f.bad) > 0:
		return Pair{}, "a pair holds good.* or good/, not both, and the same of bad", nil
	case len(f.good)+len(f.goodTree) == 0 || len(f.bad)+len(f.badTree) == 0:
		return Pair{}, "a pair holds one good.* and one bad.*", nil
	case len(f.good) > 1 || len(f.bad) > 1:
		return Pair{}, "a pair holds one good.* and one bad.*, and this holds more", nil
	case trees[0] != trees[1]:
		return Pair{}, "one side is a folder and the other a file, and both sides are of one kind", nil
	}
	more, why := f.moreBad()
	if why = cmp.Or(why, f.tooLarge()); why != "" {
		return Pair{}, why, nil
	}
	var sum bytes.Buffer
	sides := make([]Example, 2+len(more))
	for i, side := range f.inOrder(more) {
		at := PairsDir + "/" + string(id) + "/" + strconv.Itoa(n) + "/"
		paths := side.file
		isTree := len(side.files) > 0
		if isTree {
			paths = slices.Sorted(slices.Values(side.files))
			sides[i].Name = side.name
		}
		// Each file is read within the bytes its side has left, so one that
		// grew after it was listed fails the read and is never read whole.
		left := int64(MostExample)
		for _, p := range paths {
			data, err := tree.ReadWithin(root, p, left, port.AnyName)
			if err != nil {
				return Pair{}, "", fmt.Errorf("read %s: %w", clip(f.say, p), err)
			}
			left -= int64(len(data))
			name := strings.TrimPrefix(p, at)
			if _, err := plant(data); err != nil {
				return Pair{}, fmt.Sprintf("%s: %v", clip(f.say, name), err), nil
			}
			sum.WriteString(name + "\x00" + strconv.Itoa(len(data)) + "\x00")
			sum.Write(data)
			if isTree {
				sides[i].Files = append(sides[i].Files, model.File{Path: strings.TrimPrefix(name, side.name+"/"), Data: data})
				continue
			}
			sides[i] = Example{Name: name, Data: data}
		}
	}
	return Pair{Rule: id, Number: n, Target: target, Good: sides[0], Bad: sides[1], MoreBad: sides[2:], Digest: model.Digest(digest.Prefixed(sum.Bytes()))}, "", nil
}

// moreBad gives the further bad examples by number, or says what is wrong
// with them: each needs the one bad.* beside it and its extension, the numbers
// run from 2 without a gap, and MostBadFiles counts them all.
func (f *folder) moreBad() ([]string, string) {
	if len(f.more) == 0 {
		return nil, ""
	}
	if len(f.bad) != 1 {
		return nil, "bad-<n>.* needs exactly one bad.* in the same folder"
	}
	if len(f.more) >= MostBadFiles {
		return nil, fmt.Sprintf("a pair takes at most %d bad examples", MostBadFiles)
	}
	_, ext, _ := strings.Cut(path.Base(f.bad[0]), ".")
	out := make([]string, len(f.more))
	for _, p := range f.more {
		_, n, _ := sideOf(path.Base(p))
		_, got, _ := strings.Cut(path.Base(p), ".")
		switch {
		case got != ext:
			return nil, clip(f.say, path.Base(p)) + " needs the extension of " + clip(f.say, path.Base(f.bad[0]))
		case n-2 >= len(out) || out[n-2] != "":
			return nil, "number the bad-<n>.* files 2, 3, 4 and so on, without a gap"
		}
		out[n-2] = p
	}
	return out, ""
}

// sided is one example as the folder lists it: a side's name, and its one file
// or its tree's files.
type sided struct {
	name        string
	file, files []string
}

// inOrder lists good, bad, then the further bad examples.
func (f *folder) inOrder(more []string) []sided {
	all := []sided{{"good", f.good, f.goodTree}, {"bad", f.bad, f.badTree}}
	for _, p := range more {
		all = append(all, sided{name: "bad", file: []string{p}})
	}
	return all
}

// portable is the key of each step of p, and whether each is a
// name every system reads as one file, and the same one.
func portable(names port.FileNames, p string) ([]string, bool) {
	var keys []string
	for step := range strings.SplitSeq(p, "/") {
		key, err := names.Portable(step)
		if err != nil {
			return nil, false
		}
		keys = append(keys, key)
	}
	return keys, true
}

// Tree is whether the pair's sides are trees of files.
func (p Pair) Tree() bool { return len(p.Good.Files) > 0 }
