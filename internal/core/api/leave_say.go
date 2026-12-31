package coreapi

// What a leaving says: each file that goes and why each other one stays, what
// is lost with the records, and what is left for a person to do by hand.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// leaveFilesTitle is the section that names each file that is written or taken:
// a plan with it gets no list of files of its own.
const leaveFilesTitle = "what is written where"

// sections are the plan, its names as say lets them be said.
func (r *leaveRun) sections(say func(string) string) []model.Section {
	var out []model.Section
	for _, s := range []model.Section{
		{Title: leaveFilesTitle, Lines: r.goesSaid(say)},
		{Title: "what stays", Lines: r.staysSaid(say)},
		{Title: "what goes with the pin and the records", Lines: r.lostSaid(say)},
		{Title: "what is no longer checked", Lines: r.uncheckedSaid(say)},
		{Title: "lines to take out by hand", Lines: r.linesSaid(say)},
		{Title: "folders left empty", Lines: r.emptiedLines(say)},
		{Title: "other projects here", Lines: r.nestedSaid(say)},
		{Title: "what is left alone", Lines: []string{"the releases kept on this machine, your own settings and the plugins you approved: other projects may use them"}},
	} {
		if len(s.Lines) > 0 {
			out = append(out, s)
		}
	}
	return out
}

// whySaid is a reason, which may quote a file and what it holds, as say lets it
// be said.
func whySaid(why string, say func(string) string) string {
	return plugin.Shown(saidSentence(why, say))
}

func (r *leaveRun) goesSaid(say func(string) string) []string {
	whys := map[string]string{}
	for _, f := range r.out.Goes {
		whys[f.Path] = f.Why
	}
	var out []string
	for _, t := range r.out.Targets {
		at := shownParts("/", t.Path, say)
		switch why := whys[t.Path]; {
		case !t.Delete:
			out = append(out, "write "+at+" without gragas's line at its top")
		case why != "":
			out = append(out, "remove "+at+", "+whySaid(why, say))
		default:
			out = append(out, "remove "+at)
		}
	}
	return append(out, r.goneSaid(say)...)
}

// goneSaid names each file the lock lists that was not there.
func (r *leaveRun) goneSaid(say func(string) string) []string {
	var out []string
	for _, at := range r.out.Gone {
		out = append(out, shownParts("/", at, say)+" is in the lock's list and is gone already")
	}
	return out
}

// doubtsSaid is what a run says of its files once it is done: each one it took on
// the lock's word alone, and each that was gone. The others are gragas's for sure.
func (r *leaveRun) doubtsSaid(say func(string) string) []string {
	var out []string
	for _, f := range r.out.Goes {
		if f.Why != "" {
			out = append(out, "removed "+shownParts("/", f.Path, say)+", "+whySaid(f.Why, say))
		}
	}
	return append(out, r.goneSaid(say)...)
}

func (r *leaveRun) staysSaid(say func(string) string) []string {
	var out []string
	for _, f := range slices.Concat(r.out.Kept, r.out.Stays) {
		out = append(out, shownParts("/", f.Path, say)+" "+whySaid(f.Why, say))
		if r.loadsRulebook(f.Path) {
			out = append(out, shownParts("/", f.Path, say)+" loads a checker of the rulebook from "+r.packageSaid(say)+": keep that package installed as long as you use the file")
		}
	}
	if len(r.out.Stays) > 0 {
		out = append(out, "each file that stays is yours to keep or delete")
	}
	return out
}

// loadsRulebook says whether the file at p, which stays, imports checker code of
// the rulebook, which stands in its installed package and in nothing leaving
// touches. The quote before the name keeps a longer name from being taken for it.
func (r *leaveRun) loadsRulebook(p string) bool {
	from := r.lock.Release + "/" + model.CheckersDir + "/"
	text := string(r.ask.Read[p].Data)
	return project.PlacedEntry(p) && (strings.Contains(text, `"`+from) || strings.Contains(text, `'`+from))
}

// packageSaid is the installed package of the rulebook: its place where the lock
// names one, and its name where not.
func (r *leaveRun) packageSaid(say func(string) string) string {
	if r.lock.Package != "" {
		return "the installed package " + shownParts("/", r.lock.Package, say)
	}
	return "the installed package of " + shownBy(say)(r.lock.Release)
}

