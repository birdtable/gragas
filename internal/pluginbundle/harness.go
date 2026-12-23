package pluginbundle

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// ErrHarness is matched by Judge's refusal of a harness plugin, beside
// port.ErrManifest, so what looks for tools can pass one over.
var ErrHarness = errors.New("a harness plugin")

// Installable is JudgeManifest for what installs a plugin of either kind,
// plugin add, approve, list and upgrade: a harness is held to JudgeHarness's
// rules as well. Nothing that runs or proves a tool asks it.
func Installable(ref model.PluginRef, b model.PluginBundle) (plugin.Manifest, error) {
	m, err := JudgeManifest(ref, b)
	if err != nil || m.Harness == nil {
		return m, err
	}
	if err := judgeHarness(ref, *m.Harness); err != nil {
		return plugin.Manifest{}, err
	}
	return m, nil
}

// JudgeHarness is the judge of a harness plugin's bundle. It holds it to what
// JudgeManifest does, the lock's digest, the name and version of its folder,
// the module's digest and no member its schema does not name, so none asks
// for a program, a grant or a config read; to no feature, since each there is
// serves a tool; and to a hook that runs a saved query and nothing else. A
// bundle of a tool is refused.
func JudgeHarness(ref model.PluginRef, b model.PluginBundle) (plugin.Harness, error) {
	m, err := Installable(ref, b)
	if err != nil {
		return plugin.Harness{}, err
	}
	if m.Harness == nil {
		return plugin.Harness{}, fmt.Errorf("%w: %s of %s %s is of a tool's plugin, not a harness's", port.ErrManifest, ManifestFile, plugin.Shown(ref.Name), plugin.Shown(ref.Version))
	}
	return *m.Harness, nil
}

// judgeHarness is what a harness's manifest is held to beyond JudgeManifest.
func judgeHarness(ref model.PluginRef, h plugin.Harness) error {
	who := plugin.Shown(ref.Name) + " " + plugin.Shown(ref.Version)
	if len(h.Needs) > 0 {
		return fmt.Errorf("%w: the harness plugin %s needs %s, and a harness plugin takes no feature", port.ErrFeature, who, plugin.Shown(strings.Join(h.Needs, ", ")))
	}
	// a harness gives its hook and its file pattern together or neither
	hook := h.Harness.Hook
	places := []string{h.Harness.Folder, h.Harness.Index}
	if hook != nil {
		if err := hookLine(who, hook.Argv); err != nil {
			return err
		}
		places = append(places, hook.File)
	}
	if !strings.HasSuffix(h.Harness.Index, ".md") && !strings.HasSuffix(h.Harness.Index, ".mdc") {
		return fmt.Errorf("%w: the index of the harness plugin %s is %s, and an index ends in .md or .mdc", port.ErrManifest, who, plugin.Shown(h.Harness.Index))
	}
	for _, place := range places {
		for step := range strings.SplitSeq(place, "/") {
			if model.DeviceName(step) {
				return fmt.Errorf("%w: the harness plugin %s names %s, and %s is a device's name on Windows", port.ErrManifest, who, plugin.Shown(place), plugin.Shown(step))
			}
		}
	}
	if hook == nil {
		return nil
	}
	if oneOverTheOther(h.Harness.Folder+"/"+h.Harness.Index, hook.File) {
		return fmt.Errorf("%w: the harness plugin %s has its index where its hook stands, at %s, and gragas writes the one and never the other", port.ErrManifest, who, plugin.Shown(hook.File))
	}
	return hookFile(who, hook.File)
}

// hookLine holds a hook's line to a saved query run by gragas.
func hookLine(who string, argv []string) error {
	if len(argv) < 2 || argv[0] != "gragas" || argv[1] != "query" {
		return fmt.Errorf("%w: the hook of the harness plugin %s does not start with gragas query, and a hook runs a saved query and nothing else", port.ErrManifest, who)
	}
	return hookWords(who, argv[2:])
}

// oneOverTheOther says that two paths below one root name the same file, or
// that one of them is a folder the other lies in, by model.SameName at each
// step.
func oneOverTheOther(a, b string) bool {
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	for i := range min(len(as), len(bs)) {
		if !model.SameName(as[i], bs[i]) {
			return false
		}
	}
	return true
}

// hookWords is the closed form of a hook's words after gragas query: the saved
// query, the file by its flag, each once, and the flags that only shape how the
// answer is printed. A harness runs the line in a shell; the manifest's schema
// holds the characters of a word, and this holds what the words say.
func hookWords(who string, words []string) error {
	queries, files, hooks := 0, 0, 0
	for i := 0; i < len(words); i++ {
		next := ""
		if i+1 < len(words) {
			next = words[i+1]
		}
		switch word := words[i]; {
		case word == "{query}":
			queries++
		case word == "--file" && next == "{file}":
			files, i = files+1, i+1
		case word == "--hook":
			hooks++
		case word == "--json":
		case word == "--size-guard" && sizeGuard(next):
			i++
		default:
			return fmt.Errorf("%w: the hook of the harness plugin %s says %s, and after gragas query it takes only {query}, --file {file}, --hook, --json and --size-guard N, a number from 1 to 2147483647", port.ErrManifest, who, plugin.Shown(word))
		}
	}
	for _, mark := range []struct {
		word string
		n    int
	}{{"{query}", queries}, {"--file {file}", files}, {"--hook", hooks}} {
		if mark.n != 1 {
			return fmt.Errorf("%w: the hook of the harness plugin %s names %s %d times, and it stands there once", port.ErrManifest, who, mark.word, mark.n)
		}
	}
	return nil
}

// sizeGuard says that s is a size guard query takes on every system: digits
// for a number from 1 to what an int32 holds. query ends any other as a wrong
// call, which a harness may read as a refusal of the edit.
func sizeGuard(s string) bool {
	n, err := strconv.ParseInt(s, 10, 32)
	return err == nil && n > 0 && strings.Trim(s, "0123456789") == ""
}

// hookRefused are the folders no hook's file lies in, at any step: those of
// git, of Mercurial, of a CI and of what runs a hook by itself, and those
// gragas writes.
func hookRefused() []string {
	return []string{
		".git", ".github", ".gragas", ".husky", ".githooks", ".hg", ".circleci", ".forgejo", ".gitea", ".buildkite",
		"plugins", "bindings", "proposals", "translations", "rulemap", "pairs", "checkers", "presets",
	}
}

// hookFile refuses the settings file of a hook where the line a person pastes
// would run elsewhere or gragas writes.
func hookFile(who, file string) error {
	for step := range strings.SplitSeq(file, "/") {
		refused := strings.HasSuffix(step, ".")
		for _, dir := range hookRefused() {
			refused = refused || strings.EqualFold(step, dir)
		}
		if refused {
			return fmt.Errorf("%w: the hook of the harness plugin %s stands in %s, and nothing below %s is a place for one", port.ErrManifest, who, plugin.Shown(file), plugin.Shown(step))
		}
	}
	return nil
}
