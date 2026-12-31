package proof

import (
	"bytes"
	"cmp"
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// Inputs is the digest of everything the cell of c under j is a result of: the
// pair's digest, the binding's text, the tool, its version, the adapter's
// version and the digest of the plugin's bundle, the config set (each file's
// path and bytes, in path order), the path the tool is told to read in it,
// the engine that judged it, the proof level it was run at and the digest of
// the checker code its binding names, and, for a case whose examples are
// placed, the path, pair digest and checker code of every placed case of j,
// in j's order. Two cells with one Inputs were proven on the same inputs, so
// the later keeps the earlier's result; a change to any one of them is
// another digest, and the cell is run again.
//
// The plugin is keyed by its bundle's digest as well as its version because
// an approval binds a digest, not a version: a second bundle at the same
// version opens once it is approved too, and its parser reads the tool's
// output its own way. The version alone would keep the first bundle's cells.
//
// The engine and the level are in the key because each changes what a result
// says: another way of judging (Judging) reads the same output otherwise, and a
// pass at isolated is not a pass at sandboxed. Without them a cell proven
// isolated would be kept when sandboxed is asked, and the grid would claim a
// level no run reached. The checker code is in it for the same reason
// (architecture, the proof grid): the binding names its checker, and the code
// behind the name changes without it.
//
// The placed cases of a job are in the key because a cell's examples are run
// in one folder with theirs (runBatches), and a check that reads past one file
// (unused names, imports, a package's declarations) answers on the folder, not
// on the file. Which folder a case lands in depends on the paths and the order
// of the others, so the key holds them all and their order, not the folder
// alone. A review and a case with no pair place nothing, so they hold none and
// stand in none's key.
//
// A placed case of a job with two placed paths of one stem has one part more:
// a run parts such paths into two folders, so a cell it kept from before that
// was proven in a folder no run makes.
//
// Each part is framed by its length, so no two lists of parts make one text:
// bytes moved from one part into the next change the digest.
func Inputs(j Job, c Case) model.Digest {
	var b bytes.Buffer
	part := func(s string) {
		b.WriteString(strconv.Itoa(len(s)))
		b.WriteByte(':')
		b.WriteString(s)
	}
	part(string(c.Pair.Digest))
	part(BindingText(c.Binding.Ref(c.Rule)))
	part(j.Tool)
	part(j.Version)
	part(j.Adapter)
	part(string(j.Plugin))
	part(j.ConfigPath)
	part(j.Engine)
	part(string(j.Level))
	part(string(j.Checkers[c.Binding.Checker]))
	files := slices.SortedFunc(slices.Values(j.Config), func(x, y model.File) int { return cmp.Compare(x.Path, y.Path) })
	part(strconv.Itoa(len(files)))
	for _, f := range files {
		part(f.Path)
		part(string(f.Data))
	}
	// added to the key only for a job that links a folder, so the cells of
	// every other job keep the digest they have
	for _, p := range j.Resolved {
		part("resolved " + p)
	}
	if Places(c) && oneStemTwice(j.Cases) {
		part("parted by stem")
	}
	var beside []Case
	if Places(c) {
		beside = slices.DeleteFunc(slices.Clone(j.Cases), func(m Case) bool { return !Places(m) })
	}
	part(strconv.Itoa(len(beside)))
	for _, m := range beside {
		part(m.Binding.PairPath)
		part(string(m.Pair.Digest))
		part(m.Binding.Checker)
		part(string(j.Checkers[m.Binding.Checker]))
	}
	return model.Digest(digest.Prefixed(b.Bytes()))
}

// AtBaseInputs is what a cell of c is keyed by where its examples held at the
// base's value and not at the changed one, and "" for a case with no base's
// value. It holds both sets of inputs, so only a run that tried the changed
// value first makes it, and a change of either stales the cell.
func AtBaseInputs(j Job, c Case) model.Digest {
	if c.AtBase == nil {
		return ""
	}
	at := c.AtBase.Job
	at.Level = j.Level
	return model.Digest(digest.Prefixed([]byte("at the base's value " + string(Inputs(at, c.AtBase.Case)) + " " + string(Inputs(j, c)))))
}

// oneStemTwice is whether two placed cases name paths that differ in their
// extension alone, so a run proves them in two folders.
func oneStemTwice(cases []Case) bool {
	at := map[string]string{}
	for _, c := range cases {
		if !Places(c) {
			continue
		}
		p := c.Binding.PairPath
		if first, ok := at[stem(p)]; ok && first != p {
			return true
		}
		at[stem(p)] = p
	}
	return false
}

// Places is whether runJob places c's examples in a folder and runs the tool
// on them: a binding below the reviewed rung, with a pair path.
func Places(c Case) bool {
	return c.Binding.Rung != model.MaxRung && c.Binding.PairPath != ""
}
