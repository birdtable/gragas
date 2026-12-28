package plugin

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// several is the approval of many plugins by one digest: those a lock names,
// or those a release ships. The words of the two differ, and nothing else.
type several struct {
	// plan is the line of the dry run.
	plan string
	// line is the plan's line with more behind it, or an error that says why no
	// line can be typed.
	line func(more ...string) (string, error)
	// all, many and each name the plugins: the whole, their count's noun and
	// "every one of them".
	all, many, each string
	// none says that there is nothing to approve, and after what else the
	// answer of an approval says.
	none, after string
	// lead is what the plan shows above the plugins.
	lead    []model.Block
	show    func(ctx context.Context) ([]model.PluginApproval, error)
	approve func(ctx context.Context, d model.Digest) ([]model.PluginApproval, error)
}

// ofLock is the plugins the working folder's lock names.
func ofLock(s kit.Session) several {
	const plan = "gragas plugin approve --from-lock"
	return several{
		plan: plan,
		line: func(more ...string) (string, error) {
			return strings.Join(append([]string{plan}, more...), " "), nil
		},
		all: "the lock", many: "locked plugins", each: "every locked plugin",
		none: "the lock names no plugin, or there is no lock",
		show: s.PluginLockApprovals, approve: s.PluginLockApprove,
	}
}

// ofRelease is the plugins of the release from names. The words given are
// made into a line by the session, which quotes them, and hides them or gives
// no line where one may not be said.
func ofRelease(s kit.Session, from model.NamedRelease) (several, error) {
	argv := []string{"gragas", "plugin", "approve", "--from", from.Source, "--version", from.Version, "--content-hash", from.ContentHash}
	line := func(more ...string) (string, error) { return s.Line(append(slices.Clone(argv), more...)) }
	plan, err := line()
	if err != nil {
		return several{}, err
	}
	return several{
		plan: plan, line: line,
		all: "the release", many: "plugins of the release", each: "every plugin of the release",
		none: "the release ships no plugin", after: "; nothing in the project changed",
		lead: []model.Block{model.Heading{Text: "the release"}, model.List{Items: []string{
			"from         " + from.Source, "version      " + from.Version, "content hash " + from.ContentHash,
		}}},
		show: func(ctx context.Context) ([]model.PluginApproval, error) { return s.PluginReleaseApprovals(ctx, from) },
		approve: func(ctx context.Context, d model.Digest) ([]model.PluginApproval, error) {
			return s.PluginReleaseApprove(ctx, from, d)
		},
	}, nil
}

// runApproveSeveral is the plan of approving every plugin of of, and under
// --apply the approval of them all. digest is the one digest over them all that
// the person gave: a plan given one is held to it too, so no screen is read
// under the digest of others.
func runApproveSeveral(c *cobra.Command, s kit.Session, of several, digest model.Digest) int {
	shown, err := of.show(c.Context())
	if err != nil {
		return approveEnding(s, of.plan, err)
	}
	if len(shown) == 0 {
		if digest != "" {
			return s.End(kit.Ending{Word: model.Refused, What: "a digest was given, and " + of.none + ": nothing was recorded", Next: "gragas plugin list"})
		}
		if s.JSON() {
			s.Document(shown)
		}
		return s.End(kit.Ending{Word: model.Done, What: of.none + ": nothing to approve"})
	}
	if !s.Applying() {
		if digest != "" {
			if err := coreapi.HeldToRows(shown, digest); err != nil {
				return approveEnding(s, of.plan, err)
			}
		}
		return planSeveral(s, of, shown)
	}
	return applySeveral(c, s, of, digest)
}

// planSeveral is the dry run: each plugin's screen, ending on the apply line,
// which holds the one digest over the plugins shown.
func planSeveral(s kit.Session, of several, shown []model.PluginApproval) int {
	var more []string
	// a digest the run withheld is read on the screen, so the line is the plan's
	if !slices.ContainsFunc(shown, func(a model.PluginApproval) bool { return a.Digest == "" }) {
		rows, err := coreapi.LockRows(shown)
		if err != nil {
			return approveEnding(s, of.plan, err)
		}
		more = []string{"--digest", string(rows), "--apply"}
	}
	line, err := of.line(more...)
	if err != nil {
		return approveEnding(s, of.plan, err)
	}
	if s.JSON() {
		s.Document(shown)
		return s.End(kit.Ending{Word: model.Done, What: "nothing was recorded yet", Next: line})
	}
	pending := 0
	lead := slices.Clone(of.lead)
	if said := shown[0].Copy; said != "" {
		lead = append(lead, model.List{Items: []string{"copy         " + said}})
	}
	for _, a := range shown {
		if !a.Approved {
			pending++
		}
		lead = append(lead, approvalScreen(a)...)
	}
	what := strconv.Itoa(pending) + " of " + strconv.Itoa(len(shown)) + " " + of.many + " are not approved yet; nothing was recorded yet"
	next := line
	if pending == 0 {
		what, next = of.each+" is already approved; nothing to record", ""
	}
	return s.End(kit.Ending{Word: model.Done, What: what, Next: next, Lead: append(lead, model.DryRunFooter{Flag: "--apply"})})
}

// applySeveral approves them for the digest given, naming each digest trusted.
func applySeveral(c *cobra.Command, s kit.Session, of several, digest model.Digest) int {
	got, err := of.approve(c.Context(), digest)
	if err != nil {
		if len(got) == 0 || coreapi.PluginRefused(err) {
			return approveEnding(s, of.plan, err)
		}
		// A write failed part way: the approvals already written are reported, then the failure.
		if s.JSON() {
			s.Document(got)
		}
		return s.End(kit.Ending{Word: model.Failed, What: of.all + " was approved only in part, " + strconv.Itoa(len(got)) + " written before: " + err.Error(), Steps: model.StepsOf(err),
			Lead: []model.Block{model.List{Items: approvedLines(got)}}})
	}
	if s.JSON() {
		s.Document(got)
		return exit.Done
	}
	return s.End(kit.Ending{Word: model.Done, What: strconv.Itoa(len(got)) + " " + of.many + " are approved on this machine, each as the digest its bundle has" + of.after,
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
