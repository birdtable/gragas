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
// base: the pin's tags, and the parts and kinds of each package's manifest.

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
	// manifests are the scopes read, or why one was not, by its path.
	manifests map[string]scopeRead
}

type scopeRead struct {
	scope project.Scope
	err   error
}

// at is the scope of a folder at the merge base, by the nearest manifest there.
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
		if dir == l.Folder || dir == "" {
			return b.declared, nil
		}
	}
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
	b = scopeBase{manifest: ask.Files.Manifest, manifests: map[string]scopeRead{}}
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
	b.declared, b.take = project.ScopeFrom(pin.Tags), pin.Take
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
// has a manifest now or had one at the merge base, and is in no nested project
// on either side. A folder that is gone is none.
func (s scopeNow) packages(b scopeBase) []string {
	var out []string
	for _, u := range s.units {
		if u.scope.Manifest != "" {
			out = append(out, u.dir)
		}
	}
	for _, file := range b.paths {
		dir, ok := strings.CutSuffix("/"+file, "/"+b.manifest)
		dir = strings.TrimPrefix(dir, "/")
		if b.manifest == "" || !ok || !within(s.l.Folder, dir) || s.nested.Holds(dir) {
			continue
		}
		if slices.ContainsFunc(s.units, func(u unit) bool {
			return slices.ContainsFunc(u.files, func(f string) bool { return within(dir, f) })
		}) {
			out = append(out, dir)
		}
	}
	slices.Sort(out)
	return slices.DeleteFunc(slices.Compact(out), b.nested.Holds)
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
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: name + ": a package whose folder is new since the merge base: its manifest leaves out " +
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

// takeDroppedChecks adds a finding for each folder, or the whole project, in
// which the pin's lines of take no longer take must rules that the merge
// base's took there, with no line of skip that answers for them. A take with a
// reason of its own would answer for every later change of the list, so it has
// none.
func takeDroppedChecks(s scopeNow, b scopeBase, pinPath string, out model.ProjectCheck) model.ProjectCheck {
	were := project.ScopeFrom(nil).Under(s.l.Folder, b.take, s.l.Pin.Skips, s.day)
	now := project.ScopeFrom(nil).Under(s.l.Folder, s.l.Pin.Take, s.l.Pin.Skips, s.day)
	fits := []project.Scope{s.declared}
	for _, u := range s.units {
		fits = append(fits, u.scope)
	}
	for _, d := range project.DroppedSince(were, now, fits, s.rules) {
		where, in := "", ""
		if d.In != "" {
			where = " in " + s.show(d.In)
			in = `, "in": ["` + s.show(strings.TrimPrefix(strings.TrimPrefix(d.In, s.l.Folder), "/")) + `"]`
		}
		ids := make([]string, len(d.Rules))
		for i, id := range d.Rules {
			ids[i] = string(id)
		}
		out.Findings = append(out.Findings, gateFinding(model.GateTierContract, pinPath, pinPath, 0,
			pinPath+" no longer takes "+model.Plural(len(ids), "must rule")+where+" that it took at the merge base: "+strings.Join(ids, ", "),
			`take them again, or write a line for each in the skip of `+pinPath+`: {"rule": "`+ids[0]+`"`+in+`, "reason": "why it is no longer taken"}; one line of subject answers for its rules`))
	}
	return out
}

// lifted is a line for each tag that name, the pin or a package, took on since
// the merge base and that lifts must rules. It ends no run and asks for no line
// of skip: a kind that is true of the project lifts what is not meant for it.
func (s scopeNow) lifted(name string, up []project.Lifted) []model.NotChecked {
	var out []model.NotChecked
	for _, u := range up {
		were := " that were in play are"
		if len(u.Rules) == 1 {
			were = " that was in play is"
		}
		out = append(out, model.NotChecked{Msg: name + ": " + s.show(u.Tag) + " is new since the merge base, and " + model.Plural(len(u.Rules), "must rule") + were + " not with it"})
	}
	return out
}

// tags is a list of tags as a line says it.
func (s scopeNow) tags(tags []string) string {
	said := make([]string, len(tags))
	for i, t := range tags {
		said[i] = s.show(t)
	}
	return strings.Join(said, ", ")
}

// narrower is the finding of a scope that lost must rules, with both ways out:
// in is the package's folder as a line of skip names it, "" for the pin.
func narrower(s scopeNow, name, file, in string, lost project.Lost) model.GateFinding {
	tags, where := s.tags(lost.Tags), ""
	if in != "" {
		where = `, "in": ["` + s.show(in) + `"]`
	}
	return gateFinding(model.GateTierContract, name, file, 0,
		name+" no longer has "+tags+", which it had at the merge base, so "+model.Plural(len(lost.Rules), "must rule")+" went out of play",
		"put "+tags+" back, or write a line for each in the skip of "+s.show(s.l.PinPath)+`: {"tag": "`+s.show(lost.Tags[0])+`"`+where+`, "reason": "why it was taken out"}`)
}
