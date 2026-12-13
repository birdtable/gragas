package root

import (
	"strings"
	"testing"

	"github.com/birdtable/go-console/shell"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// wiringOfTheGolden is the wiring of a project that names one tool, every
// command in it made by the one line maker, as a POSIX shell takes it.
func wiringOfTheGolden(t *testing.T) model.ProjectWiring {
	t.Helper()
	line := func(argv ...string) string {
		l, err := pasteLine(shell.POSIX, argv)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	return model.ProjectWiring{Schema: model.ProjectWiringSchema, Lines: []model.WiringLine{
		{Kind: model.WiringImport, Tool: "stylist", Text: "stylist-config-book/recommended", Where: "the config of stylist at /extends, as a list"},
		{Kind: model.WiringInstall, Tool: "stylist", Text: line("npm", "install", "--save-dev", "stylist-config-book@1.0.0"), Where: "a shell, run once, to get stylist"},
		{Kind: model.WiringSetting, Tool: "vetter", Text: ".gragas/presets/vetter/vetter.yml", Where: "the config of vetter at /config, as a string"},
		{Kind: model.WiringInstall, Tool: "vetter", Text: line("go", "get", "-tool", "example.com/vetter@v1.0.0"), Where: "a shell, run once, to get vetter"},
		{Kind: model.WiringHook, Tier: model.TierAgent, Text: coreapi.GuardEditLine, Where: "the agent's settings, as the hook that reads each edit"},
		{Kind: model.WiringHook, Tier: model.TierPreCommit, Text: line("gragas", "check"), Where: "the pre-commit hook"},
		{Kind: model.WiringHook, Tier: model.TierPrePush, Text: line("gragas", "check"), Where: "the pre-push hook"},
		{Kind: model.WiringCI, Text: line("gragas", "check", "--fail-on", "installed-file-differs,upgrade-owed"), Where: "one step of your CI, which ends on installed-file-differs and upgrade-owed alone"},
		{Kind: model.WiringPointer, Text: coreapi.PointerLine, Where: "AGENTS.md, as the line that points the agent at the rules"},
		{Kind: model.WiringIgnore, Text: ".gragas/state.yaml", Where: ".gitignore"},
	}}
}

// TestTheWiringBlockOfAProjectInitIsAGolden: the block init prints names every
// line a check of the project reads: the import and the install line of a
// tool, the hook per tier, the CI step, the pointer and the ignore line.
// Planted failure: a line left out, or a command that is not the line maker's.
func TestTheWiringBlockOfAProjectInitIsAGolden(t *testing.T) {
	t.Parallel()
	got := strings.Join(wiringBlock(wiringOfTheGolden(t)), "\n") + "\n"
	configtest.Golden(t, "init-wiring.golden", []byte(got))
}

// TestEveryKindAndTierOfTheWiringIsInTheGolden: the block's lines cover each
// kind and each tier the model names, so a kind added without a line breaks
// here and not in a check that reads it.
func TestEveryKindAndTierOfTheWiringIsInTheGolden(t *testing.T) {
	t.Parallel()
	w := wiringOfTheGolden(t)
	kinds, tiers := map[model.WiringKind]bool{}, map[string]bool{}
	for _, l := range w.Lines {
		kinds[l.Kind], tiers[l.Tier] = true, true
	}
	for _, k := range model.WiringKinds() {
		if !kinds[k] {
			t.Errorf("no line of kind %s", k)
		}
	}
	for _, tier := range model.WiringTiers() {
		if !tiers[tier] {
			t.Errorf("no hook of tier %s", tier)
		}
	}
}
