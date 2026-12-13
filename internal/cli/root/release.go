package root

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// releaseActions is the closed table of consumer actions, in the engine's
// embedded folder.
const releaseActions = "release/actions.json"

// ReleaseReport is what release answers under --json: the plan, and whether
// the folder was written.
type ReleaseReport struct {
	Version     string                 `json:"version"`
	Previous    string                 `json:"previous,omitempty"`
	Level       string                 `json:"level,omitempty"`
	Folder      string                 `json:"folder"`
	Fingerprint string                 `json:"fingerprint"`
	Inputs      []coreapi.ReleaseInput `json:"inputs"`
	Files       []string               `json:"files"`
	Written     bool                   `json:"written"`
}

// Release plans the rulebook's release folder and states its fingerprint;
// with --apply it writes the folder. The dry run ends declined on the apply
// line. It makes no git call: the folder and the owner inputs are summed by
// the Remote port the settings' git makes, whose Sum walks the tree in
// process, and with no git named the release ends failed, naming that. The
// words live in internal/cli/cmd/release.
func (k kitSession) Release(ctx context.Context, cmd kit.Cmd, req model.ReleaseRequest) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the release command was run with %T, not a cobra command", cmd)
	}
	if req.Out == "" {
		return s.end(ending{word: model.Usage, what: "--out names the folder releases are written in", next: helpLine(c)})
	}
	inputs, err := ownerInputs(req)
	if err != nil {
		return s.end(ending{word: model.Usage, what: err.Error(), next: helpLine(c)})
	}
	root, ok := s.folder()
	if !ok {
		return exit.Failed
	}
	actions, err := s.p.World.Assets.Read(releaseActions)
	if err != nil {
		return s.die("read the table of consumer actions: %v", err)
	}
	s.applied = applyGiven(c)
	ask := coreapi.ReleaseAsk{Root: root, Engine: model.EngineRelease(s.build.Version), Date: s.today(),
		Releases: s.releases(s.applied, "gragas release --apply"), Actions: actions,
		Previous: req.Previous, Inputs: inputs}
	world, err := s.withRemote(s.p.World, "release")
	if err != nil {
		return s.releaseFailed(err)
	}
	plan, err := coreapi.PlanRelease(ctx, world, ask)
	if err != nil {
		return s.releaseFailed(err)
	}
	return s.releaseEnded(ctx, c, world, req, plan)
}

// releaseEnded draws the plan and ends the run: nothing to release, refused
// with the causes, declined on the apply line, or the folder written.
func (s *session) releaseEnded(ctx context.Context, c *cobra.Command, world port.Ports, req model.ReleaseRequest, plan coreapi.ReleasePlan) int {
	if plan.Nothing {
		return s.end(ending{word: model.Done, what: "nothing to release: nothing changed since " + plan.Previous})
	}
	if len(plan.Refused) > 0 {
		var why []string
		for _, r := range plan.Refused {
			why = append(why, r.Subject+": "+r.Why)
		}
		return s.end(ending{word: model.Refused, what: "the release is refused", next: "gragas check"},
			model.Heading{Text: "refused"}, model.List{Items: why})
	}
	folder := filepath.Join(req.Out, plan.Version)
	report := ReleaseReport{Version: plan.Version, Previous: plan.Previous, Level: plan.Level, Folder: folder,
		Fingerprint: plan.Fingerprint, Inputs: plan.Inputs}
	for _, f := range plan.Files {
		report.Files = append(report.Files, f.Path)
	}
	s.data = report
	lead := releaseBlocks(plan, folder)
	if !s.applied {
		s.changes = []string{"would make " + folder}
		return s.end(ending{word: model.Declined, what: "nothing was changed", next: s.releaseApplyLine(c)},
			append(lead, model.DryRunFooter{Flag: applyFlag})...)
	}
	if err := coreapi.WriteRelease(ctx, world, req.Out, plan); err != nil {
		return s.releaseFailed(err)
	}
	report.Written = true
	s.data = report
	s.change("make", folder)
	return s.end(ending{word: model.Done, what: "wrote " + folder + " at " + plan.Fingerprint}, lead...)
}

