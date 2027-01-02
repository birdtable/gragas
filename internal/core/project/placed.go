package project

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// presetsFolder holds the placed files of a project, one folder a tool, below
// the folder that holds .gragas/.
const presetsFolder = ".gragas/presets"

// PlaceFile is one file a release places in a project, for a tool whose config
// cannot extend an installed build.
type PlaceFile struct {
	Tool, Name string
	Data       []byte
	// Own is the project's own settings file that is merged into Data, by its
	// path from the root, "" for the release's bytes alone.
	Own string
	// Root says the file stands in the folder that holds .gragas/ itself, by
	// its name alone, as a plugin's root_file does.
	Root bool
}

// Path is where the file is placed, relative to the folder that holds
// .gragas/, as the lock names it.
func (f PlaceFile) Path() string {
	if f.Root {
		return f.Name
	}
	return path.Join(presetsFolder, f.Tool, f.Name)
}

// Placing is what placing the files of a release does to a project.
type Placing struct {
	// Targets are the files written and taken away, by path, each over the
	// bytes the project has. A file that is what the release places has none.
	Targets []model.Target
	// Changes are the targets as a plan's delta holds them.
	Changes []model.Change
	// Lines say what becomes of each file that is not left as it is.
	Lines []string
	// Said makes each of Lines from its words, for a screen that masks some. A
	// line past its end is one finished text.
	Said []Said
	// Tools are the lock's tool files after it.
	Tools []model.LockFile
}

// LinesSaid are Lines as say lets their words be said.
func (p Placing) LinesSaid(say func(string) string) []string { return saidLines(p.Lines, p.Said, say) }

// PlaceRefused is a placing that would lose what someone wrote: nothing is
// planned. The error names each file and says why.
type PlaceRefused struct{ Files []PlaceRefusal }

// PlaceRefusal is one file refused, by its path from the root, and why. Have is
// what the project has there and Want what the release places, both nil for
// what is no plain file.
type PlaceRefusal struct {
	Path, Why  string
	Have, Want []byte
}

func (e *PlaceRefused) Error() string {
	why := make([]string, 0, len(e.Files))
	for _, f := range e.Files {
		why = append(why, f.Path+" "+f.Why)
	}
	return strings.Join(why, "; ")
}

// Placed says whether a file the lock holds is one gragas placed: a file of a
// tool's folder in .gragas/presets, or below it.
func Placed(at string) bool { return PlacedTool(at) != "" }

// Misplaced says whether the file at lies below .gragas/presets and in no
// tool's folder, where gragas places none.
func Misplaced(at string) bool { return strings.HasPrefix(at, presetsFolder+"/") && !Placed(at) }

// PlacedEntry says whether a tool file the lock holds is one gragas placed: one
// in .gragas/presets, or one at the project's root by its name alone.
func PlacedEntry(at string) bool { return Placed(at) || oneStep(at) }

// PlacedTool is the tool whose folder in .gragas/presets the file at is of, or
// below, "" where at is none gragas places.
func PlacedTool(at string) string {
	rest, ok := strings.CutPrefix(at, presetsFolder+"/")
	tool, name, two := strings.Cut(rest, "/")
	if !ok || !two || !oneStep(tool) || !belowTool(name) {
		return ""
	}
	return tool
}

// belowTool says whether name is a path below a tool's folder, none of its
// steps one gragas or git keeps for itself.
func belowTool(name string) bool { return validLockPath(name) && !OfGragasOrGit(name) }

// PlacedIn is the folder of the project that holds the file at, relative to the
// root and "" for the root itself, where at is a file gragas placed.
func PlacedIn(at string) (string, bool) {
	if Placed(at) {
		return "", true
	}
	i := strings.LastIndex(at, "/"+presetsFolder+"/")
	if i < 0 || !Placed(at[i+1:]) {
		return "", false
	}
	return at[:i], true
}

// AsPlaced says whether data is the file of digest want as gragas placed it: its
// bytes, or those with the other line ends, as a checkout writes a text file.
// Every other byte counts. The digest is of the release's own bytes.
func AsPlaced(data []byte, want string) bool {
	if digest.Prefixed(data) == want {
		return true
	}
	lf := OneLineEnd(data)
	return digest.Prefixed(lf) == want || digest.Prefixed(bytes.ReplaceAll(lf, []byte("\n"), []byte("\r\n"))) == want
}

