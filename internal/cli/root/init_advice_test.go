package root

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// changedFile is a Tree where the file at reads with a line more than the
// release was held to, once it was read sound times as it is.
type changedFile struct {
	port.Tree
	at    string
	sound *int
}

func (c changedFile) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	data, err := c.Tree.ReadWithin(root, p, limit, names)
	if p != c.at || err != nil {
		return data, err
	}
	if *c.sound--; *c.sound < 0 {
		data = append(data, '\n')
	}
	return data, err
}

// changedPreset is preset --apply in a project whose release changes under it
// once its file was read sound times.
func changedPreset(t *testing.T, sound int) *journalProcess {
	t.Helper()
	j := presetOwn(t, nil)
	j.sc.out.ShipsBuilds(string(j.root), presetShipped())
	j.p.World.Tree = changedFile{j.p.World.Tree, "presets/" + presetNamed + "/standin.conf", &sound}
	j.p.Args = []string{"preset", "--apply"}
	return j
}

// TestARefusalSaysWhetherItsHintIsAdvice: advice of a refusal of init or of
// preset keeps its words with a listed name hidden, whether the run stops before
// its plan or in it, and a line to type that holds one gives way to the help. A line within
// an advice gives way by itself. With no list, or another name on it, each is
// said whole.
//
// Risk: advice lost with a name, or a line with <name> in it given as the one
// to type.
func TestARefusalSaysWhetherItsHintIsAdvice(t *testing.T) {
	t.Parallel()
	const placed = ".gragas/presets/" + presetNamed + "/standin.conf"
	asked := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base", "--apply"}
	const line, mend = "gragas init --kind project", "ask the maintainer of demo to mend release 1.0.0"
	for name, c := range map[string]struct {
		made func(t *testing.T) *journalProcess
		code int
		// says is the hint with no list, hidden the one with demo listed
		says, hidden string
		// worded is the hint with demo, "away" and "mend" listed, words of the advice
		worded string
	}{
		"advice, before the plan": {func(t *testing.T) *journalProcess {
			t.Helper()
			j := unlockedInit(t, nil, "--apply")
			_, hash := releasedInit(t, nil)
			j.sc.out.Seed(".", map[string]string{pinPath: strings.Replace(j.file(pinPath), hash, "t2:"+strings.Repeat("0", 64), 1)})
			return j
		}, exit.Refused, "hold .gragas/pin.json: content_hash to the content hash the project's maintainer gives for demo 1.0.0", "maintainer gives for <name> 1.0.0", ""},
		"advice of preset, before the plan": {func(t *testing.T) *journalProcess {
			t.Helper()
			return changedPreset(t, 0)
		}, exit.Refused, mend, "ask the maintainer of <name> to mend release 1.0.0", "ask the maintainer of <name> to <name> release 1.0.0"},
		"advice of preset, once it compared": {func(t *testing.T) *journalProcess {
			t.Helper()
			return changedPreset(t, 1)
		}, exit.Refused, mend, "ask the maintainer of <name> to mend release 1.0.0", "ask the maintainer of <name> to <name> release 1.0.0"},
		"advice, in the plan": {func(t *testing.T) *journalProcess {
			t.Helper()
			j, _ := releasedInit(t, nil, append([]string{"--content-hash", "t2:" + strings.Repeat("0", 64)}, asked...)...)
			return j
		}, exit.Refused, "ask the maintainer of demo for the content hash", "ask the maintainer of <name> for the content hash", ""},
		"advice with a line in it": {func(t *testing.T) *journalProcess {
			t.Helper()
			j, _ := releasedInit(t, presetShipped(), asked...)
			j.sc.out.ShipsBuilds(string(j.root), presetShipped())
			j.sc.out.Seed(".", map[string]string{placed: "mine\n"})
			return j
		}, exit.Refused, "take the release's, then type " + line, "move " + placed + " away, or delete it to take the release's, then type gragas init --help",
			"move " + placed + " <name>, or delete it to take the release's, then type gragas init --help"},
		"a line": {func(t *testing.T) *journalProcess {
			t.Helper()
			j, _ := releasedInit(t, presetShipped(), asked...)
			j.sc.out.ShipsBuilds(string(j.root), presetShipped())
			j.p.World.Tree = changedFile{j.p.World.Tree, "presets/" + presetNamed + "/standin.conf", new(int)}
			return j
		}, exit.Refused, "\n" + line, "\ngragas init --help", ""},
	} {
		for under, l := range map[string]struct{ list, says string }{
			"no list": {"", c.says}, "another name": {"quuxzorb\n", c.says}, "its name": {"demo\n", c.hidden}, "its whole name": {"^demo$\n", c.hidden},
			"a word of it": {"demo\naway\nmend\n", c.worded},
		} {
			if l.says == "" {
				continue
			}
			t.Run(name+", "+under, func(t *testing.T) {
				t.Parallel()
				j := c.made(t)
				if l.list != "" {
					j.p.Config.NamesFile = filepath.Join(t.TempDir(), "names")
					j.sc.out.SeedOutside(j.p.Config.NamesFile, l.list)
				}
				code := j.run()
				said := j.told() + sayOf(j)
				if code != c.code || !strings.Contains(said, l.says) || strings.Contains(said, "--rulebook <name>") {
					t.Errorf("exit %d, want %d and %q\n%s", code, c.code, l.says, said)
				}
				if l.says == c.says && strings.Contains(said, "<name>") {
					t.Errorf("a name is hidden that no list holds\n%s", said)
				}
				if name != "a line" && strings.Contains(said, "is not given") {
					t.Errorf("the advice gave way\n%s", said)
				}
			})
		}
	}
}
