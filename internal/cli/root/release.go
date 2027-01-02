package root

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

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
// line. It reads git's HEAD only where a row of checkers.jsonl names its
// tests, and writes nothing to git. The folder and the owner inputs are summed
// by the Remote port the settings' git makes, whose Sum walks the tree in
// process, and with no git named the release ends failed, naming that. The
// words live in internal/cli/cmd/release.
func (k kitSession) Release(ctx context.Context, cmd kit.Cmd, req model.ReleaseRequest) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the release command was run with %T, not a cobra command", cmd)
	}
	req = slashedFolders(req)
	// judged here, for the records' own line is made after the folder is written
	argv, _ := ruleArgv(c, nil)
	if code, ok := s.noAddressTyped(c, argv); !ok {
		return code
	}
	if req.Releases == "" {
		return s.end(ending{word: model.Usage, what: "--releases names the folder releases are written in", next: helpLine(c)})
	}
	inputs := ownerInputs(req)
	root, ok := s.folder()
	if !ok {
		return exit.Failed
	}
	actions, err := s.p.World.Assets.Read(releaseActions)
	if err != nil {
		return s.die("read the table of consumer actions: %v", err)
	}
	s.applied = applyGiven(c)
	s.unwritten = s.applied // until the folder's write begins
	ask := coreapi.ReleaseAsk{Root: root, Engine: model.EngineRelease(s.build.Version), Date: s.today(),
		Releases: s.releases(s.applied, "gragas release --apply"), Actions: actions,
		Previous: req.Previous, Inputs: inputs, NamesFile: s.p.Config.NamesFile,
		OpenHistory: func() port.History { return k.historyFor("release") }}
	world, err := s.withRemote(s.p.World, "release")
	if err != nil {
		return s.releaseFailed(err)
	}
	if err := s.askCompilerForBook(root); err != nil {
		return s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)})
	}
	plan, err := coreapi.PlanRelease(ctx, world, ask)
	if err != nil {
		// the error may quote the first finding, which may quote a row
		return s.releaseFailed(coreapi.MaskReleaseRefusal(s.p.World.Owned, s.p.Config.NamesFile, err))
	}
	return s.releaseEnded(ctx, c, world, req, plan)
}

// releaseEnded draws the plan and ends the run: nothing to release, refused
// with the causes, declined on the apply line, or the folder written. A names
// list that cannot be read ends it not ready before any of that.
func (s *session) releaseEnded(ctx context.Context, c *cobra.Command, world port.Ports, req model.ReleaseRequest, plan coreapi.ReleasePlan) int {
	folder := filepath.Join(req.Releases, plan.Version)
	if name, typed := coreapi.FolderTyped(req.Releases); !typed {
		folder = plan.Version + " in " + name
	}
	shown, err := coreapi.MaskRelease(world.Owned, s.p.Config.NamesFile, plan, folder)
	if err != nil {
		s.applied = false // the flag alone set it
		return s.proveNotReady(err)
	}
	if plan.Nothing {
		return s.reported(ending{word: model.Done, what: "nothing to release: nothing changed since " + shown.Plan.Previous})
	}
	if len(plan.Refused) > 0 {
		var why []string
		for _, r := range shown.Plan.Refused {
			why = append(why, r.Subject+": "+r.Why)
		}
		return s.reported(ending{word: model.Refused, what: "the release is refused", next: "gragas check"},
			model.Heading{Text: "refused"}, model.List{Items: why})
	}
	report := shown.Plan.ReportOf(shown.Folder)
	s.data = report
	lead := releaseBlocks(shown.Plan, shown.Folder)
	if !s.applied {
		if _, err := coreapi.ReleasesFolder(world, req.Releases); err != nil {
			return s.releaseFailed(err)
		}
		next, unread := s.releaseApplyLine(c)
		if unread != "" {
			s.data = nil
			return s.end(ending{word: model.NotReady, what: unread})
		}
		s.changes = []string{"would make " + coreapi.SaidPath(shown.Folder)}
		what := "nothing was changed"
		if next == "" {
			what += "; the command that applies it holds a name on the names list and is not given"
		}
		return s.reported(ending{word: model.Declined, what: what, next: next},
			append(lead, model.DryRunFooter{Flag: applyFlag})...)
	}
	s.unwritten = false
	if err := coreapi.WriteRelease(ctx, world, req.Releases, plan); err != nil {
		_, refused, rerr := coreapi.RefusalOf(err)
		s.unwritten = refused && rerr == nil || errors.Is(err, coreapi.ErrFolderBusy) // each comes before the first write
		return s.releaseFailed(err)
	}
	report.Written = true
	s.data = report
	s.changeShown("make", folder, shown.Folder)
	if e, ok := s.releaseRecords(ctx, c, world, plan, shown); !ok {
		return s.reported(s.apart(e), lead...)
	}
	return s.reported(ending{word: model.Done, what: "wrote " + shown.Folder + " at " + plan.Fingerprint + ", and the release's records", next: "land the records and the folder by a pull request"}, lead...)
}

