package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// What the project check says of a scope that got narrower since the merge
// base: the pin's tags, and the parts and kinds of each package's manifest or
// pin.

// scopeBase is the tree of the merge base, as the comparison of scopes asks it.
type scopeBase struct {
	paths []string
	read  func(file string) ([]byte, error)
	// declared is the scope of the pin's tags there, with nothing implied.
	declared project.Scope
	// take are the lines of take of the pin there.
	take     []model.Take
	nested   project.Nested
	manifest string
	names    port.FileNames
	// manifests are the scopes read, or why one was not, by the path of the
	// manifest or the package's pin.
	manifests map[string]scopeRead
	// lifts are the lifts of the packages' pins there.
	lifts []model.Skip
}

type scopeRead struct {
	scope project.Scope
	err   error
}

// at is the scope of a folder at the merge base, by the nearest manifest, or
// package's pin with tags, there.
func (b scopeBase) at(l project.Loaded, dir string) (project.Scope, error) {
	for ; ; dir = path.Dir(dir) {
		if dir == "." {
			dir = ""
		}
		file := path.Join(dir, b.manifest)
		if b.manifest != "" && slices.Contains(b.paths, file) {
			got, ok := b.manifests[file]
			if !ok {
				var data []byte
				if data, got.err = b.read(file); got.err == nil {
					got.scope, got.err = project.NarrowedBy(l.PinPath, b.declared, file, data)
				}
				b.manifests[file] = got
			}
			return got.scope, got.err
		}
		if got, ok := b.pinned(l, dir); ok {
			return got.scope, got.err
		}
		if dir == l.Folder || dir == "" {
			return b.declared, nil
		}
	}
}

// pinned is the scope of the tags of the package's pin that dir had at the
// merge base, and whether it had such a pin, or one that was not read. A link
// is no package's pin, there as here.
func (b scopeBase) pinned(l project.Loaded, dir string) (scopeRead, bool) {
	file := l.PinIn(dir)
	if dir == l.Folder || !slices.Contains(b.paths, file) {
		return scopeRead{}, false
	}
	if got, ok := b.manifests[file]; ok {
		return got, true
	}
	var got scopeRead
	data, err := b.read(file)
	if errors.Is(err, port.ErrLinked) {
		return scopeRead{}, false
	}
	if got.err = err; err == nil {
		var tagged bool
		var pin model.Pin
		pin, tagged, got.err = project.TaggedPin(b.names, l, file, data)
		if got.err == nil && !tagged {
			return scopeRead{}, false
		}
		got.scope = b.declared.Packaged(file, pin)
	}
	b.manifests[file] = got
	return got, true
}

// has says whether the merge base has a file in dir.
func (b scopeBase) has(dir string) bool {
	return slices.ContainsFunc(b.paths, func(file string) bool { return within(dir, file) })
}

// scopeAtBase is the merge base's tree, and why it was not read. ok is false
// where there is none to compare with: no merge base, which the other
// comparisons say, or no pin in it.
func scopeAtBase(ctx context.Context, p port.Ports, s scopeNow, ask ProjectAsk, list NameList) (b scopeBase, why string, ok bool) {
	h, base, none := mergeBase(ctx, s.l, ask)
	if none != "" {
		return b, "", false
	}
	b = scopeBase{manifest: ask.Files.Manifest, names: p.FileNames, manifests: map[string]scopeRead{}}
	b.read = func(file string) ([]byte, error) {
		data, err := h.Blob(ctx, s.l.Root, base, file)
		if err != nil {
			return nil, fmt.Errorf("%s could not be read: %w", file, err)
		}
		return data, nil
	}
	data, err := b.read(s.l.PinPath)
	if errors.Is(err, fs.ErrNotExist) {
		return b, "", false
	}
	if err != nil {
		return b, baseUnread(s, list, s.l.PinPath, err), false
	}
	pin, err := project.ParsePin(p.FileNames, s.l.PinPath, data)
	if err != nil {
		return b, baseUnread(s, list, s.l.PinPath, err), false
	}
	b.declared = project.ScopeFrom(pin.Tags)
	entries, err := h.Files(ctx, s.l.Root, base)
	if err != nil {
		return b, "the files at the merge base could not be listed: " + s.show(err.Error()), false
	}
	for _, e := range entries {
		b.paths = append(b.paths, e.Path)
	}
	if b.nested, err = project.NestedAt(p.FileNames, s.l, b.paths, b.read); err != nil {
		return b, s.show(err.Error()), false
	}
	packages, err := project.PackagePinsAt(p.FileNames, s.l, b.nested, b.paths, b.read)
	if err != nil {
		return b, baseUnread(s, list, "a package's pin", err), false
	}
	then := project.Loaded{Pin: pin}.WithPackages(packages).Pin
	b.take = project.TakeOf(then, s.rules)
	b.lifts = slices.DeleteFunc(then.Skips, func(k model.Skip) bool { return !k.Lift })
	// a line there is read by the pairs there, which today's pin may not have
	for i := range b.take {
		b.take[i].Rule = pairedID(pin.Same, b.take[i].Rule)
	}
	for i := range b.lifts {
		b.lifts[i].Rule = pairedID(pin.Same, b.lifts[i].Rule)
	}
	return b, "", true
}