// lostSaid is what the pin and the records say that no other file does.
func (r *leaveRun) lostSaid(say func(string) string) []string {
	var out []string
	for _, s := range r.pin.Skips {
		out = append(out, "the skip of "+skipSaid(s, say))
	}
	for _, l := range r.pin.Levels {
		out = append(out, "the level "+string(l.Is)+" of "+shownBy(say)(l.For)+pinnedIn(l.In, say)+untilSaid(l.Until)+reasonSaid(l.Reason, say))
	}
	for _, f := range r.out.Goes {
		switch f.Path {
		case weakerRecordPath:
			out = append(out, f.Path+", the record of old findings, with "+count(r.lines[f.Path], "line"))
		case format.ProjectHistoryFile:
			out = append(out, f.Path+", the history of the project's changes, with "+count(r.lines[f.Path], "line"))
		}
	}
	for _, at := range r.lost {
		out = append(out, at+" is gone for good: git has no copy of it as it is now, so commit it first to keep one")
	}
	return out
}

// skipSaid is what s leaves out, where, for how long and why.
func skipSaid(s model.Skip, say func(string) string) string {
	what := "the rule " + shownBy(say)(s.Rule)
	switch {
	case s.Tag != "":
		what = "the tag " + shownBy(say)(s.Tag)
	case s.Rule == "":
		what = "the subject " + shownBy(say)(s.Subject)
	}
	return what + pinnedIn(s.In, say) + untilSaid(s.Until) + reasonSaid(s.Reason, say)
}

// pinnedIn says which folders a line of the pin is for, "" for the whole project.
func pinnedIn(in []string, say func(string) string) string {
	if len(in) == 0 {
		return ""
	}
	folders := make([]string, len(in))
	for i, dir := range in {
		folders[i] = shownParts("/", dir, say)
	}
	return " in " + strings.Join(folders, ", ")
}

func untilSaid(day string) string {
	if day == "" {
		return ""
	}
	return " until " + plugin.Shown(day)
}

func reasonSaid(reason string, say func(string) string) string {
	if reason == "" {
		return ", with no reason"
	}
	return ": " + whySaid(reason, say)
}

func (r *leaveRun) uncheckedSaid(say func(string) string) []string {
	var out []string
	if r.from.unread != "" {
		out = append(out, "which rules held here could not be read: "+whySaid(r.from.unread, say))
	} else {
		out = append(out, count(len(r.from.rules), "rule")+" held here")
		shown := r.from.rules[:min(len(r.from.rules), maxShownRows)]
		for _, id := range shown {
			out = append(out, shownBy(say)(id))
		}
		if more := len(r.from.rules) - len(shown); more > 0 {
			out = append(out, "and "+strconv.Itoa(more)+" more")
		}
	}
	if r.findings > 0 {
		out = append(out, count(r.findings, "old finding")+" the record held back: a linter that still runs these rules reports them again")
	}
	return out
}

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
	lines := slices.DeleteFunc(slices.Clone(r.from.lines), r.loadsKept)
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
	return append(out, "lines of your own that made way for gragas are in no list it keeps: the project's git history has them")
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

// loadsKept says whether l loads a file that stays because it was asked to.
func (r *leaveRun) loadsKept(l model.WiringLine) bool {
	return slices.ContainsFunc(r.out.Kept, func(f project.LeaveFile) bool {
		if strings.Contains(l.Text, f.Path) {
			return true
		}
		return project.PlacedTool(f.Path) == l.Tool && l.Tool != "" && (l.Kind == model.WiringImport || l.Kind == model.WiringSetting)
	})
}

func (r *leaveRun) emptiedLines(say func(string) string) []string {
	if said := emptiedSaid(r.out.Emptied, say); said != "" {
		return []string{said}
	}
	return nil
}

// emptiedSaid names each folder that holds nothing after the run, "" for none:
// gragas removes no folder.
func emptiedSaid(dirs []string, say func(string) string) string {
	if len(dirs) == 0 {
		return ""
	}
	names := make([]string, len(dirs))
	for i, dir := range dirs {
		names[i] = shownParts("/", dir, say) + "/"
	}
	return "nothing is left in " + strings.Join(names, ", ") + ": delete what you do not want to keep of these by hand"
}

func (r *leaveRun) nestedSaid(say func(string) string) []string {
	var out []string
	for _, dir := range r.nested {
		out = append(out, shownParts("/", dir, say)+" is a project of its own and stays as it is: type "+leaveLine+" there to take it out")
	}
	if r.unlooked != "" {
		out = append(out, "whether there are others is not known: "+whySaid(r.unlooked, say))
	}
	return out
}

// leaveNotes are the sections as a run that showed no plan says them after its
// files: what only the release or a record could say is gone by then. Of the
// files it says doubts alone, as they may be shown.
func leaveNotes(doubts []string, sections []model.Section) []string {
	var out []string
	add := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		out = append(out, title+":")
		for _, line := range lines {
			out = append(out, "  "+line)
		}
	}
	add(leaveFilesTitle, doubts)
	for _, s := range sections {
		if s.Title != leaveFilesTitle {
			add(s.Title, s.Shown.Lines)
		}
	}
	return out
}
