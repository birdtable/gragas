package coreapi

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// bundlesAt is a reader of bundles that knows one answer to whose plugins a
// folder's are, or the error of a pin that cannot be read; and what each release
// lists, a release made with gragas release that ships none but for lists, or why
// that can't be read. It lists and reads no bundle.
type bundlesAt struct {
	port.Bundles
	is     pluginsAt
	err    error
	lists  []string
	unread error
}

var _ heldReader = bundlesAt{}

func (b bundlesAt) at(context.Context, string) (pluginsAt, error) { return b.is, b.err }

func (b bundlesAt) ships(context.Context, pluginsAt, heldBook) (heldList, error) {
	if b.unread != nil {
		return heldList{}, b.unread
	}
	return heldList{state: listHad, files: b.lists}, nil
}

func (b bundlesAt) projectHeld(context.Context, string) (*projectHeld, error) {
	if b.err != nil || !b.is.pinned {
		return nil, b.err
	}
	return &projectHeld{books: []heldBook{{pin: pinned{rulebook: "example", version: "0.9.0"}}}}, nil
}

// TestNoHintAddsAPluginToAProject: where a folder has no plugin of a tool or a
// harness, a project that pins a release is told the upgrade, one that pins a
// folder is told whose folder a plugin is added in, and only a folder a plugin
// is added to is told the add alone.
//
// Risk: a person types a line that is refused where it was given. Planted: the
// answer of a folder of no project given to each.
func TestNoHintAddsAPluginToAProject(t *testing.T) {
	t.Parallel()
	const add = "gragas plugin add <folder>"
	for name, c := range map[string]struct {
		b port.Bundles
		// ends is how each sentence on a tool's plugin ends.
		ends         string
		reason, hint string
		advice       bool
	}{
		"a pinned release": {bundlesAt{is: pluginsAt{pinned: true}}, "; a project's plugins come with the release it pins, and one that ships it comes by `gragas upgrade`",
			"release 0.9.0 of example ships no harness plugin fixture", "gragas upgrade", false},
		"a pinned folder": {bundlesAt{is: pluginsAt{of: "book"}}, "; add one with `" + add + "`, run in the folder of the rulebook the project pins",
			"the rulebook this project pins holds no plugin fixture", "run " + add + " in the folder of the rulebook the project pins", true},
		"no project":                 {bundlesAt{}, "; install one with `" + add + "`", "no plugin fixture is installed", add, false},
		"a reader that knows no pin": {nil, "; install one with `" + add + "`", "no plugin fixture is installed", add, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := AuditPlugins{Root: "/proj", Bundles: c.b}
			read := a.none(t.Context(), "zed", noConfigRead)
			if !errors.Is(read, ErrNoPlugin) || !strings.HasSuffix(read.Error(), c.ends) {
				t.Errorf("a config not read says %q, want it to end %q", read, c.ends)
			}
			if got := countingOf(t.Context(), a, "zed", nil); got.how != nil || !strings.HasSuffix(got.why, c.ends) {
				t.Errorf("a file not counted says %q, want it to end %q", got.why, c.ends)
			}
			got, ok := errors.AsType[*apply.NotReadyError](harnessesFrom{bundles: c.b}.missing(t.Context(), "/proj", "fixture"))
			if !ok || !strings.Contains(got.Reason, c.reason) || got.Hint != c.hint || got.Advice != c.advice {
				t.Errorf("a harness not there ends %+v, want %q on %q, advice %v", got, c.reason, c.hint, c.advice)
			}
		})
	}
}

// TestAPinThatCannotBeReadGivesNoWayToAPlugin: where the pin cannot be read
// nothing says how the folder comes by a plugin, so each answer is that error
// and gives no line.
//
// Risk: a project is told to add a plugin since its pin did not parse. Planted:
// the error read as a folder of no project.
func TestAPinThatCannotBeReadGivesNoWayToAPlugin(t *testing.T) {
	t.Parallel()
	unread := errors.New("the pin is no JSON")
	b := bundlesAt{err: unread}
	a := AuditPlugins{Root: model.Root("/proj"), Bundles: b}
	for name, err := range map[string]error{
		"a config":  a.none(t.Context(), "zed", noConfigRead),
		"a count":   errors.New(countingOf(t.Context(), a, "zed", nil).why),
		"a harness": harnessesFrom{bundles: b}.missing(t.Context(), "/proj", "fixture"),
	} {
		if !strings.Contains(err.Error(), unread.Error()) || strings.Contains(err.Error(), "gragas ") || errors.Is(err, ErrNoPlugin) {
			t.Errorf("%s says %q, want what the pin says and no line", name, err)
		}
	}
}

// TestADigestGivenIsHeldToWhatIsShown: a digest is taken only where it is the
// one shown, of one plugin and of several, and one that was withheld is never
// taken, whatever is given.
//
// Risk: a plan passes under the digest of others, or an empty digest matches a
// withheld one. Planted: the withheld digest compared as it stands.
func TestADigestGivenIsHeldToWhatIsShown(t *testing.T) {
	t.Parallel()
	is, other := model.Digest("sha256:"+strings.Repeat("1", 64)), model.Digest("sha256:"+strings.Repeat("2", 64))
	one := model.PluginApproval{Name: "zed", Version: "1.0.0", Digest: is}
	hidden := one
	hidden.Digest = ""
	second := one
	second.Name = "alpha"
	rows, err := LockRows([]model.PluginApproval{second, one})
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ got, want error }{
		"one plugin's":          {HeldToDigest(one, is), nil},
		"another's":             {HeldToDigest(one, other), ErrDigestGiven},
		"none":                  {HeldToDigest(one, ""), ErrDigestGiven},
		"a withheld one":        {HeldToDigest(hidden, is), ErrApprovalHidden},
		"none, for a withheld":  {HeldToDigest(hidden, ""), ErrApprovalHidden},
		"several plugins'":      {HeldToRows([]model.PluginApproval{second, one}, rows), nil},
		"that of one of them":   {HeldToRows([]model.PluginApproval{second, one}, is), ErrRowsDigest},
		"none, for several":     {HeldToRows([]model.PluginApproval{second, one}, ""), ErrRowsDigest},
		"several, one withheld": {HeldToRows([]model.PluginApproval{second, hidden}, rows), ErrApprovalHidden},
		"one, and no plugin":    {HeldToRows(nil, rows), ErrRowsDigest},
	} {
		if !errors.Is(c.got, c.want) {
			t.Errorf("%s: got %v, want %v", name, c.got, c.want)
		}
	}
}
