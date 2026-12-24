package coreapi

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/pathglob"
)

// flagged is a hook or CI line that passes a tool a flag which names another
// ignore list, or, on line 0, such a file or a folder above it that was not
// read.
type flagged struct {
	tool, file string
	folder     bool
	audit.FlagLine
}

// flagged notes the lines of the hook files, the workflows and the task files
// that pass a tool such a flag, whether or not the merge base had them.
func (l *ignoreLines) flagged(ctx context.Context, a RepoAudit, tracked []audit.Tracked) {
	if l == nil || !slices.ContainsFunc(a.Counting, func(c Counting) bool { return len(c.IgnoreFlags) > 0 }) {
		return
	}
	places := slices.Concat(a.Hooks, a.TaskFiles)
	follow := a.linkFollower(ctx, tracked)
	l.ends = a.ProgramEnds
	read := map[string]bool{}
	for _, t := range tracked {
		own := t.Path
		if a.Folder != "" {
			own = strings.TrimPrefix(own, a.Folder+"/")
		}
		if t.Link && a.aboveAPlace(t.Path, own, places) {
			l.unreadPlace(a.Counting, t.Path, true)
		}
		if !slices.ContainsFunc(places, func(p string) bool { return matches(p, t.Path) || matches(p, own) }) {
			continue
		}
		file, ok := t.Path, true
		if t.Link {
			if to, followed := follow(t.Path); followed {
				file = to
			} else {
				ok = false
			}
		}
		if !read[file] {
			read[file] = true
			l.place(a, file, ok)
		}
	}
}

// place notes what the hook or CI file passes, or, where it is not to be read
// (ok false) or cannot be, that.
func (l *ignoreLines) place(a RepoAudit, file string, ok bool) {
	text, err := "", fs.ErrInvalid
	if ok {
		text, err = readCapped(a.Src, file)
	}
	if err != nil {
		l.unreadPlace(a.Counting, file, false)
		return
	}
	l.passes(a.Counting, file, text)
}

// aboveAPlace says whether link, own from the project's folder, is a folder
// above that folder or above what one of places names. A "**" names no folder.
func (a RepoAudit) aboveAPlace(link, own string, places []string) bool {
	if a.Folder == link || strings.HasPrefix(a.Folder, link+"/") {
		return true
	}
	return slices.ContainsFunc(places, func(p string) bool {
		steps := strings.Split(p, "/")
		for i := 1; i < len(steps) && steps[i-1] != "**"; i++ {
			above := strings.Join(steps[:i], "/")
			if matches(above, link) || matches(above, own) {
				return true
			}
		}
		return false
	})
}

// unreadPlace notes, of each tool that has such flags, a file or a folder
// that was not read.
func (l *ignoreLines) unreadPlace(counting []Counting, file string, folder bool) {
	for _, c := range counting {
		if len(c.IgnoreFlags) > 0 {
			l.flags = append(l.flags, flagged{tool: c.Tool, file: file, folder: folder})
		}
	}
}

// passes notes what the text of file passes each tool of counting.
func (l *ignoreLines) passes(counting []Counting, file, text string) {
	for _, c := range counting {
		if len(c.IgnoreFlags) == 0 {
			continue
		}
		found := audit.FlagLines(text, c.Tool, c.IgnoreFlags, l.ends)
		if ext := path.Ext(file); ext == ".yml" || ext == ".yaml" {
			found = append(found, foldedFlags(text, c, found, l.ends)...)
		}
		for _, f := range found {
			l.flags = append(l.flags, flagged{tool: c.Tool, file: file, FlagLine: f})
		}
	}
}