// OneLineEnd is data with \n for each \r\n. A \r with no \n after it stays.
func OneLineEnd(data []byte) []byte {
	return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
}

// oneStep says whether s names one file or folder of the folder it is in.
func oneStep(s string) bool { return validLockPath(s) && !strings.Contains(s, "/") }

// PlaceFiles decides what becomes of each file of files, and of each placed file
// the lock holds in held, over have, the bytes of those the project has, by
// the path the lock has it at. folder is the one that holds .gragas/, relative
// to the root, which the targets and the lines name each file from. It is the one judgement init, preset and upgrade place files by:
//
//   - a file as the lock holds it is replaced by the release's, and taken away
//     when the release places it no more;
//   - one that is gone is written again, so deleting a changed file is the way
//     to take the release's;
//   - one that has the release's bytes already is taken over, whoever wrote it;
//   - any other is refused by name, all of them at once, and nothing is
//     planned.
//
// A file that differs in its line ends alone is the same file (AsPlaced), and
// is not written again for them.
//
// A held file outside the presets folder is no placed file, and stays in the
// lock as it is. A tool that is not one step, or a name that is no path below
// its folder, is an error, though the answer it came from was judged: the path
// is held where it is made.
//
// unused are the tools no part of the project uses, and the line of a held file
// of one says that rather than that the release places it no more.
func PlaceFiles(folder string, files []PlaceFile, held []model.LockFile, have map[string][]byte, unused ...string) (Placing, error) {
	return PlaceFilesOff(folder, files, held, have, nil, unused...)
}

// PlaceFilesOff is PlaceFiles where off are the tools nothing of which is on,
// and the line of a held file of one says that.
func PlaceFilesOff(folder string, files []PlaceFile, held []model.LockFile, have map[string][]byte, off map[string]bool, unused ...string) (Placing, error) {
	return PlaceRooted(folder, files, held, have, Leaving{Off: off, Unused: unused})
}

// Leaving is what a placing knows of the files the release places no more.
type Leaving struct {
	// Roots are the names a file of the release's tools may have in the folder
	// itself, each with its tool. A file the lock holds at one of them is a
	// placed file; one at any other name outside the presets folder stays in
	// the lock as it is.
	Roots map[string]string
	// Off are the tools nothing of which is on, and Unused the tools no part of
	// the project uses.
	Off    map[string]bool
	Unused []string
}

// toolOf is the tool of the placed file at, "" where at is none.
func (l Leaving) toolOf(at string) string {
	if tool := PlacedTool(at); tool != "" {
		return tool
	}
	return l.Roots[at]
}

// placeable is whether f names a path it may be placed at.
func (f PlaceFile) placeable() bool {
	return oneStep(f.Tool) && belowTool(f.Name) && (!f.Root || oneStep(f.Name))
}

