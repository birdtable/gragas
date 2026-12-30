package root

import (
	"io/fs"
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// TestEveryCommandRefusesAMemberThePinDoesNotHold: over a pin with a member it
// does not hold, and a good lock beside it, init, init --places, upgrade, check
// and status say the one refusal, with the file and the line. The source is
// asked for nothing, and no file is written.
//
// Risk: a command that takes such a pin for none, and sets the project up anew
// over it, or fetches before it says why.
func TestEveryCommandRefusesAMemberThePinDoesNotHold(t *testing.T) {
	t.Parallel()
	const entry = `"name":"demo","source":"` + lineFrom + `","version":"1.0.0"`
	const top, inEntry = " is not a member of the pin: pin format 1 holds format, rulebooks and tags",
		" is not a member of a rulebook's entry: pin format 1 holds name and source, and may hold version, places, publishers and take"
	pins := map[string]struct{ pin, says string }{
		"rulebook on top":           {strings.Replace(onePin(entry, `"part:base"`), `{`, `{"rulebook":"demo",`, 1), "rulebook" + top},
		"a key":                     {onePin(entry+`,"key":"SHA256:aa"`, `"part:base"`), "key" + inEntry},
		"a content hash":            {onePin(entry+`,"content_hash":"t2:aa"`, `"part:base"`), "content_hash" + inEntry},
		"a content hash on the top": {strings.Replace(onePin(entry, `"part:base"`), `{`, `{"content_hash":"t2:aa",`, 1), "content_hash" + top},
	}
	commands := map[string][]string{
		"init":          {"init", "--kind", "project"},
		"init --apply":  {"init", "--kind", "project", "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply"},
		"init --places": {"init", "--kind", "project", "--places", "places.json", "--apply"},
		"upgrade":       {"upgrade", "--apply"},
		"switch":        {"switch", "globex", "2.0.0", "--from", globexFrom, "--content-hash", "t2:" + strings.Repeat("0", 64), "--confirm", "globex", "--apply"},
		"check":         {"check"},
		"status":        {"status"},
	}
	for held, c := range pins {
		for name, args := range commands {
			t.Run(name+", "+held, func(t *testing.T) {
				t.Parallel()
				j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
				if code := j.run(); code != exit.Done {
					t.Fatalf("init ends %d\n%s", code, j.told())
				}
				j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: c.pin, agentLockPath: j.file(agentLockPath), "places.json": `{"places":{"bus":"nats"}}` + "\n"})
				was, asked := folderFiles(t, j), countsAsks(j)
				j.p.Args = args
				code := j.run()
				if said := j.told() + sayOf(j); code == exit.Done || !strings.Contains(said, pinPath+":1: "+c.says) {
					t.Errorf("exit %d, want the pin refused, saying %q:\n%s", code, c.says, said)
				}
				if r, n := asked.releases.Load(), asked.tags.Load(); r != 0 || n != 0 {
					t.Errorf("the source was asked for %d releases and %d tags, want none", r, n)
				}
				if now := folderFiles(t, j); !maps.Equal(now, was) {
					t.Errorf("the folder holds\n%v\nwant what it held\n%v", now, was)
				}
			})
		}
	}
}

// folderFiles is each file of j's folder with its text.
func folderFiles(t *testing.T, j *journalProcess) map[string]string {
	t.Helper()
	repo, err := j.p.World.Tree.FS(j.root)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	if err := fs.WalkDir(repo, ".", func(at string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" {
				return fs.SkipDir
			}
			return nil
		}
		out[at] = j.file(at)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}