// releaseBlocks is the plan as a person reads it: the version, the
// changelog entry, the proof, each input with its digest, and the
// fingerprint.
func releaseBlocks(plan coreapi.ReleasePlan, folder string) []model.Block {
	version := plan.Version + ", a first release"
	if !plan.First {
		version = fmt.Sprintf("%s, a %s bump from %s", plan.Version, plan.Level, plan.Previous)
	}
	var changes []string
	for _, e := range plan.Changelog.Entries {
		changes = append(changes, e.Entity+": "+e.Sentence)
	}
	if len(changes) == 0 {
		changes = []string{"no change is listed"}
	}
	results := map[string]int{}
	var order []string
	for _, cell := range plan.Bundle.Grid.Cells {
		r := string(cell.Result)
		if results[r] == 0 {
			order = append(order, r)
		}
		results[r]++
	}
	slices.Sort(order)
	proof := []string{model.Plural(len(plan.Bundle.Grid.Cells), "cell")}
	for _, r := range order {
		proof = append(proof, fmt.Sprintf("%s: %d", r, results[r]))
	}
	for _, h := range plan.Bundle.Health {
		if h.Value != nil {
			proof = append(proof, fmt.Sprintf("%s: %v", h.Name, *h.Value))
		}
	}
	var inputs []string
	for _, in := range plan.Inputs {
		inputs = append(inputs, in.At+" from "+in.From+" at "+in.Digest)
	}
	if len(inputs) == 0 {
		inputs = []string{"none"}
	}
	return []model.Block{
		model.Heading{Text: "version"}, model.List{Items: []string{version}},
		model.Heading{Text: "changelog"}, model.List{Items: changes},
		model.Heading{Text: "proof"}, model.List{Items: proof},
		model.Heading{Text: "owner inputs"}, model.List{Items: inputs},
		model.Heading{Text: "folder"}, model.List{Items: []string{fmt.Sprintf("%s, %s", folder, model.Plural(len(plan.Files), "file"))}},
		model.Heading{Text: "fingerprint"}, model.List{Items: []string{plan.Fingerprint}},
	}
}

// releaseApplyLine is the dry run's line to type: the same run with
// --apply, or the command's help where no line can carry a word of it.
func (s *session) releaseApplyLine(c *cobra.Command) string {
	argv := []string{"gragas", "release"}
	c.Flags().Visit(func(f *pflag.Flag) {
		if f.Name == "apply" {
			return
		}
		if sv, ok := f.Value.(interface{ GetSlice() []string }); ok {
			for _, v := range sv.GetSlice() {
				argv = append(argv, "--"+f.Name, v)
			}
			return
		}
		argv = append(argv, "--"+f.Name, f.Value.String())
	})
	line, err := s.line(append(argv, applyFlag))
	if err != nil {
		return helpLine(c)
	}
	return line
}

// releaseFailed ends a run the core could not plan or write: a refusal with
// its hint, a busy folder, or a failure.
func (s *session) releaseFailed(err error) int {
	if r, ok, rerr := coreapi.RefusalOf(err); ok && rerr == nil {
		return s.end(ending{word: r.Word(), what: r.Observed(), next: r.Hint()})
	}
	if errors.Is(err, coreapi.ErrFolderBusy) {
		return s.end(ending{word: model.Busy, what: err.Error(), next: "let it finish, then run this again"})
	}
	return s.proveNotReady(err)
}

// ownerInputs are the request's owner inputs as the core takes them: the
// package file split into its folder and name, and each checker's
// name=folder split at its first =.
func ownerInputs(req model.ReleaseRequest) (coreapi.OwnerInputs, error) {
	in := coreapi.OwnerInputs{GoAnalyzers: req.GoAnalyzers}
	if req.Package != "" {
		in.Package = coreapi.OwnerFile{Dir: filepath.Dir(req.Package), Name: filepath.Base(req.Package)}
	}
	for _, c := range req.Checkers {
		name, dir, ok := strings.Cut(c, "=")
		if !ok || name == "" || dir == "" {
			return coreapi.OwnerInputs{}, fmt.Errorf("--checker %q is not name=folder", c)
		}
		in.Checkers = append(in.Checkers, coreapi.OwnerFolder{Name: name, Dir: dir})
	}
	return in, nil
}