// baseUnread is why file was not read at the merge base.
func baseUnread(s scopeNow, list NameList, file string, err error) string {
	if errors.Is(err, port.ErrLinked) {
		return s.show(linkPath(err, file)) + " is a symbolic link at the merge base"
	}
	return "at the merge base, " + refusedAtBase(list, err)
}

// packages are the folders whose scope is compared, in path order: each that
// has a manifest or a pin with tags now or had one at the merge base, and is in no nested project
// on either side. A folder that is gone is none.
func (s scopeNow) packages(b scopeBase) []string {
	var out []string
	for _, u := range s.units {
		if u.scope.Manifest != "" {
			out = append(out, u.dir)
		}
	}
	// found in the base's own files, since a pin that went is in none of today's
	pinName := strings.TrimPrefix(s.l.PinPath, s.l.Folder+"/")
	for _, file := range b.paths {
		dir, ok := strings.CutSuffix("/"+file, "/"+b.manifest)
		ok = ok && b.manifest != ""
		if !ok {
			if dir, ok = strings.CutSuffix("/"+file, "/"+pinName); ok {
				_, ok = b.pinned(s.l, strings.TrimPrefix(dir, "/"))
			}
		}
		dir = strings.TrimPrefix(dir, "/")
		if ok && within(s.l.Folder, dir) && s.isPlace(dir) {
			out = append(out, dir)
		}
	}
	slices.Sort(out)
	return slices.DeleteFunc(slices.Compact(out), b.nested.Holds)
}

// isPlace says whether the folder dir holds a file of the project today and is
// in no project of its own.
func (s scopeNow) isPlace(dir string) bool {
	return !s.nested.Holds(dir) && slices.ContainsFunc(s.units, func(u unit) bool {
		return slices.ContainsFunc(u.files, func(f string) bool { return within(dir, f) })
	})
}

// scopeBaseChecks adds a finding for the pin, and one for each package, whose
// tags put fewer must rules in play than at the merge base, both on the release
// the pin names now, with no line of skip that answers for the tags. A package
// whose folder the merge base does not have takes its manifest, and a line says
// what that leaves out. A tag added since that lifts must rules is a line, said
// by lifted. A pin or a manifest that is there and was not
// read is a line, and so are files that could not be listed.
func scopeBaseChecks(ctx context.Context, p port.Ports, s scopeNow, ask ProjectAsk, list NameList, out model.ProjectCheck) model.ProjectCheck {
	const unread = "whether the project's tags or a package's parts got fewer since the merge base was not checked: "
	out = tagSkipChecks(s, out)
	b, why, ok := scopeAtBase(ctx, p, s, ask, list)
	if why != "" {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: unread + why})
	}
	if !ok {
		return out
	}
	was := b.declared.Under(s.l.Folder, b.take, s.l.Pin.Skips, s.day)
	b.declared = was
	pinPath := s.show(s.l.PinPath)
	if lost := project.LostSince(was, s.declared, s.l.Folder, s.answered(s.l.Folder), s.rules, s.imp); len(lost.Rules) > 0 {
		out.Findings = append(out.Findings, narrower(s, pinPath, pinPath, "", lost))
	}
	up := project.LiftedSince(was, s.declared, s.l.Folder, s.rules, s.imp)
	out.NotChecked = append(out.NotChecked, s.lifted(pinPath, up)...)
	still := slices.DeleteFunc(slices.Clone(s.rules), func(r model.Rule) bool {
		return slices.ContainsFunc(up, func(u project.Lifted) bool { return slices.Contains(u.Rules, r.ID) })
	})
	// a rule the pin lost is said once, there
	gone := project.LostSince(was, s.declared, s.l.Folder, nil, s.rules, s.imp).Rules
	rules := slices.DeleteFunc(slices.Clone(s.rules), func(r model.Rule) bool { return slices.Contains(gone, r.ID) })
	for _, dir := range s.packages(b) {
		then, err := b.at(s.l, dir)
		if err != nil {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: unread + baseUnread(s, list, path.Join(dir, b.manifest), err)})
			continue
		}
		then, now, name := then.Under(s.l.Folder, b.take, s.l.Pin.Skips, s.day), s.at(dir), s.show(path.Join(dir, "."))
		out.NotChecked = append(out.NotChecked, s.lifted(name, project.LiftedSince(then, now, dir, still, s.imp))...)
		lost := project.LostSince(then, now, dir, s.answered(dir), rules, s.imp)
		if len(lost.Rules) == 0 {
			continue
		}
		if !b.has(dir) {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: name + ": a package whose folder is new since the merge base: its " + narrows(now) + " leaves out " +
				s.tags(lost.Tags) + ", so " + model.Plural(len(lost.Rules), "must rule") + " of the project's are not in play there"})
			continue
		}
		file := now.Manifest
		if file == "" {
			file = s.l.PinPath
		}
		in := strings.TrimPrefix(strings.TrimPrefix(dir, s.l.Folder), "/")
		out.Findings = append(out.Findings, narrower(s, name, s.show(file), in, lost))
	}
	return takeDroppedChecks(s, b, pinPath, out)
}

// narrows is what a line calls the file that narrows the scope of a package.
func narrows(s project.Scope) string {
	if s.Pinned {
		return "pin"
	}
	return "manifest"
}
