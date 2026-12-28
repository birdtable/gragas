package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// What a repository run reads: the tracked files from the work tree, the texts
// given by path, and the merge base.

// take is what the three checks need of one text, made while the text is
// held and kept after it is let go: nothing of a run keeps a text past its
// own turn, so a run holds one text at a time, under maxRead, and no total of
// the files needs a bound.
type take struct {
	Path string
	// Binary says the text holds a NUL byte, which the names check passes
	// over.
	Binary bool
	// Hits are the names findings of the text, none with no list.
	Hits []audit.Finding
	// Counted are the text's counted lines, none for a file the counts do
	// not read.
	Counted []audit.Counted
	// Switches is what a linter config of the text switches on and off, nil
	// for any other file.
	Switches *audit.Switches
	// Passed says the counts read the file for no secret scanner's ignore
	// comments, its first bytes being ones that scanner does not read.
	Passed bool
}

// takeOf is the take of one text, made while the caller still holds it.
func (a RepoAudit) takeOf(count func(audit.Doc) []audit.Counted, path, text string) take {
	t := take{Path: path, Binary: strings.IndexByte(text, 0) >= 0}
	if a.Names != nil {
		t.Hits, _ = audit.CheckNames(audit.NamesInput{Rules: audit.RepoRules(a.Rules), List: matcher{a.Names}, Files: []audit.Doc{{Path: path, Text: text}}})
	}
	if a.counted(path) {
		t.Counted = count(audit.Doc{Path: path, Text: text})
		t.Switches = audit.SwitchesOf(audit.Doc{Path: path, Text: text}, countings(a.Counting), a.TOML)
		t.Passed = audit.PassedOver(countings(a.Counting), path, text)
	}
	return t
}

// readTracked is the take of each tracked file that is not a link, read one
// at a time from the work tree; a file gone from the work tree, or one that
// is not a regular file, is left out and counted in unread (deleted counts
// the gone ones among them), and one past
// maxRead is named in skipped. A file that fails leaves the ones before it
// taken and the ones after it read. lost is each file that is there and was
// not read, with why; a file gone from the work tree is deleted, not lost.
func (a RepoAudit) readTracked(tracked []audit.Tracked) (takes []take, skipped []string, unread, deleted int, lost map[string]string) {
	lost = map[string]string{}
	count := audit.NewCounter(countings(a.Counting))
	for _, t := range tracked {
		if t.Link {
			continue
		}
		text, err := readCapped(a.Src, t.Path)
		switch {
		case errors.Is(err, errPastCap):
			skipped = append(skipped, t.Path)
			if !a.formsAlone(t.Path) {
				lost[t.Path] = pastCap()
			} else if streamed, err := a.countStream(t.Path); err != nil {
				lost[t.Path] = "could not be read"
			} else {
				takes = append(takes, streamed)
			}
		case err != nil:
			unread++
			if errors.Is(err, fs.ErrNotExist) {
				deleted++
			} else {
				lost[t.Path] = "could not be read"
			}
		default:
			takes = append(takes, a.takeOf(count, t.Path, text))
		}
	}
	return takes, skipped, unread, deleted, lost
}

// formsAlone says the counts read p for a tool's ignore comments and nothing
// else, which they do line by line, so no size keeps p from them.
func (a RepoAudit) formsAlone(p string) bool {
	return !strings.HasSuffix(p, ".go") && a.counted(p) && !a.ignoreFile(p) && !slices.ContainsFunc(a.Counting, func(c Counting) bool {
		return slices.Contains(c.Configs, path.Base(p))
	})
}

