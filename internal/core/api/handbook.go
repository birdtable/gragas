package coreapi

// handbook reads the chapters the program carries (docs/spec.md, domain 6).

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/publish"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const handbookDir = "handbook"

// Handbook lists the chapters, in the order of their names, or with a name
// gives that one with its text. A name no chapter has ends with the chapters
// there are and ok false.
func Handbook(assets port.Assets, name string) (got model.Handbook, ok bool, err error) {
	got = model.Handbook{Schema: model.HandbookSchema, Contract: model.ContractVersion, Chapters: []model.HandbookChapter{}}
	files, err := assets.List(handbookDir)
	if err != nil {
		return got, false, fmt.Errorf("list the handbook: %w", err)
	}
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, strings.TrimSuffix(path.Base(f), ".md"))
	}
	asked := slices.Index(names, name)
	for i, f := range files {
		if asked >= 0 && i != asked {
			continue
		}
		data, rerr := assets.Read(f)
		if rerr != nil {
			return got, false, fmt.Errorf("read the handbook: %w", rerr)
		}
		text := chapterText(string(data), names)
		c := model.HandbookChapter{Name: names[i], Title: chapterTitle(text)}
		if asked >= 0 {
			c.Text = text
		}
		got.Chapters = append(got.Chapters, c)
	}
	return got, name == "" || asked >= 0, nil
}

// chapterPages are the chapters as the docs export writes them beside the
// rulebook's pages: under handbook/, a link to another chapter kept, one to a
// file the export does not have left as its words. They are gragas's text, so
// no rule and no source of the rulebook is listed with them.
func chapterPages(assets port.Assets) ([]model.DocsPage, error) {
	files, err := assets.List(handbookDir)
	if err != nil {
		return nil, fmt.Errorf("list the handbook: %w", err)
	}
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, strings.TrimSuffix(path.Base(f), ".md"))
	}
	pages := make([]model.DocsPage, 0, len(files))
	for i, f := range files {
		data, rerr := assets.Read(f)
		if rerr != nil {
			return nil, fmt.Errorf("read the handbook: %w", rerr)
		}
		text := publish.Linked(chapterFilled(string(data)), func(words, to string) string {
			chapter, found := strings.CutSuffix(to, ".md")
			if (found && slices.Contains(names, chapter)) || strings.HasPrefix(to, "https://") {
				return "[" + words + "](" + to + ")"
			}
			return words
		}) + "\n"
		pages = append(pages, model.DocsPage{
			Path: path.Join(handbookDir, names[i]+".md"), Title: chapterTitle(text), Data: []byte(text), Source: []byte(text),
			Rendering: model.Rendering{Path: path.Join(handbookDir, names[i]+".md"), Language: "en",
				Rules: []model.RenderingRule{}, Omitted: []string{}, Attribution: []model.Attribution{}},
		})
	}
	return pages, nil
}

// chapterFilled is a chapter without its front matter, its counts filled in.
func chapterFilled(source string) string {
	text := publish.Unfronted(source)
	return strings.TrimSpace(strings.NewReplacer(
		"{{closing-words}}", strconv.Itoa(len(model.Words())),
		"{{standings}}", strconv.Itoa(len(model.Standings())),
		"{{trial-days}}", strconv.Itoa(release.TrialDays),
		"{{inline-data-limit}}", fmt.Sprintf("%d MiB", model.InlineDataLimit>>20),
	).Replace(text))
}

// chapterText is a chapter as a terminal shows it: with each link as its
// words, then where to read it when that is a chapter or an address on the web.
func chapterText(source string, names []string) string {
	return publish.Linked(chapterFilled(source), func(words, to string) string {
		if chapter, found := strings.CutSuffix(to, ".md"); found && slices.Contains(names, chapter) {
			return words + " (gragas handbook " + chapter + ")"
		}
		if strings.HasPrefix(to, "https://") {
			return words + " (" + to + ")"
		}
		return words
	})
}

// chapterTitle is the chapter's first heading.
func chapterTitle(text string) string {
	for l := range strings.SplitSeq(text, "\n") {
		if title, ok := strings.CutPrefix(l, "# "); ok {
			return title
		}
	}
	return ""
}
