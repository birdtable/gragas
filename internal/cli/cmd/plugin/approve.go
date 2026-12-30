package plugin

import (
	"cmp"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// approveCmd is gragas plugin approve.
func approveCmd(s kit.Session) *cobra.Command {
	var f approveFlags
	c := &cobra.Command{
		Use:   "approve <name>[@<version>] | --from-lock | --from <source>",
		Short: "Show what approving a plugin covers, and record the approval",
		Long: `Shows what an approval of one installed plugin covers, read from its
manifest alone: the name and version, the digest of the bundle as it lies on
disk, the tool and the versions of it served, every grant (its id, where its
program is found, the versions it is held to and how its version is asked),
the preset path, the folder a run links in, and the install words. A grant with
no script hands the plugin the whole command line, and the screen says so.
Every character outside printable ASCII is shown escaped. A bundle that
changed since it was locked, or whose manifest is refused, is never shown for
a yes.

Without --apply it records nothing and ends on the line to type. With --apply
it records the approval only when --digest is the digest shown, the installed
bundle's: there is no default answer, and a digest that is not the bundle's
changes nothing.

A harness plugin has no tool and no grant: the screen says that it runs no
program, the folder its files go to, and the line it will ask you to add to
the harness's settings file. A folder behind a link or outside the project is
refused.

The approval is of the bytes: a plugin whose module or grants
change by a byte has another digest and is not approved. A name the lock holds
in more than one version takes name@version. A run without --apply that is given
--digest is refused where the digest is another than the one it shows.

--from-lock takes the place of the name: it approves every plugin the lock
names, each for the digest its bundle has, which is the lock's. A bundle that
differs from the lock, or whose manifest is refused, approves nothing. With no
lock it says so and records nothing. --digest is then the one digest over the
name, version and bundle digest of each of them: without --apply the run ends
on the line that holds it, and with --apply another digest, or none, approves
nothing. With --apply every approved plugin's line (and its --json entry) names
the bundle digest that was trusted.

--from takes the place of the name too: it approves every plugin that one
release ships, for a project that does not pin the release yet. It needs
--version and --content-hash, the hash the release's tree must have, as the plan
of gragas init prints them. The release is read from the releases cache, held to
that hash, and never fetched: one that is not there is not ready. Where the
cache has only the copy an installed package gave, the source is asked for one
tag, on every run, and the plugins are shown once that tag states the same hash.
--digest is the one digest over its plugins, as with --from-lock. It records
approvals alone and writes nothing in the project.

  gragas plugin approve alpha
  gragas plugin approve alpha@1.0.0 --digest sha256:<digest> --apply
  gragas plugin approve --from-lock --digest sha256:<digest> --apply
  gragas plugin approve --from <source> --version 1.0.0 --content-hash t2:<hash>`,
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{kit.Writes: "with --apply"},
		RunE:        func(c *cobra.Command, args []string) error { return s.Exit(f.run(c, s, args)) },
	}
	c.Flags().BoolVar(&f.fromLock, "from-lock", false, "Approve every plugin the lock names")
	c.Flags().StringVar(&f.release.Source, "from", "", "Where a release is fetched from: the one a project pins, or the one whose plugins are approved")
	c.Flags().StringVar(&f.release.Version, "version", "", "The version of a release: the one a new rulebook starts at, or the one whose plugins are approved")
	c.Flags().StringVar(&f.release.ContentHash, "content-hash", "", "The hash the release's tree must have, t2:<64 hex digits>; a git tag states it in its message, so init and upgrade need it only for a tag with no fingerprint line, and for a versions folder, which states none")
	c.Flags().StringVar(&f.digest, "digest", "", "The digest of the bundle shown, or with --from-lock or --from of all the plugins shown, which --apply records")
	c.Flags().BoolVar(s.ApplyFlag(), "apply", false, "Write the files")
	return c
}

// approveFlags are the flags of gragas plugin approve.
type approveFlags struct {
	digest   string
	fromLock bool
	// release is the release --from, --version and --content-hash name.
	release model.NamedRelease
}

// run approves what the flags and args name: one plugin, those of the lock or
// those of a release, and never two of them at once.
func (f approveFlags) run(c *cobra.Command, s kit.Session, args []string) int {
	digest := model.Digest(f.digest)
	named := c.Flags().Changed("from") || c.Flags().Changed("version") || c.Flags().Changed("content-hash")
	switch {
	case f.fromLock && len(args) != 0:
		return s.End(kit.Ending{Word: model.Refused, What: "--from-lock takes no name: it approves every plugin the lock names", Next: "gragas plugin approve --from-lock"})
	case f.fromLock && named:
		return s.End(kit.Ending{Word: model.Refused, What: "--from-lock takes no release: it approves every plugin the lock names", Next: "gragas plugin approve --from-lock"})
	case f.fromLock:
		return runApproveSeveral(c, s, ofLock(s), digest)
	case named && len(args) != 0:
		return s.End(kit.Ending{Word: model.Refused, What: "--from takes no name: it approves every plugin the release ships", Next: approveHelp})
	case named && (f.release.Source == "" || f.release.Version == "" || f.release.ContentHash == ""):
		return s.End(kit.Ending{Word: model.Refused, What: "a release is named by --from, --version and --content-hash, all three", Next: approveHelp})
	case named:
		of, err := ofRelease(s, f.release)
		if err != nil {
			return s.End(kit.Ending{Word: model.Refused, What: err.Error(), Next: approveHelp})
		}
		return runApproveSeveral(c, s, of, digest)
	case len(args) != 1:
		return s.End(kit.Ending{Word: model.Refused, What: "name the plugin to approve, or give --from-lock or --from", Next: "gragas plugin list"})
	}
	return runApprove(c, s, args[0], digest)
}

// approveHelp is the line a refusal of the command's own flags ends on.
const approveHelp = "gragas plugin approve --help"

func runApprove(c *cobra.Command, s kit.Session, ref string, digest model.Digest) int {
	shown, err := s.PluginApproval(c.Context(), ref)
	if err != nil {
		return approveEnding(s, "gragas plugin approve "+ref, err)
	}
	line := fmt.Sprintf("gragas plugin approve %s --digest %s --apply", shown.Name+"@"+shown.Version, shown.Digest)
	if shown.Digest == "" {
		// the run withheld it: the screen is where the digest is read
		line = "gragas plugin approve " + shown.Name + "@" + shown.Version
	}
	if !s.Applying() {
		if digest != "" {
			if err := coreapi.HeldToDigest(shown, digest); err != nil {
				return approveEnding(s, "gragas plugin approve "+ref, err)
			}
		}
		if s.JSON() {
			s.Document(shown)
			return s.End(kit.Ending{Word: model.Done, What: "nothing was recorded yet", Next: line})
		}
		what := "nothing was recorded yet: read what the approval covers, and approve the digest shown"
		if shown.Approved {
			what = "this digest is already approved; nothing to record"
		}
		return s.End(kit.Ending{Word: model.Done, What: what, Next: nextOf(shown, line),
			Lead: append(approvalScreen(shown), model.DryRunFooter{Flag: "--apply"})})
	}
	got, err := s.PluginApprove(c.Context(), ref, digest)
	if err != nil {
		return approveEnding(s, "gragas plugin approve "+ref, err)
	}
	if s.JSON() {
		s.Document(got)
		return exit.Done
	}
	return s.End(kit.Ending{Word: model.Done, What: got.Name + "@" + got.Version + " is approved on this machine, as " + string(got.Digest)})
}

// nextOf is the line a dry run ends on: none when the digest is already
// approved.
func nextOf(shown model.PluginApproval, line string) string {
	if shown.Approved {
		return ""
	}
	return line
}

// approveEnding ends a run on an error: a plugin that is not meant, a digest
// that is not the bundle's, and a bundle the judge refuses are refused, each
// with nothing recorded and the line to type: plan, the approve line that shows the
// digest when it is the digest that is not the bundle's, the opt-out of a plugin
// whose row the release does not ship, plugin list otherwise.
// A release that is not here or cannot be read yet is not ready, on the line that
// mends the project's copy or pin where there is one; anything else, a record
// that cannot be read among them, is failed.
func approveEnding(s kit.Session, plan string, err error) int {
	if coreapi.PluginRefused(err) {
		next := "gragas plugin list"
		if errors.Is(err, coreapi.ErrDigestGiven) || errors.Is(err, coreapi.ErrRowsDigest) {
			next = plan
		}
		if row, ok := errors.AsType[*coreapi.UnshippedPlugin](err); ok {
			if line, lerr := s.Line([]string{"gragas", "init", "--no-agents", row.Ref.Name}); lerr == nil {
				next = line
			}
		}
		return s.End(kit.Ending{Word: model.Refused, What: err.Error(), Next: next})
	}
	if errors.Is(err, coreapi.ErrNotReady) {
		next, ok := coreapi.PluginNext(err)
		if !ok {
			next = cmp.Or(coreapi.ProjectNext(err, plan, s.Line), "gragas plugin list")
		}
		return s.End(kit.Ending{Word: model.NotReady, What: "nothing was recorded: " + err.Error(), Next: next, Prose: coreapi.PluginProse(err)})
	}
	return s.End(kit.Ending{Word: model.Failed, What: "the plugin could not be approved: " + err.Error(), Steps: model.StepsOf(err)})
}

// installedFacts are the rows of where the plugin says the tool is installed.
func installedFacts(a model.PluginApproval) []string {
	var rows []string
	for _, p := range a.InstalledAt {
		rows = append(rows, "installed at "+p+" (names read, nothing run)")
	}
	if a.InstalledLink != "" {
		rows = append(rows, "installed link "+a.InstalledLink+" (where it leads picks the match)")
	}
	if a.VersionEndsAt != "" {
		rows = append(rows, "version ends at "+a.VersionEndsAt)
	}
	return rows
}

// lineFacts are the rows of the lines that run the tool.
func lineFacts(a model.PluginApproval) []string {
	var facts []string
	switch {
	case strings.Contains(a.RunLine, "{table}"):
		// an approval has no release, so the line is shown as written
		facts = append(facts, "CI line      "+a.RunLine+" (gragas fills {build} and {table} from the release; printed, never run)")
	case a.RunLine != "":
		facts = append(facts, "hook line    "+a.RunLine+" (printed, never run)")
	}
	if a.RunLineAll != "" {
		facts = append(facts, "CI line      "+a.RunLineAll+" (printed, never run)")
	}
	if a.RunLineShown != "" {
		filled := "{shown} with the second file's path"
		if strings.Contains(a.RunLineShown, "{table}") {
			filled = "{build} and {table} from the release and " + filled
		}
		facts = append(facts, "report line  "+a.RunLineShown+" (gragas fills "+filled+"; printed, never run)")
	}
	return facts
}

// approvalScreen is what the approval covers, as blocks above the closing word.
func approvalScreen(a model.PluginApproval) []model.Block {
	if a.Harness != nil {
		return harnessScreen(a)
	}
	facts := []string{
		"plugin       " + a.Name + "@" + a.Version,
		"digest       " + string(a.Digest),
		"tool         " + a.Tool + " " + a.ToolVersions,
		"grants       " + string(a.GrantsDigest),
	}
	if len(a.Grants) == 0 {
		facts = append(facts, "programs     none: the plugin starts no program")
	}
	for _, name := range a.Builds {
		facts = append(facts, "builds       "+name)
	}
	for _, r := range a.Reads {
		facts = append(facts, "reads        "+r)
	}
	if a.ResolveFrom != "" {
		facts = append(facts, "resolve from "+a.ResolveFrom)
	}
	facts = append(facts, installedFacts(a)...)
	if len(a.Install) > 0 {
		facts = append(facts, "install      "+strings.Join(a.Install, " ")+" (printed, never run)")
	}
	if a.GoModule != "" {
		facts = append(facts, "go module    "+a.GoModule)
	}
	facts = append(facts, lineFacts(a)...)
	if a.BaselineCommand != "" {
		facts = append(facts, "baseline     "+a.BaselineCommand+" (printed, never run)")
	}
	if a.BaselineAt != "" || a.BaselineValue != "" {
		facts = append(facts, "baseline     set "+a.BaselineAt+" to "+a.BaselineValue+" (printed, never written)")
	}
	out := []model.Block{model.Heading{Text: "gragas plugin approve " + a.Name + "@" + a.Version}, model.List{Items: facts},
		model.Heading{Text: "grants since the last approval"}, model.List{Items: sinceLines(a)}}
	// A grant is a block of rows, not a table: a table drops its low-priority
	// columns on a narrow screen, and every grant's versions, version asked and
	// command line are shown before the yes at any width.
	for _, g := range a.Grants {
		var where string
		switch g.Where {
		case "path":
			where = "pinned places and " + g.Path
		case "script":
			where = "script " + g.ScriptAt + " in " + g.Manifest + ", run by " + g.Interpreter
		default:
			where = "pinned places alone"
		}
		line := "the script first"
		if g.WholeLine {
			line = "the plugin hands it the whole command line"
		}
		rows := []string{
			"found         " + where,
			"versions      " + g.Versions,
			"version asked " + strings.Join(g.VersionArgv, " "),
			"command line  " + line,
		}
		// A cache that steps share is a path from one step into the next: its names are shown before the yes, as resolve_from is.
		if len(g.CacheVars) > 0 {
			rows = append(rows, "cache vars    "+strings.Join(g.CacheVars, " ")+" (each a folder gragas keeps for this grant and project, which its later steps read)")
		}
		out = append(out, model.Heading{Text: "grant " + g.ID}, model.List{Items: rows})
	}
	return out
}

// harnessScreen is what the approval of a harness covers: it runs no program,
// where its files go, and the line a person will be asked to add on its word.
func harnessScreen(a model.PluginApproval) []model.Block {
	h := a.Harness
	rows := []string{
		"plugin       " + a.Name + "@" + a.Version,
		"digest       " + string(a.Digest),
		"programs     none: a harness plugin runs no program",
		"folder       " + h.Folder,
		"index        " + h.Index,
	}
	if h.Off {
		rows = append(rows, "off          nothing of it is written until the project opts in: gragas init --agents "+a.Name)
	}
	if h.FilePattern != nil {
		rows = append(rows, "file pattern each rule file names its patterns in the field "+h.FilePattern.Field+", as a "+h.FilePattern.Form)
	}
	out := []model.Block{model.Heading{Text: "gragas plugin approve " + a.Name + "@" + a.Version}, model.List{Items: rows}}
	if h.Hook == nil {
		return out
	}
	hook := []string{"event    " + h.Hook.Event}
	if h.Hook.Matcher != "" {
		hook = append(hook, "matcher  "+h.Hook.Matcher)
	}
	hook = append(hook, "command  "+strings.Join(h.Hook.Argv, " "))
	return append(out, model.Heading{Text: "it will ask you to add this line to " + h.Hook.File}, model.List{Items: hook})
}

// sinceLines says how the grants compare with the plugin's prior approval
// : every grant is shown below either way, and a grant changed in
// place, one whose id stays and whose definition differs, is named as such.
func sinceLines(a model.PluginApproval) []string {
	s := a.Since
	switch {
	case s.Prior == "":
		return []string{"first approval of " + a.Name + ": every grant shown"}
	case !s.Recorded:
		return []string{"grants not recorded: every grant shown (last approved as " + s.Prior + ")"}
	case len(s.Changes) == 0:
		return []string{"no grant changed since " + s.Prior}
	}
	out := make([]string, 0, len(s.Changes))
	for _, c := range s.Changes {
		out = append(out, c.Change+" "+c.ID)
	}
	return out
}
