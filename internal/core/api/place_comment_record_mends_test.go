package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// commentUpgrade is a held upgrade of a project with files, all tracked.
func commentUpgrade(t *testing.T, files map[string]string) (upProject, *porttest.World) {
	t.Helper()
	u, w := heldUpgrade(t, ownThree, comparingBound)
	for p, text := range files {
		write(t, w, rootOf(t, w), p, text)
	}
	w.SeedRepo(rootOf(t, w), porttest.Repo{Index: files})
	ask := u.ask
	u.ask = func(a *coreapi.ProjectAsk) {
		ask(a)
		a.Readers.Rows = []coreapi.Reader{{Tool: "standin", Directive: "nolint"}}
	}
	return u, w
}

// TestAnUpgradeInAFolderLeavesOutACommentTheRecordCannotName: a tracked file
// beside the project's folder has its comments left out, and the record reads.
//
// Risk: one such row makes the whole record unreadable, and the recorded
// weaker lines are lost with it.
func TestAnUpgradeInAFolderLeavesOutACommentTheRecordCannotName(t *testing.T) {
	t.Parallel()
	u, w := heldUpgrade(t, ownThree, comparingBound)
	inSvc(t, w)
	root := rootOf(t, w)
	files := map[string]string{"svc/main.go": commented, "api/x.go": commented}
	for p, text := range files {
		write(t, w, root, p, text)
	}
	w.SeedRepo(root, porttest.Repo{Index: files})
	approvesShipped(w, u.release(t, "1.0.0"))
	ask := u.asked(w)
	ask.Readers.Rows = []coreapi.Reader{{Tool: "standin", Directive: "nolint"}}
	ch, refusal, err := coreapi.Upgrade(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "dry-run"},
		coreapi.UpgradeAsk{Start: upRepo + "/svc", PinFile: pinFile, Project: ask})
	if refusal != nil || err != nil {
		t.Fatalf("got %+v, %v; want a plan", refusal, err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("not applied: %+v", out)
	}
	have, _ := w.File(root, "svc/"+weakerFile)
	got, err := project.ParseWeakerRecord(weakerFile, []byte(have))
	if err != nil || len(got.Comments) != 1 || got.Comments[0].File != "main.go" || !slices.Contains(got.CommentTools, "standin") {
		t.Errorf("the record holds %q (%v), want the comment of main.go alone", have, err)
	}
}

// TestACommentTheRecordCannotHoldLeavesCommentsUnmarked: a line that is not
// UTF-8 or is too long stops the comments alone: the weaker lines are written
// and the plan says why. A tool marked already only loses what is gone.
//
// Risk: the whole record is not written, and the plan says nothing.
func TestACommentTheRecordCannotHoldLeavesCommentsUnmarked(t *testing.T) {
	t.Parallel()
	for name, line := range map[string]string{
		"not UTF-8": "package main //nolint:a // \xff\n",
		"too long":  "package main //nolint:a // " + strings.Repeat("x", 4096) + "\n",
	} {
		u, w := commentUpgrade(t, map[string]string{"main.go": line})
		sections := applyUpgrade(t, w, u)
		if have, _ := w.File(rootOf(t, w), weakerFile); !sameRows(have, recordedOff) {
			t.Errorf("%s: the record holds %q, want the weaker lines and no mark of comments", name, have)
		}
		if !slices.ContainsFunc(sections, func(s model.Section) bool { return s.Title == "Your comments that switch a rule off, not recorded" }) {
			t.Errorf("%s: the plan does not say why: %+v", name, sections)
		}
		u, w = commentUpgrade(t, map[string]string{"main.go": line})
		write(t, w, rootOf(t, w), weakerFile, commentMark+commentRow)
		sections = applyUpgrade(t, w, u)
		if have, _ := w.File(rootOf(t, w), weakerFile); !sameRows(have, commentMark+recordedOff) {
			t.Errorf("%s, marked: the record holds %q, want the gone comment dropped", name, have)
		}
		if slices.ContainsFunc(sections, func(s model.Section) bool { return s.Title == "Your comments that switch a rule off, not recorded" }) {
			t.Errorf("%s, marked: the plan says they are not recorded: %+v", name, sections)
		}
	}
}
