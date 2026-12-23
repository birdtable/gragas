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
	// judged here, for the records' own line is made after the folder is written
	argv, _ := ruleArgv(c, nil)
	if code, ok := s.noAddressTyped(c, argv); !ok {
		return code
	}
	if req.Releases == "" {
		return s.end(ending{word: model.Usage, what: "--releases names the folder releases are written in", next: helpLine(c)})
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
		// A release loads the book with no names list, and its error quotes
		// the first finding, which may quote a row.
		return s.releaseFailed(coreapi.MaskRefusal(s.p.World.Owned, s.p.Config.NamesFile, err))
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
	folder := filepath.Join(req.Releases, plan.Version)
	if name, typed := coreapi.FolderTyped(req.Releases); !typed {
		folder = plan.Version + " in " + name
	}
	report := plan.ReportOf(folder)
	s.data = report
	lead := releaseBlocks(plan, folder)
	if !s.applied {
		if _, err := coreapi.ReleasesFolder(world, req.Releases); err != nil {
			return s.releaseFailed(err)
		}
		s.changes = []string{"would make " + folder}
		return s.end(ending{word: model.Declined, what: "nothing was changed", next: s.releaseApplyLine(c)},
			append(lead, model.DryRunFooter{Flag: applyFlag})...)
	}
	if err := coreapi.WriteRelease(ctx, world, req.Releases, plan); err != nil {
		return s.releaseFailed(err)
	}
	report.Written = true
	s.data = report
	s.change("make", folder)
	if e, ok := s.releaseRecords(ctx, c, world, plan); !ok {
		return s.end(e, lead...)
	}
	return s.end(ending{word: model.Done, what: "wrote " + folder + " at " + plan.Fingerprint + ", and the release's records", next: "land the records and the folder by a pull request"}, lead...)
}

// releaseRecords writes the release's records to the rulebook once its
// folder is written: the version and the tested set in rulebook.yaml and
// one history entry, through the one write path, with no commit. ok is
// false with the ending of a run whose records were not written: the folder
// stands, and the owner removes it before releasing again.
func (s *session) releaseRecords(ctx context.Context, c *cobra.Command, world port.Ports, plan coreapi.ReleasePlan) (ending, bool) {
	root, ok := s.folder()
	if !ok {
		return ending{word: model.Failed, what: "the rulebook's folder could not be read"}, false
	}
	argv, end := ruleArgv(c, nil)
	argv, _ = coreapi.KeptArgs(argv, folderFlags(c), nil)
	record, line, err := s.planLinesAt(argv, end)
	if err != nil {
		return ending{word: model.Usage, what: err.Error(), next: helpLine(c)}, false
	}
	ask := model.ChangeAsk{Root: root, Command: record, Applies: line, Line: s.line, Who: c.CommandPath(),
		Run: s.rec.id(), Engine: s.build.String(), NamesFile: s.p.Config.NamesFile}
	ch, err := coreapi.ReleaseRecords(ctx, world, ask, plan)
	if err != nil {
		return ending{word: model.Failed, what: "the release's records could not be planned: " + err.Error(), steps: model.StepsOf(err)}, false
	}
	out := ch.Apply(ctx, "")
	switch {
	case out.Word == model.Done:
		for _, p := range out.Changes {
			s.change("write", p)
		}
		return ending{}, true
	case out.Refusal != nil:
		return ending{word: out.Refusal.Word(), what: "the folder is written and the records are not: " + out.Refusal.Observed(), steps: out.Refusal.Steps()}, false
	}
	if out.Cause != nil {
		s.diag("error: ", errorLines(out.Cause)...)
	}
	return ending{word: model.Failed, what: "the folder is written and the records are not: run " + out.Run + " failed", steps: model.StepsOf(out.Cause)}, false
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
	if n := plan.LeftOut; n > 0 {
		proof = append(proof, fmt.Sprintf("left out as out of date: %s, which proof_pass_rate does not count: gragas prove --apply", model.Plural(n, "result")))
	}
	for _, h := range plan.Bundle.Health {
		// an absent number says why, so it is never read as a 0 or as left out
		said := h.Reason
		if h.Value != nil {
			said = fmt.Sprint(*h.Value)
		}
		proof = append(proof, h.Name+": "+said)
	}
	var inputs []string
	for _, in := range plan.Inputs {
		inputs = append(inputs, in.At+" from "+in.From+" at "+in.Digest)
	}
	if len(inputs) == 0 {
		inputs = []string{"none"}
	}
	blocks := []model.Block{
		model.Heading{Text: "version"}, model.List{Items: []string{version}},
		model.Heading{Text: "changelog"}, model.List{Items: changes},
		model.Heading{Text: "proof"}, model.List{Items: proof},
		model.Heading{Text: "owner inputs"}, model.List{Items: inputs},
		model.Heading{Text: "folder"}, model.List{Items: []string{fmt.Sprintf("%s, %s", folder, model.Plural(len(plan.Files), "file"))}},
		model.Heading{Text: "records"}, model.List{Items: []string{
			plan.Identity + ": version " + plan.Version + " and the tested set",
			"history.jsonl: appends one entry (release)",
			"written as files: gragas makes no commit",
		}},
		model.Heading{Text: "fingerprint"}, model.List{Items: []string{plan.Fingerprint}},
	}
	if told := releaseTold(plan); len(told) > 0 {
		blocks = append(blocks, model.Heading{Text: "told"}, model.List{Items: told})
	}
	return blocks
}

// toldShown is how many lines of bindings without a proof a release shows: a
// rulebook with no proofs has one for every binding.
const toldShown = 5

// releaseTold is what the release is listed with and not refused over: the
// first bindings without a proof, how many more there are and where they are
// listed, and everything else.
func releaseTold(plan coreapi.ReleasePlan) []string {
	out := slices.Clone(plan.Unproven)
	if more := len(out) - toldShown; more > 0 {
		out = append(out[:toldShown], fmt.Sprintf("and %d more without a proof: gragas coverage lists every rule's standing, gragas check what it finds", more))
	}
	return append(out, plan.Told...)
}

// releaseApplyLine is the dry run's line to type: the same run with
// --apply, or the command's help where no line can carry a word of it, or may
// hold a folder of it.
func (s *session) releaseApplyLine(c *cobra.Command) string {
	argv := []string{"gragas", "release"}
	folders := folderFlags(c)
	hidden := false
	c.Flags().Visit(func(f *pflag.Flag) {
		if f.Name == "apply" {
			return
		}
		values := []string{f.Value.String()}
		if sv, ok := f.Value.(interface{ GetSlice() []string }); ok {
			values = sv.GetSlice()
		}
		for _, v := range values {
			_, typed := coreapi.FolderTyped(v)
			hidden = hidden || !typed && slices.Contains(folders, "--"+f.Name)
			argv = append(argv, "--"+f.Name, v)
		}
	})
	line, err := s.line(append(argv, applyFlag))
	if err != nil || hidden {
		return helpLine(c)
	}
	return line
}

// releaseFailed ends a run the core could not plan or write: a refusal with
// its hint, a busy folder, or a failure.
func (s *session) releaseFailed(err error) int {
	if r, ok, rerr := coreapi.RefusalOf(err); ok && rerr == nil {
		return s.end(ending{word: r.Word(), what: r.Observed(), steps: r.Steps()})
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
			return coreapi.OwnerInputs{}, fmt.Errorf("--checker %q is not name=folder", coreapi.ShownFile(c))
		}
		in.Checkers = append(in.Checkers, coreapi.OwnerFolder{Name: name, Dir: dir})
	}
	return in, nil
}
