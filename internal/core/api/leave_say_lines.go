package coreapi

import (
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// linesSaid are the lines a person wrote for gragas, which gragas takes out of no
// file, and what is known of those it could not make.
func (r *leaveRun) linesSaid(say func(string) string) []string {
	var out []string
	if why := r.from.unsaid(); why != "" {
		out = append(out, "the lines this release asked for could not be read: "+whySaid(why, say))
		if !r.keep && slices.ContainsFunc(r.lock.Tools, func(f model.LockFile) bool { return project.Placed(f.Path) }) {
			out = append(out, "each line that names a file of "+presetsAt)
		}
	}
	lines := slices.DeleteFunc(slices.Clone(r.from.lines), func(l model.WiringLine) bool {
		return l.Kind == model.WiringEnv || r.loadsKept(l)
	})
	for _, l := range SaidWiring(say, model.ProjectWiring{Lines: lines}).Lines {
		label := string(l.Kind)
		if l.Tool != "" {
			label += " " + l.Tool
		}
		if l.Tier != "" {
			label += " " + l.Tier
		}
		where := ", in " + l.Where
		if l.Place.New && l.Place.File != "" {
			where = ", which init puts in " + l.Place.File + ": that file is not there, so look where you put the line"
		}
		if l.Kind == model.WiringCI && l.Tool == "" {
			where += ", with the steps before it that install gragas and fetch the release"
		}
		out = append(out, label+": "+saidText(l)+where)
	}
	out = append(out, r.jobsSaid(say)...)
	for _, l := range r.from.remove {
		out = append(out, shownParts("/", l.File, say)+":"+strconv.Itoa(l.Line)+": "+whySaid(l.Command, say))
	}
	if len(out) > 0 {
		out = append(out, "take out a line only where nothing else of the project needs it, and delete a file that then holds nothing of yours")
	}
	// the base ref is a value of a shell or of the CI's settings, in no file
	if slices.ContainsFunc(r.from.lines, func(l model.WiringLine) bool { return l.Kind == model.WiringEnv }) {
		out = append(out, "where you set "+BaseRefVar+", in a shell or in your CI's settings, unset it: it stands in no file gragas knows of")
	}
	return append(out, "lines of your own that you took out before gragas recorded any are in no list it keeps: the project's git history has them")
}

// jobsSaid names what runs gragas in CI and is no line init gives: its whole job,
// and a call of check without the flag.
func (r *leaveRun) jobsSaid(say func(string) string) []string {
	var out []string
	for _, j := range r.from.jobs {
		if at := shownParts("/", j.file, say); j.alone {
			out = append(out, "ci: the whole file "+at+", whose one job, gragas, runs gragas")
		} else {
			out = append(out, "ci: the whole job gragas in "+at)
		}
	}
	for _, l := range r.from.plain {
		out = append(out, "ci: gragas check, at "+shownParts("/", l.File, say)+":"+strconv.Itoa(l.Line))
	}
	return out
}

// loadsKept says whether l is what a file that stays, because it was asked to,
// still needs: a line that loads it, and each line of its linter but those that
// are for gragas's own run of it.
func (r *leaveRun) loadsKept(l model.WiringLine) bool {
	return slices.ContainsFunc(r.out.Kept, func(f project.LeaveFile) bool {
		if strings.Contains(l.Text, f.Path) {
			return true
		}
		if l.Tool == "" || project.PlacedTool(f.Path) != l.Tool {
			return false
		}
		return l.Kind != model.WiringInstall || installsBelow(l)
	})
}

// installsBelow says whether l is a line that installs its linter for the
// project's own runs: the other install lines are gragas's way to the program.
func installsBelow(l model.WiringLine) bool {
	return l.Kind == model.WiringInstall && l.Place.How == model.WiringAsCommand && !strings.Contains(l.Text, outsideFolder)
}

// installsKept names each install line whose linter has a file that stays.
func (r *leaveRun) installsKept(say func(string) string) []string {
	lines := slices.DeleteFunc(slices.Clone(r.from.lines), func(l model.WiringLine) bool { return !installsBelow(l) || !r.loadsKept(l) })
	var out []string
	for _, l := range SaidWiring(say, model.ProjectWiring{Lines: lines}).Lines {
		out = append(out, "keep installed what this line installed, as long as you use the files of "+l.Tool+" that stay: "+saidText(l))
	}
	return out
}
