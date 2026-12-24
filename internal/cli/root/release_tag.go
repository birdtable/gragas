package root

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// tagReport is release tag's answer under --json.
type tagReport struct {
	Tag         string `json:"tag"`
	Folder      string `json:"folder"`
	Fingerprint string `json:"fingerprint"`
	Names       string `json:"names"`
}

// ReleaseTag stores the release folder in the working folder's repository as
// one commit and the annotated tag v<version>. The dry run reads the folder,
// sums it, and ends declined on the apply line, with every refusal the apply
// would meet found already: a folder that is not a release, a tag of that
// name already there, no identity to tag as. --apply makes the commit and
// the tag and nothing else. The words live in internal/cli/cmd/release.
func (k kitSession) ReleaseTag(ctx context.Context, cmd kit.Cmd, folder string) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the release tag command was run with %T, not a cobra command", cmd)
	}
	root, ok := s.folder()
	if !ok {
		return exit.Failed
	}
	s.applied = applyGiven(c)
	world, code, ok := s.tagWorld()
	if !ok {
		return code
	}
	plan, err := coreapi.PlanReleaseTag(ctx, world, coreapi.TagAsk{Root: root, Folder: folder, Say: s.releases(false, "").Say, NamesFile: s.p.Config.NamesFile})
	if err != nil {
		return s.tagFailed(err)
	}
	said, err := coreapi.MaskTag(world.Owned, s.p.Config.NamesFile, plan)
	if err != nil {
		s.applied = false // the flag alone set it
		return s.proveNotReady(err)
	}
	s.data = tagReport{Tag: said.Tag, Folder: said.Named, Fingerprint: said.Fingerprint, Names: said.Names}
	blocks := tagBlocks(plan)
	if !s.applied {
		s.change("make", "the tag "+plan.Tag+" and its commit")
		return s.reported(ending{word: model.Declined, what: "nothing was changed", next: s.tagApplyLine(c, folder)},
			append(blocks, model.DryRunFooter{Flag: applyFlag})...)
	}
	made, err := coreapi.TagRelease(ctx, world, plan)
	if err != nil {
		return s.tagFailed(err)
	}
	s.change("make", "the tag "+made.Tag+" at the commit "+made.Commit)
	return s.reported(ending{word: model.Done, what: fmt.Sprintf("tagged %s as %s at %s", plan.Named, made.Tag, plan.Fingerprint),
		next: "git push origin " + made.Tag}, blocks...)
}

// tagWorld is the run's world with the Remote and the History the
// settings' git makes: the folder is summed and tagged by the one and the
// repository's tags and identity read by the other. With no git named the
// run ends not ready, naming the setting; when the run has ended, ok is
// false and code is its ending's exit.
func (s *session) tagWorld() (world port.Ports, code int, ok bool) {
	run := s.rec.id()
	if run == "" {
		run = dryRun
	}
	h, err := s.p.History(run)
	switch {
	case errors.Is(err, ErrNoGit):
		return world, s.end(ending{word: model.NotReady, what: "release tag needs git to make the tag: set programs.git in the settings file, or GRAGAS_GIT, to the absolute path of git", next: "edit the settings file"}), false
	case err != nil:
		return world, s.end(ending{word: model.Failed, what: "git could not be set up: " + err.Error(), steps: model.StepsOf(err)}), false
	}
	world, err = s.withRemote(s.p.World, run)
	if err != nil {
		return world, s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)}), false
	}
	world.History = h
	return world, 0, true
}

// tagBlocks is the tag as a person reads it before it is made: its name,
// the commit it is on and the message it states.
func tagBlocks(plan coreapi.TagPlan) []model.Block {
	tree := []string{fmt.Sprintf("the tree of %s, %s", plan.Named, model.Plural(plan.Files, "file"))}
	if plan.Names != "" {
		tree = append(tree, plan.Names)
	}
	return []model.Block{
		model.Heading{Text: "tag"}, model.List{Items: []string{plan.Tag + ", annotated, in " + string(plan.Root)}},
		model.Heading{Text: "commit"}, model.List{Items: append(tree,
			"its parent the commit HEAD names, or none when there is no commit",
			"no branch, work tree or HEAD moves, no hook runs, nothing is pushed",
		)},
		model.Heading{Text: "message"}, model.List{Items: []string{
			"release " + plan.Rulebook + " " + plan.Version,
			"fingerprint: " + plan.Fingerprint,
		}},
	}
}

// tagApplyLine is the dry run's line to type: the same run with --apply, or the
// command's help where no line may hold the folder.
func (s *session) tagApplyLine(c *cobra.Command, folder string) string {
	line, err := s.line([]string{"gragas", "release", "tag", folder, applyFlag})
	if _, typed := coreapi.FolderTyped(folder); err != nil || !typed {
		return helpLine(c)
	}
	return line
}

// tagFailed ends a run the core could not plan or tag: a refusal with its
// hint, git's own not ready (no identity, naming what to set), a folder
// that changed under its tag, or a failure.
func (s *session) tagFailed(err error) int {
	if r, ok, rerr := coreapi.RefusalOf(err); ok && rerr == nil {
		return s.end(ending{word: r.Word(), what: r.Observed(), steps: r.Steps(), prose: r.Advice()})
	}
	if r, ok := coreapi.AsRefusal(err); ok {
		return s.end(ending{word: r.Word(), what: r.Observed(), steps: r.Steps(), prose: r.Advice()})
	}
	if errors.Is(err, coreapi.ErrTagMoved) {
		return s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)})
	}
	return s.end(ending{word: model.Failed, what: s.withRun("the release could not be tagged: " + err.Error()), steps: model.StepsOf(err)})
}