// releaseRecords writes the release's records to the rulebook once its
// folder is written: the version and the tested set in the rulebook's identity
// and one history entry, through the one write path, with no commit. ok is
// false with the ending of a run whose records were not written: the folder
// stands, and the owner removes it before releasing again.
func (s *session) releaseRecords(ctx context.Context, c *cobra.Command, world port.Ports, plan coreapi.ReleasePlan, shown coreapi.ReleaseShown) (ending, bool) {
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
			s.changeShown("write", p, shown.Path(p))
		}
		return ending{}, true
	case out.Refusal != nil:
		return ending{word: out.Refusal.Word(), what: "the folder is written and the records are not: " + out.Refusal.Observed(), steps: out.Refusal.Steps(), prose: out.Refusal.Advice()}, false
	}
	if out.Cause != nil {
		s.sayFault(out.Cause)
	}
	return ending{word: model.Failed, what: "the folder is written and the records are not: run " + out.Run + " failed", steps: model.StepsOf(out.Cause)}, false
}

// releaseBlocks is the plan as a person reads it: the version, the
// changelog entry, the proof, a chain's layers, each input with its digest,
// and the fingerprint.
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
	proof = append(proof, healthSaid(plan.Bundle.Health)...)
	var inputs []string
	for _, in := range plan.Inputs {
		inputs = append(inputs, in.At+" from "+in.From+" at "+in.Digest)
	}
	if len(inputs) == 0 {
		inputs = []string{"none"}
	}
	files := []string{fmt.Sprintf("%s, %s", folder, model.Plural(len(plan.Files), "file"))}
	if plan.Names != "" {
		files = append(files, plan.Names)
	}
	blocks := []model.Block{
		model.Heading{Text: "version"}, model.List{Items: []string{version}},
		model.Heading{Text: "changelog"}, model.List{Items: changes},
		model.Heading{Text: "proof"}, model.List{Items: proof},
	}
	blocks = append(blocks,
		model.Heading{Text: "owner inputs"}, model.List{Items: inputs},
		model.Heading{Text: "folder"}, model.List{Items: files},
		model.Heading{Text: "records"}, model.List{Items: []string{
			plan.Identity + ": version " + plan.Version + " and the tested set",
			"history.jsonl: appends one entry (release)",
			"written as files: gragas makes no commit",
		}},
		model.Heading{Text: "fingerprint"}, model.List{Items: []string{plan.Fingerprint}},
	)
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

// releaseApplyLine is the dry run's line to type, with --apply: the command's
// help where no line can or may carry a word of it, none where one is listed.
// unread is why the names list could not be read, and then there is no line.
func (s *session) releaseApplyLine(c *cobra.Command) (line, unread string) {
	argv, folders, hidden := []string{"gragas", "release"}, folderFlags(c), false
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
	argv = append(argv, applyFlag)
	line, err := s.line(argv)
	if err != nil || hidden {
		return helpLine(c), ""
	}
	if hidden, unread = s.hides(argv, line); hidden {
		return "", unread
	}
	return line, ""
}

// ownerInputs are the request's owner inputs as the core takes them: the
// package file split into its folder and name.
func ownerInputs(req model.ReleaseRequest) coreapi.OwnerInputs {
	in := coreapi.OwnerInputs{GoAnalyzers: req.GoAnalyzers, CheckersDir: req.Checkers}
	if req.Package != "" {
		in.Package = coreapi.OwnerFile{Dir: filepath.ToSlash(filepath.Dir(req.Package)), Name: filepath.Base(req.Package)}
	}
	return in
}

// slashedFolders is req with each folder and file it names read with a slash
// for each of the system's separators.
func slashedFolders(req model.ReleaseRequest) model.ReleaseRequest {
	for _, typed := range []*string{&req.Releases, &req.Previous, &req.Package, &req.Checkers, &req.GoAnalyzers} {
		*typed = filepath.ToSlash(*typed)
	}
	return req
}

// healthSaid is a line for each health number: its value, or why it has none,
// so an absent number is never read as a 0 or as left out.
func healthSaid(numbers []model.BundleNumber) []string {
	out := make([]string, 0, len(numbers))
	for _, h := range numbers {
		said := h.Reason
		if h.Value != nil {
			said = fmt.Sprint(*h.Value)
		}
		out = append(out, h.Name+": "+said)
	}
	return out
}
