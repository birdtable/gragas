package coreapi

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ReviewUnproven is what a recorded review does not prove, as its plan and the
// command's help say it.
const ReviewUnproven = "The reviewer's name is a statement of whoever runs this command. gragas asks no server who that is. It can't prove who read the code, that anybody did, or that two names are two people. Who brought this line to the main branch is shown by its commit and its pull request: have an owner who isn't the publisher approve that."

// ReviewAsk is the review of one checker's built files, as it was typed.
type ReviewAsk struct {
	// Checker is the checker's name in checkers.jsonl.
	Checker string
	// Reviewer is the owner who read the files, by the id rulebook.json gives.
	Reviewer string
	// CheckersDir and GoAnalyzers are the folders gragas release is given.
	CheckersDir, GoAnalyzers string
}

// folder is the one of the two folders the files of req's checker are read from.
func (req ReviewAsk) folder() string {
	if req.Checker == release.GoAnalyzers {
		return req.GoAnalyzers
	}
	return req.CheckersDir
}

// PlanCheckerReview plans one checker-review entry of history.jsonl: that
// req.Reviewer read the built files of req.Checker, at the digest a release
// made from the same folders lists. The digest is worked out here and never
// typed. A reviewer the release would not count is refused, and so is a review
// recorded already. A names list that is set and can't be asked is not ready
// before a word of the rulebook is read: what it would hide is not known.
//
// gitName is the name git is set to here, as "name <email>", or "" for none. It
// is a setting anybody types, so it proves nothing. The plan's notes show it
// and no byte that is written holds it; where it is the publisher's the review
// is refused, which stops a slip and no more.
func PlanCheckerReview(ctx context.Context, p port.Ports, ask model.ChangeAsk, gitName string, record Liner, req ReviewAsk) (*model.RuleStorePlan, error) {
	_, notice, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return nil, listNotReady(err)
	}
	if err := listThere(notice); err != nil {
		return nil, err
	}
	b, err := readRuleBook(p, ask, req.Reviewer, record)
	if err != nil {
		return nil, listNotReady(err)
	}
	rep, err := LoadBookNamed(ctx, p, ask.Root, ask.NamesFile)
	if err != nil {
		return nil, listNotReady(err)
	}
	if err := listThere(rep.NamesOff); err != nil {
		return nil, err
	}
	if len(rep.Findings) > 0 {
		first := textSaid(b.names, rep.Findings[0].Entity+": "+rep.Findings[0].Msg)
		return nil, fmt.Errorf("%w: the rulebook has %d finding(s), the first: %s; run gragas check", ErrNotReady, len(rep.Findings), first)
	}
	_, rows, err := compiledCheckers(ctx, p, ask.Root, b.dir, checkerDirs{built: req.CheckersDir, analyzers: req.GoAnalyzers})
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(rows, func(r model.CheckerRecord) bool { return r.Name == req.Checker })
	if at < 0 {
		return nil, &model.RuleRefused{Msg: textSaid(b.names, fmt.Sprintf("checkers.jsonl names no checker %q", req.Checker)),
			Hint: "give a checker by the name its row has"}
	}
	row := rows[at]
	if why := release.ReviewerFault(req.Reviewer, row.Publisher, rep.Book.Identity.Owners); why != "" {
		return nil, &model.RuleRefused{Msg: textSaid(b.names, fmt.Sprintf("a review of %s by %s would not count: it %s", row.Name, req.Reviewer, why)),
			Hint: "a review is by an owner of the rulebook who is not the checker's publisher"}
	}
	if gitIsSetTo(gitName, row.Publisher) {
		return nil, &model.RuleRefused{Msg: textSaid(b.names, fmt.Sprintf("git is set here to the publisher's id %s; a publisher's own review doesn't count", row.Publisher)),
			Hint: "an owner who isn't the publisher runs this, on their own machine"}
	}
	if slices.Contains(release.ReviewersOf(rep.Book.History, row.Name, row.Digest), req.Reviewer) {
		return nil, &model.RuleRefused{Msg: textSaid(b.names, fmt.Sprintf("the review of these files of %s by %s is recorded already", row.Name, req.Reviewer)),
			Hint: "nothing is left to record"}
	}
	// The line kept leaves the folders out, private or not: they are this
	// machine's, and the digest names the files.
	kept := []string{"gragas", "release", "review", row.Name, "--reviewer", req.Reviewer}
	argv := slices.Clone(kept)
	for _, f := range [][2]string{{"--checkers", req.CheckersDir}, {"--go-analyzers", req.GoAnalyzers}} {
		if f[1] != "" {
			argv = append(argv, f[0], f[1])
		}
	}
	entry := model.HistoryEntry{Kind: model.CheckerReviewKind, Entity: "checker:" + row.Name, Reviewed: model.Digest(row.Digest)}
	plan, err := b.plan(ctx, p, ruleChange{argv: argv, kept: kept, summary: "record the review of " + row.Name + " by " + req.Reviewer, entry: entry})
	if err != nil {
		return nil, err
	}
	plan.Summary = textSaid(b.names, plan.Summary)
	folder, _ := FolderTyped(req.folder())
	git := "git gives no name here, so none is shown beside the reviewer's."
	if gitName != "" {
		git = "git is set here to: " + gitName
	}
	for _, note := range []string{
		"checker: " + row.Name + ", published by " + row.Publisher,
		"files read: " + folder,
		"their digest: " + row.Digest,
		"reviewer: " + req.Reviewer,
		git,
	} {
		plan.Notes = append(plan.Notes, textSaid(b.names, note))
	}
	plan.Notes = append(plan.Notes, ReviewUnproven)
	return plan, nil
}

// gitIsSetTo is whether gitName, "name <email>", names publisher: its name, or
// its email's part before the @, is the publisher's id, in any case of letters
// and with or without the id's leading @.
func gitIsSetTo(gitName, publisher string) bool {
	id := strings.TrimPrefix(publisher, "@")
	name, email, _ := strings.Cut(gitName, " <")
	local, _, _ := strings.Cut(email, "@")
	return id != "" && (strings.EqualFold(name, id) || strings.EqualFold(local, id))
}
