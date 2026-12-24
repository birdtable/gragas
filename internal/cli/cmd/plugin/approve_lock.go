package plugin

import (
	"slices"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// runApproveLock is gragas plugin approve --from-lock: the plan of approving
// every plugin the lock names, and under --apply the approval of them all.
// digest is the one digest over them all that the person gave.
func runApproveLock(c *cobra.Command, s kit.Session, digest model.Digest) int {
	shown, err := s.PluginLockApprovals(c.Context())
	if err != nil {
		return approveEnding(s, "--from-lock", err)
	}
	if len(shown) == 0 {
		if digest != "" {
			return s.End(kit.Ending{Word: model.Refused, What: "a digest was given, and the lock names no plugin, or there is no lock: nothing was recorded", Next: "gragas plugin list"})
		}
		if s.JSON() {
			s.Document(shown)
		}
		return s.End(kit.Ending{Word: model.Done, What: "the lock names no plugin, or there is no lock: nothing to approve"})
	}
	if !s.Applying() {
		return planLock(s, shown)
	}
	return applyLock(c, s, digest)
}

// planLock is the dry run: each locked plugin's screen, ending on the apply
// line, which holds the one digest over the plugins shown.
func planLock(s kit.Session, shown []model.PluginApproval) int {
	const plan = "gragas plugin approve --from-lock"
	line := plan
	// a digest the run withheld is read on the screen, so the line is the plan's
	if !slices.ContainsFunc(shown, func(a model.PluginApproval) bool { return a.Digest == "" }) {
		rows, err := coreapi.LockRows(shown)
		if err != nil {
			return approveEnding(s, "--from-lock", err)
		}
		line += " --digest " + string(rows) + " --apply"
	}
	if s.JSON() {
		s.Document(shown)
		return s.End(kit.Ending{Word: model.Done, What: "nothing was recorded yet", Next: line})
	}
	pending := 0
	var lead []model.Block
	for _, a := range shown {
		if !a.Approved {
			pending++
		}
		lead = append(lead, approvalScreen(a)...)
	}
	what := strconv.Itoa(pending) + " of " + strconv.Itoa(len(shown)) + " locked plugins are not approved yet; nothing was recorded yet"
	next := line
	if pending == 0 {
		what, next = "every locked plugin is already approved; nothing to record", ""
	}
	return s.End(kit.Ending{Word: model.Done, What: what, Next: next, Lead: append(lead, model.DryRunFooter{Flag: "--apply"})})
}

// applyLock approves the lock for the digest given, naming each digest trusted.
func applyLock(c *cobra.Command, s kit.Session, digest model.Digest) int {
	got, err := s.PluginLockApprove(c.Context(), digest)
	if err != nil {
		if len(got) == 0 || coreapi.PluginRefused(err) {
			return approveEnding(s, "--from-lock", err)
		}
		// A write failed part way: the approvals already written are reported, then the failure.
		if s.JSON() {
			s.Document(got)
		}
		return s.End(kit.Ending{Word: model.Failed, What: "the lock was approved only in part, " + strconv.Itoa(len(got)) + " written before: " + err.Error(), Steps: model.StepsOf(err),
			Lead: []model.Block{model.List{Items: approvedLines(got)}}})
	}
	if s.JSON() {
		s.Document(got)
		return exit.Done
	}
	return s.End(kit.Ending{Word: model.Done, What: strconv.Itoa(len(got)) + " locked plugins are approved on this machine, each as the digest its bundle has",
		Lead: []model.Block{model.List{Items: approvedLines(got)}}})
}

// approvedLines is one line for each approval written, naming the bundle digest
// that was trusted.
func approvedLines(got []model.PluginApproval) []string {
	out := make([]string, len(got))
	for i, a := range got {
		out[i] = a.Name + "@" + a.Version + " approved as " + string(a.Digest)
	}
	return out
}
