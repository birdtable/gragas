package coreapi

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
	"github.com/birdtable/gragas/internal/port"
)

// What the project check asks of the merge base about the check itself: that
// there is one, and whether a CI file held the CI line there (S40).

// baseFix is what to do where mergeBase answered why for the base ref ref. With
// none named, name one, since fetching never clears that; with a named one this
// clone does not have, fetch it or name one it has; with one that has no merge
// base here, fetch the history; else the history was not read.
func baseFix(ref, why string) string {
	switch {
	case strings.HasPrefix(why, noSuchRef):
		return "fetch it (fetch-depth: 0 in actions/checkout, or git fetch), or name a ref this clone has in " +
			BaseRefVar + " on the check step or in " + BaseRefKey + " in the settings file"
	case strings.HasPrefix(why, "no merge base of "):
		return "fetch the whole history (fetch-depth: 0 in actions/checkout, or git fetch --unshallow)"
	case ref == "":
		return "name the branch this one merges into, such as origin/main, in " + BaseRefVar + " on the check step or in " +
			BaseRefKey + " in the settings file, with fetch-depth: 0 in actions/checkout beside it"
	default:
		return "run check in a git checkout of the project, whose history git can read"
	}
}

// baseFound says that nothing could be compared with the merge base, where
// none is found: a finding in CI, and a row on a person's machine, which is
// printed and ends nothing, where no other row says it of the project's tags. A
// row on one other comparison that was not made does not stand for it.
func baseFound(ctx context.Context, l project.Loaded, ask ProjectAsk, mask func(string) string, out model.ProjectCheck) model.ProjectCheck {
	if ask.OpenHistory == nil && !ask.CI {
		return out
	}
	h, base, why := mergeBase(ctx, l, ask)
	if why == "" {
		if head, err := h.Base(ctx, l.Root, "HEAD", "HEAD"); err == nil && head == base {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the merge base is HEAD: nothing was compared with it"})
		}
		return out
	}
	fix := baseFix(ask.BaseRef, why)
	if ask.OpenHistory != nil && ask.BaseRef == "" {
		// the fix names where to set one, so the reason does not say it twice
		why = "no base ref is named"
	}
	msg := "what judged a must rule at the merge base was not compared: " + mask(why)
	if !ask.CI {
		if slices.ContainsFunc(out.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, tagsUnbased) }) {
			return out
		}
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: msg + "; " + fix})
		return out
	}
	out.Findings = append(out.Findings, gateFinding(model.GateNotJudged, "the merge base", "", 0, msg, fix))
	return out
}

// lineAtBase says whether a workflow of places ran want at the merge base. With
// no merge base it says no, which baseFound says for itself.
func lineAtBase(ctx context.Context, l project.Loaded, ask ProjectAsk, places []string, want string) (bool, error) {
	h, base, why := mergeBase(ctx, l, ask)
	if why != "" {
		return false, nil
	}
	held, err := heldAt(ctx, h, l, base, places)
	if err != nil || len(held) == 0 {
		return false, err
	}
	texts, err := h.Blobs(ctx, l.Root, base, held)
	if err != nil {
		return false, fmt.Errorf("read the CI files at the merge base: %w", err)
	}
	for i, text := range texts {
		if isWorkflow(held[i]) && ask.Readers.Words.read.ReadCIRun(held[i], text, want, l.Folder).Held {
			return true, nil
		}
	}
	return false, nil
}

// heldAt are the files of the tree at rev, "" being the index, that places
// name under the repository's root or the project's folder. A link is none.
func heldAt(ctx context.Context, h port.History, l project.Loaded, rev string, places []string) ([]string, error) {
	entries, err := h.Files(ctx, l.Root, rev)
	if err != nil {
		return nil, fmt.Errorf("list the CI files git holds: %w", err)
	}
	var out []string
	for _, e := range entries {
		if e.Link || e.Submodule {
			continue
		}
		ok, err := placed(l.Folder, places, e.Path)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, e.Path)
		}
	}
	return out, nil
}

// placed says whether a place names file, as wiredFiles reads a place.
func placed(folder string, places []string, file string) (bool, error) {
	for _, root := range []string{".", folder} {
		for _, place := range places {
			at := path.Join(root, place)
			if path.Dir(at) != path.Dir(file) {
				continue
			}
			ok, err := pathglob.Matches(path.Base(at), path.Base(file))
			if err != nil {
				return false, fmt.Errorf("the pattern %s: %w", path.Base(at), err)
			}
			if ok {
				return true, nil
			}
		}
	}
	return false, nil
}