// countStream is the take of the ignore comments of the work-tree file p,
// however large.
func (a RepoAudit) countStream(p string) (t take, err error) {
	f, err := a.Src.Open(p)
	if err != nil {
		return take{}, fmt.Errorf("open %s: %w", p, err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	head := make([]byte, audit.PassedHead)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return take{}, fmt.Errorf("read %s: %w", p, err)
	}
	head = head[:n]
	t = take{Path: p, Passed: audit.PassedOver(countings(a.Counting), p, string(head))}
	if t.Counted, err = audit.CountForms(countings(a.Counting), p, io.MultiReader(bytes.NewReader(head), f)); err != nil {
		return take{}, fmt.Errorf("read %s: %w", p, err)
	}
	return t, nil
}

// pastCap is what a row says of a file past maxRead.
func pastCap() string { return "is larger than " + fmt.Sprint(maxRead>>20) + " MiB" }

// linkTexts is History's capability LinkTexts (port.History).
type linkTexts interface {
	LinkTexts(ctx context.Context, root model.Root, rev string) (map[string]string, error)
}

// readLinks is the take of each tracked link for the names check: the text
// the index holds for it, which names a path and is never followed. A link
// has no lines of its own, so nothing of it is counted.
func (a RepoAudit) readLinks(ctx context.Context, tracked []audit.Tracked) ([]take, error) {
	if a.Names == nil || !slices.ContainsFunc(tracked, func(t audit.Tracked) bool { return t.Link }) {
		return nil, nil
	}
	h, ok := a.History.(linkTexts)
	if !ok {
		return nil, errors.New("this build's history names no link's text")
	}
	texts, err := h.LinkTexts(ctx, a.Root, "")
	if err != nil {
		return nil, fmt.Errorf("read the links of the index: %w", err)
	}
	var takes []take
	for _, t := range tracked {
		if t.Link {
			text, ok := texts[t.Path]
			if !ok {
				return nil, fmt.Errorf("the index has no text for the link %s", t.Path)
			}
			hits, _ := audit.CheckNames(audit.NamesInput{Rules: audit.RepoRules(a.Rules), List: matcher{a.Names}, Files: []audit.Doc{{Path: t.Path, Text: text}}})
			takes = append(takes, take{Path: t.Path, Hits: hits})
		}
	}
	return takes, nil
}

// errPastCap says a file holds more than maxRead bytes, so none of it is kept.
var errPastCap = errors.New("the file is larger than the read cap")

// readCapped is the whole text of the regular file at name in src, read
// through its open handle and never past maxRead+1 bytes. The
// handle is statted, never the name: a folder, a FIFO or a device is refused
// before a read can block on it, as the adapter's ReadFile refuses them, and
// a size past the cap is errPastCap with nothing read. A file that grows
// after the stat is still read no further than one byte past the cap, and is
// errPastCap too, never kept in part.
func readCapped(src fs.FS, name string) (text string, err error) {
	f, err := src.Open(name)
	if err != nil {
		return "", fmt.Errorf("open %s: %w", name, err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("stat %s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", name)
	}
	if info.Size() > maxRead {
		return "", errPastCap
	}
	var b strings.Builder
	b.Grow(int(info.Size()))
	if _, err := io.Copy(&b, io.LimitReader(f, maxRead+1)); err != nil {
		return "", fmt.Errorf("read %s: %w", name, err)
	}
	if b.Len() > maxRead {
		return "", errPastCap
	}
	return b.String(), nil
}

// binaryCount is how many of the takes hold a NUL byte: the names check takes
// them for binary and reads none, so a run says how many it passed over.
func binaryCount(takes []take) int {
	n := 0
	for _, t := range takes {
		if t.Binary {
			n++
		}
	}
	return n
}

// readTexts is the take of each of Texts, read one at a time by ReadOwned. A path that is not
// absolute and clean, one another account owns or can write, one the port
// cannot read and one past maxRead is named in skipped, with the reason, and
// is no pass.
func (a RepoAudit) readTexts() (takes []take, skipped []string) {
	count := audit.NewCounter(countings(a.Counting))
	for i, p := range a.Texts {
		// A text is named by its place in Texts, never by its path: a path
		// outside the repository is the likeliest to hold a login.
		at := "given text " + fmt.Sprint(i+1)
		b, err := a.Owned.ReadOwned(p)
		switch {
		case errors.Is(err, port.ErrNotOwned):
			skipped = append(skipped, at+" was not read: it is not owned by this account, or another account can write it")
		case errors.Is(err, fs.ErrNotExist):
			skipped = append(skipped, at+" was not read: it is not there")
		case err != nil:
			skipped = append(skipped, at+" could not be read")
		case len(b) > maxRead:
			skipped = append(skipped, at+" is larger than "+fmt.Sprint(maxRead>>20)+" MiB and was not read")
		default:
			takes = append(takes, a.takeOf(count, at, string(b)))
		}
	}
	return takes, skipped
}

// mergeBase is the full name of the merge base of HEAD and the base revision.
func (a RepoAudit) mergeBase(ctx context.Context) (string, error) {
	rev := a.Base
	if rev == "" {
		rev = DefaultBase
	}
	b, err := a.History.Base(ctx, a.Root, rev, "HEAD")
	if err != nil {
		return "", fmt.Errorf("the merge base of %s and HEAD could not be found: %w", rev, err)
	}
	return b, nil
}