// foldedFlags is each flag that the YAML's own strings pass c's tool and no
// line of text does, as where a command is folded over lines. Its line is the
// first that holds the flag.
func foldedFlags(text string, c Counting, found []audit.FlagLine, ends []string) []audit.FlagLine {
	doc, err := ordered.ParseYAML([]byte(text))
	if err != nil {
		return nil
	}
	var out []audit.FlagLine
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case *ordered.Map:
			for _, k := range v.Keys() {
				walk(v.Val(k))
			}
		case []any:
			for _, e := range v {
				walk(e)
			}
		case string:
			for _, f := range audit.FlagLines(v, c.Tool, c.IgnoreFlags, ends) {
				has := func(o audit.FlagLine) bool { return o.Flag == f.Flag }
				if !slices.ContainsFunc(found, has) && !slices.ContainsFunc(out, has) {
					f.Line = 1 + strings.Count(text[:max(strings.Index(text, f.Flag), 0)], "\n")
					out = append(out, f)
				}
			}
		}
	}
	walk(doc)
	return out
}

// linkFollower answers, for a tracked link, the tracked file it points at.
// One step is taken: a target outside the repository, one that is not
// tracked, another link and a path through a link are none. So is every link
// where the history does not say what a link holds.
func (a RepoAudit) linkFollower(ctx context.Context, tracked []audit.Tracked) func(string) (string, bool) {
	links := map[string]bool{}
	for _, t := range tracked {
		links[t.Path] = t.Link
	}
	var texts map[string]string
	if h, ok := a.History.(linkTexts); ok && slices.ContainsFunc(tracked, func(t audit.Tracked) bool { return t.Link }) {
		// an error leaves every link unread, which is a finding
		if got, err := h.LinkTexts(ctx, a.Root, ""); err == nil {
			texts = got
		}
	}
	return func(link string) (string, bool) {
		text := texts[link]
		if text == "" || strings.HasPrefix(text, "/") || strings.Contains(text, `\`) {
			return "", false
		}
		to := path.Dir(link)
		steps := strings.Split(text, "/")
		for i, step := range steps {
			to = path.Join(to, step)
			if links[to] && i < len(steps)-1 {
				return "", false
			}
		}
		isLink, known := links[to]
		return to, known && !isLink
	}
}

func matches(pattern, name string) bool {
	ok, err := pathglob.Matches(pattern, name)
	return ok && err == nil
}

// judgeFlag is what such a line leaves out: what it names is not read, so it
// wants, of each must rule the tool holds, a waiver at exactly the path of the
// file. What was not read is cleared by no waiver.
func (s suppressions) judgeFlag(f flagged) []silenced {
	out := s.leftOut(f.tool, "", false, s.book())
	for i := range out {
		out[i].cleared = f.Line > 0 && project.WaivedAt(s.waivers, out[i].rule.ID, s.within(f.file), s.today)
	}
	return out
}

// flagChecks makes each such line a finding, and a hook or CI file or folder
// that was not read one too.
func flagChecks(s suppressions, lines *ignoreLines, out model.ProjectCheck) model.ProjectCheck {
	if lines == nil {
		return out
	}
	for _, f := range lines.flags {
		for _, x := range s.judgeFlag(f) {
			if x.cleared {
				continue
			}
			file, id := s.say(f.file), string(x.rule.ID)
			said, way := s.flagSaid(f, id)
			g := ruleFinding(id, gateFinding(model.GateCounts, fmt.Sprintf("%s:%d", file, f.Line), file, f.Line,
				id+" ("+x.tool+"): "+said, way))
			g.Advisory = !isMust(x.rule)
			out.Findings = append(out.Findings, g)
		}
	}
	return out
}

// flagSaid is what the finding of f for the rule id says, and what is done.
func (s suppressions) flagSaid(f flagged, id string) (said, way string) {
	switch {
	case f.folder:
		return "a folder above a hook or CI file is a link, which no waiver clears", "put the folder itself there"
	case f.Line == 0:
		return "a hook or CI file is a link that is not followed or cannot be read, which no waiver clears",
			"put a plain file that can be read in its place"
	}
	said = "a line passes " + f.Flag + ", which reads another ignore list, with no open waiver at exactly this file"
	over := s.within(f.file)
	if over == "" {
		return said, "take the flag out: the file lies outside the project's folder, so no waiver names it"
	}
	return said, "take the flag out, or record why it stays with " + s.record(id, over)
}