// PlaceRooted is PlaceFilesOff told what leaving says.
func PlaceRooted(folder string, files []PlaceFile, held []model.LockFile, have map[string][]byte, leaving Leaving) (Placing, error) {
	want := map[string]PlaceFile{}
	for _, f := range files {
		if !f.placeable() {
			return Placing{}, fmt.Errorf("the release places %q for %q, which is no path below %s/<tool>/", f.Name, f.Tool, presetsFolder)
		}
		if strings.HasPrefix(strings.ToLower(path.Base(f.Name)), ".git") {
			return Placing{}, fmt.Errorf("the release places %q for %q, a name git reads as its own", f.Name, f.Tool)
		}
		if _, twice := want[f.Path()]; twice {
			return Placing{}, fmt.Errorf("the release places %s twice", f.Path())
		}
		want[f.Path()] = f
	}
	var out Placing
	locked := map[string]string{}
	paths := make([]string, 0, len(want)+len(held))
	for at := range want {
		paths = append(paths, at)
	}
	for _, h := range held {
		if leaving.toolOf(h.Path) == "" {
			out.Tools = append(out.Tools, h)
			continue
		}
		locked[h.Path] = h.Digest
		paths = append(paths, h.Path)
	}
	slices.Sort(paths)
	refused := &PlaceRefused{}
	for _, at := range slices.Compact(paths) {
		f, placed := want[at]
		data, there := have[at]
		one := placeOne{at: at, shown: path.Join(folder, at), tool: f.Tool, own: f.Own, placed: placed, there: there, locked: locked[at], want: f.Data, have: data}
		tool := leaving.toolOf(at)
		if slices.Contains(leaving.Unused, tool) {
			one.unused = tool
		}
		if leaving.Off[tool] {
			one.off = tool
		}
		if why := one.refused(); why != "" {
			refused.Files = append(refused.Files, PlaceRefusal{Path: one.shown, Why: why, Have: data, Want: f.Data})
			continue
		}
		one.into(&out)
	}
	if len(refused.Files) > 0 {
		return Placing{}, refused
	}
	slices.SortFunc(out.Tools, func(a, b model.LockFile) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

// placeOne is one path, as the lock has it and from the root: what the release
// places there, what the lock holds for it, "" for nothing, and what the
// project has.
type placeOne struct {
	at, shown     string
	tool, own     string
	placed, there bool
	locked        string
	want, have    []byte
	// unused is the tool of the file where no part of the project uses it.
	unused string
	// off is the tool of the file where nothing of it is on.
	off string
}

// same says whether the project has the lines the release places, whatever its
// line ends.
func (o placeOne) same() bool {
	return o.placed && o.there && bytes.Equal(OneLineEnd(o.have), OneLineEnd(o.want))
}

// refused is why the file is not touched, "" when nothing of it is lost.
func (o placeOne) refused() string {
	switch {
	case !o.there || o.same() || AsPlaced(o.have, o.locked):
		return ""
	case o.locked == "":
		return "is there and gragas did not place it"
	}
	return changedWhy
}

// into adds the file to out: its line, its write and its row of the lock.
func (o placeOne) into(out *Placing) {
	if o.placed {
		out.Tools = append(out.Tools, model.LockFile{Path: o.at, Digest: digest.Prefixed(o.want)})
	}
	line, writes, whose := "", true, false
	switch {
	case o.unused != "" && o.there:
		line = "taken away: no part of this project uses " + o.unused
	case o.unused != "":
		line, writes = "gone, and no part of this project uses "+o.unused+", so the lock drops it", false
	case !o.placed && o.off != "" && o.there:
		line = "taken away: the release places none here, since nothing of " + o.off + " is on"
	case !o.placed && o.off != "":
		line, writes = "gone, and nothing of "+o.off+" is on, so the lock drops it", false
	case !o.placed && o.there:
		line = "taken away: the release places it no more"
	case !o.placed:
		line, writes = "gone, and the release places it no more, so the lock drops it", false
	case o.same() && o.locked == digest.Prefixed(o.want):
		return
	case o.same() && !bytes.Equal(o.have, o.want):
		line, writes = "already there with the same lines, so it is taken over", false
	case o.same():
		line, writes = "already there with the same bytes, so it is taken over", false
	case o.there:
		line, whose = "replaced by the release's, ", true
	case o.locked != "":
		line, whose = "gone, so it is written again, ", true
	default:
		line, whose = "placed, ", true
	}
	what := func(say func(string) string) string {
		if !whose {
			return line
		}
		return line + o.whose(say)
	}
	said := func(say func(string) string) string { return SaidBy("/", o.shown, say) + ": " + what(say) }
	out.Lines, out.Said = append(out.Lines, said(asHeld)), append(out.Said, said)
	if !writes {
		return
	}
	t := model.Target{Path: o.shown, Data: o.want, Delete: !o.placed}
	if o.there {
		t.Before = model.Digest(digest.Prefixed(o.have))
	}
	out.Targets = append(out.Targets, t)
	out.Changes = append(out.Changes, model.Change{Entity: "file:" + o.shown, Field: "content", After: what(asHeld)})
}

// whose names the tool the file is for, and the project's own file merged in.
func (o placeOne) whose(say func(string) string) string {
	if o.own == "" {
		return "for " + say(o.tool)
	}
	return "for " + say(o.tool) + ", with " + SaidBy("/", o.own, say) + " merged in"
}
