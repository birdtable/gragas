package coreapi

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// takeDroppedChecks adds a finding for each folder, or the whole project, in
// which the pin's lines of take no longer take must rules that the merge
// base's took there, with no line of skip that answers for them. A take with a
// reason of its own would answer for every later change of the list, so it has
// none.
func takeDroppedChecks(s scopeNow, b scopeBase, pinPath string, out model.ProjectCheck) model.ProjectCheck {
	// a skip of today answers a take that went; a lift that went is one that was
	skips := slices.DeleteFunc(slices.Clone(s.l.Pin.Skips), func(k model.Skip) bool { return k.Lift })
	were := project.ScopeFrom(nil).Under(s.l.Folder, b.take, append(skips, b.lifts...), s.day)
	now := project.ScopeFrom(nil).Under(s.l.Folder, project.TakeOf(s.l.Pin, s.rules), s.l.Pin.Skips, s.day)
	fits := []project.Scope{s.declared}
	for _, u := range s.units {
		fits = append(fits, u.scope)
	}
	for _, d := range project.DroppedSince(were, now, fits, s.rules) {
		// a folder that is gone, or is a project of its own now, has nothing a
		// line of this project could hold
		if d.In != "" && (!s.isPlace(d.In) || (project.Nested{Projects: s.nested.New}).Holds(d.In)) {
			continue
		}
		where, in := "", ""
		if d.In != "" {
			where = " in " + s.show(d.In)
			in = `, "in": ["` + s.show(strings.TrimPrefix(strings.TrimPrefix(d.In, s.l.Folder), "/")) + `"]`
		}
		ids := make([]string, len(d.Rules))
		for i, id := range d.Rules {
			ids[i] = string(id)
		}
		file, named := pinPath, strings.Join(ids, ", ")
		if d.File != "" {
			file = s.show(d.File)
		}
		msg := file + " no longer takes " + model.Plural(len(ids), "must rule") + where + " that it took at the merge base: " + named
		fix := `take them again, or write a line for each in the skip of ` + pinPath + `: {"rule": "` + ids[0] + `"` + in + `, "reason": "why it is no longer taken"}; one line of subject answers for its rules`
		if d.Lifted {
			msg = file + " no longer lifts the skip of " + model.Plural(len(ids), "must rule") + where + " that it lifted at the merge base: " + named
			given := ""
			if rel, below := strings.CutPrefix(d.In, path.Dir(path.Dir(d.File))+"/"); below {
				given = `, "in": ["` + s.show(rel) + `"]`
			}
			fix = `write the line in ` + file + ` again: {"rule": "` + ids[0] + `", "lift": true, "reason": "why the rule holds here"}; to give the lift up, write a skip there instead: {"rule": "` + ids[0] + `"` + given + `, "reason": "why it is left out here"}`
		}
		out.Findings = append(out.Findings, gateFinding(model.GateTierContract, file, file, 0, msg, fix))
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
