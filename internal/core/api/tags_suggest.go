package coreapi

// The tags a project's files show and its pin does not hold, which bare tags
// suggests. It writes nothing.

import (
	"context"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// SuggestTags is the answer of bare tags for the project at start. A tag is
// looked for in each unit's own files, by the finder init and check use, and a
// project of its own below the pin is left out and named.
func SuggestTags(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (model.TagSuggestions, error) {
	var none model.TagSuggestions
	out := model.TagSuggestions{Units: []model.UnitTags{}, Unseen: []model.UnseenTag{}, Unread: []model.UnreadFile{}, LeftOut: []string{}}
	l, err := loadAtLock(ctx, p, start, pinFile, ask)
	if err != nil {
		return none, err
	}
	rep, _, err := projectBook(ctx, p, l, ask)
	if err != nil {
		return none, err
	}
	say := maskedShown(rep.names)
	out.Signs = len(rep.Book.Signs)
	if len(rep.Book.Signs) == 0 {
		out.Note = "the rulebook gives no way to see a tag in a project, so none is suggested"
		return out, nil
	}
	tracked := trackedFiles(ctx, l.Root, ask.OpenHistory)
	if !tracked.Known {
		out.Note = "the tracked files could not be listed, so no tag is suggested"
		out.Unread = append(out.Unread, model.UnreadFile{Path: ".", Why: out.Note})
		return out, nil
	}
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		return none, fmt.Errorf("open the project to read: %w", err)
	}
	units, _, nested, err := projectUnits(ctx, p, fs.FS(repo), l, ask, project.ImplicationsOf(rep.Book.Vocabulary))
	if err != nil {
		return none, err
	}
	s := &suggesting{p: p, l: l, ask: ask, book: rep.Book, say: say, begins: map[string]int{}, out: out}
	if err := s.look(ctx, units, nested.Projects, tracked); err != nil {
		return none, err
	}
	s.unseen()
	for _, dir := range nested.Projects {
		s.out.LeftOut = append(s.out.LeftOut, s.shown(dir))
	}
	return s.out, nil
}

// suggesting gathers what bare tags says of one project.
type suggesting struct {
	p    port.Ports
	l    project.Loaded
	ask  ProjectAsk
	book model.Book
	say  func(string) string
	// begins is how many rules each tag would start, once counted.
	begins map[string]int
	// shows are the tags some unit's files show.
	shows []string
	out   model.TagSuggestions
}

func (s *suggesting) shown(text string) string { return saidBy("/", model.Shown(text), s.say) }

// held are the tags the pin holds, with those they imply.
func (s *suggesting) held(tags []string) []string {
	scope := project.DeclaredScope(s.book, tags)
	return append(model.DeclaredTags(scope.Parts, scope.Kinds), scope.Tags...)
}

func (s *suggesting) look(ctx context.Context, units []unit, nested []string, tracked audit.TrackedFiles) error {
	held := s.held(s.l.Pin.Tags)
	files := make([][]string, len(units))
	for _, f := range tracked.Paths {
		if i := unitOf(units, f); i >= 0 && !slices.ContainsFunc(nested, func(d string) bool { return inFolder(f, d) }) {
			files[i] = append(files[i], f)
		}
	}
	for i, u := range units {
		seen, _, unread := seenTags(s.l.Root, s.l.Folder, s.p.Dependencies, s.book.Signs, audit.TrackedFiles{Known: true, Paths: files[i]}, s.say)
		s.out.Unread = append(s.out.Unread, unread...)
		var rows []model.SuggestedTag
		for _, t := range seen {
			tag := model.TagName(t.Dimension, t.Tag)
			s.shows = append(s.shows, tag)
			if slices.Contains(held, tag) {
				continue
			}
			row, err := s.row(ctx, tag, t)
			if err != nil {
				return err
			}
			rows = append(rows, row)
		}
		if len(rows) == 0 {
			continue
		}
		dir := "."
		if u.dir != "" {
			dir = s.shown(u.dir)
		}
		s.out.Units = append(s.out.Units, model.UnitTags{Dir: dir, Suggested: rows})
	}
	return nil
}

// row is one suggested tag: where it is seen, what it would start, and the
// line that adds it.
func (s *suggesting) row(ctx context.Context, tag string, seen project.SeenTag) (model.SuggestedTag, error) {
	n, err := s.wouldBegin(ctx, tag)
	if err != nil {
		return model.SuggestedTag{}, err
	}
	row := model.SuggestedTag{Tag: s.say(tag), File: s.shown(seen.File), More: seen.More, Rules: n, Add: tagsLine(s.ask.Line, s.say, "add", tag, "--apply")}
	if seen.Dependency != "" {
		row.Dependency = s.shown(seen.Dependency)
	}
	return row, nil
}

// wouldBegin counts the rules that would begin to apply with tag in the pin, as
// tags add counts them.
func (s *suggesting) wouldBegin(ctx context.Context, tag string) (int, error) {
	if n, ok := s.begins[tag]; ok {
		return n, nil
	}
	before, err := rulesInForce(ctx, s.p, s.l, s.ask, s.book)
	if err != nil {
		return 0, err
	}
	changed := s.l
	changed.Pin.Tags = append(slices.Clone(s.l.Pin.Tags), tag)
	after, err := rulesInForce(ctx, s.p, changed, s.ask, s.book)
	if err != nil {
		return 0, err
	}
	n := len(slices.DeleteFunc(after, func(id string) bool { return slices.Contains(before, id) }))
	s.begins[tag] = n
	return n, nil
}

// unseen names each tag of the pin that has a sign and that nothing shows, once
// everything was read. A part of the base layer is never named, nor is a tag
// that another tag of the pin, or one the files show, implies.
func (s *suggesting) unseen() {
	if len(s.out.Unread) > 0 {
		return
	}
	imp := project.ImplicationsOf(s.book.Vocabulary)
	for _, tag := range s.l.Pin.Tags {
		if !slices.ContainsFunc(s.book.Signs, func(g model.Sign) bool { return model.TagName(g.Dimension, g.Tag) == tag }) ||
			slices.Contains(s.shows, tag) || basePart(s.book.Structure, tag) {
			continue
		}
		implies := func(other string) bool { return other != tag && slices.Contains(imp[other], tag) }
		if slices.ContainsFunc(s.l.Pin.Tags, implies) || slices.ContainsFunc(s.shows, implies) {
			continue
		}
		s.out.Unseen = append(s.out.Unseen, model.UnseenTag{Tag: s.say(tag), Remove: tagsLine(s.ask.Line, s.say, "remove", tag)})
	}
}

// basePart says tag is a part of the base layer.
func basePart(st model.Structure, tag string) bool {
	for _, layer := range st.Layers {
		if layer.Slug != project.BaseLayer {
			continue
		}
		for _, p := range layer.Parts {
			if model.TagName(model.PartDimension, p.Slug) == tag {
				return true
			}
		}
	}
	return false
}

// TagsDocument is the document bare tags answers with under --json.
func TagsDocument(found model.TagSuggestions) ([]byte, error) {
	doc, err := contract.EncodeTags(found)
	if err != nil {
		return nil, fmt.Errorf("write the answer: %w", err)
	}
	return doc, nil
}
