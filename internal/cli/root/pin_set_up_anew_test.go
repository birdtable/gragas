package root

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// unlistedPin is a pin of format 1 with no rulebooks member, of the release
// 1.0.0 at source.
func unlistedPin(source string) string {
	return `{"format":1,"rulebook":"demo","source":"` + source + `","tags":["part:base"],"version":"1.0.0"}` + "\n"
}

// anewInit is the line project.PinAnew's words come to for unlistedPin and hash.
func anewInit(hash string) []string {
	return []string{"init", "--kind", "project", "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--content-hash", hash, "--apply"}
}

// anewProject is a project set up on release 1.0.0, whose pin and lock are then
// pin and a lock of format 3, with more beside them. It answers the lock init
// made and the release's fingerprint too.
func anewProject(t *testing.T, pin string, more map[string]string) (j *journalProcess, lock, hash string) {
	t.Helper()
	j, hash = releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	lock = j.file(agentLockPath)
	older := lock
	for _, r := range [][2]string{
		{`"format":5`, `"format":3`},
		{`"gragas":{"sums":{"darwin_arm64":"","linux_amd64":"","linux_arm64":"","windows_amd64":""},"version":""},`, ""},
	} {
		if strings.Count(older, r[0]) != 1 {
			t.Fatalf("the lock holds %q %d times, want once:\n%s", r[0], strings.Count(older, r[0]), older)
		}
		older = strings.Replace(older, r[0], r[1], 1)
	}
	files := map[string]string{".git": "gitdir: x\n", pinPath: pin, agentLockPath: older, "places.json": `{"places":{"bus":"nats"}}` + "\n"}
	maps.Copy(files, more)
	j.sc.out.Seed(".", files)
	w := j.sc.out
	w.SeedBundles(string(j.root), nil)
	ports := w.Ports()
	j.p.World.Bundles = coreapi.NewPinnedBundles(coreapi.PinnedSource{
		Own: ports.Bundles, Ports: ports, Cache: config.ReleasesDir(j.p.Config.CacheDir),
		Readers: func() (port.Readers, error) { return port.Readers{Medium: ports.Medium, Remote: ports.Remote}, nil },
		PinFile: config.PinFile, Lock: agentLockPath, Say: func(word string) string { return word },
	})
	return j, lock, hash
}

// folderMember is the member the way out words for a pin that follows a folder.
const folderMember = `"rulebooks": [{"name": "the rulebook", "source": "the folder"}]`

// wayOut is the next step check gives over unlistedPin. Every command's is held
// to it, and core/api holds check's to project.PinAnew.
func wayOut(t *testing.T) string {
	t.Helper()
	j, _, _ := anewProject(t, unlistedPin(lineFrom), nil)
	var out strings.Builder
	j.p.Stdout, j.p.Args = &out, []string{"check", "--json"}
	j.run()
	var r coreapi.Result
	if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
		t.Fatalf("%v in:\n%s", err, out.String())
	}
	if !strings.HasPrefix(r.Next, "set the project up anew, in this order. 1: note ") || !strings.Contains(r.Next, folderMember) {
		t.Fatalf("check's next step is %q, want the way that sets the project up anew", r.Next)
	}
	return r.Next
}

// overUnlisted are the commands that read a project's pin or its lock.
func overUnlisted() map[string][]string {
	return map[string][]string{
		"check":               {"check"},
		"check --ci":          {"check", "--ci"},
		"status":              {"status"},
		"init":                {"init", "--kind", "project"},
		"init, every flag":    anewInit("t2:" + strings.Repeat("0", 64)),
		"init --places":       {"init", "--kind", "project", "--places", "places.json", "--apply"},
		"init --publisher":    {"init", "--kind", "project", "--publisher", "someone", "--apply"},
		"init --agents":       {"init", "--agents", "helper", "--apply"},
		"init --no-agents":    {"init", "--no-agents", "helper", "--apply"},
		"upgrade":             {"upgrade", "--apply"},
		"switch":              {"switch", "globex", "2.0.0", "--from", globexFrom, "--content-hash", "t2:" + strings.Repeat("0", 64), "--confirm", "globex", "--apply"},
		"fetch":               {"fetch", "--apply"},
		"preset":              {"preset", "--apply"},
		"explain":             {"explain", "std.errors.2"},
		"tools":               {"tools"},
		"query":               {"query", "select 1"},
		"approve --from-lock": {"plugin", "approve", "--from-lock"},
	}
}

// TestAPinWithNoRulebooksEndsOnOneWayOut: over such a pin beside a lock of
// format 3, each command that reads either ends not ready on the one way out,
// at the pin, and never on the lock's alone. The source is asked for nothing
// and no file is written. The way out names what to note and quotes nothing of
// the pin: no part of a login in its source is said, on the screen or in --json.
//
// Risk: two refusals one after the other: the lock taken away, then an init that
// refuses the pin. Planted failure: "edit .gragas/pin.json:1" for a next line.
func TestAPinWithNoRulebooksEndsOnOneWayOut(t *testing.T) {
	t.Parallel()
	const login = "https://pat:hunter2@example.test/demo.git"
	way := wayOut(t)
	for name, args := range overUnlisted() {
		for how, more := range map[string][]string{"screen": nil, "json": {"--json"}} {
			t.Run(name+"/"+how, func(t *testing.T) {
				t.Parallel()
				j, _, _ := anewProject(t, unlistedPin(login), nil)
				was, asked, told, shown := folderFiles(t, j), countsAsks(j), len(j.told()), len(sayOf(j))
				var out strings.Builder
				if how == "json" {
					j.p.Stdout = &out
				}
				j.p.Args = append(slices.Clone(args), more...)
				code := j.run()
				said := j.told()[told:] + sayOf(j)[shown:] + out.String()
				if how == "json" {
					var r coreapi.Result
					if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
						t.Fatalf("%v in:\n%s", err, said)
					}
					if r.Next != way || r.Ended != string(model.NotReady) {
						t.Errorf("--json ends %q, next %q", r.Ended, r.Next)
					}
				}
				if code != exit.NotReady || !strings.Contains(said, pinPath+":1: has no rulebooks member: the pin holds format, rulebooks and tags") {
					t.Errorf("exit %d, want the pin refused for its missing member:\n%s", code, said)
				}
				if how == "screen" && !strings.Contains(said, way) {
					t.Errorf("the way out is not said:\n%s", said)
				}
				for _, no := range []string{"take .gragas/lock.json away", "edit " + pinPath, "the lock is of format"} {
					if strings.Contains(said, no) {
						t.Errorf("it says %q too:\n%s", no, said)
					}
				}
				for _, secret := range []string{"hunter2", "pat:", "example.test"} {
					if strings.Contains(said, secret) {
						t.Errorf("it says %q of the refused pin:\n%s", secret, said)
					}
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

// TestAChangedPlacedFileHidesNoWayOutOfAPin: over a pin with no rulebooks member
// beside a placed file someone changed, init ends on the way out of the pin.
//
// Risk: it names preset --fresh, which refuses the same pin.
func TestAChangedPlacedFileHidesNoWayOutOfAPin(t *testing.T) {
	t.Parallel()
	const placed, none = ".gragas/presets/helper/a.conf", `"tools":[]`
	j, lock, _ := anewProject(t, unlistedPin(lineFrom), nil)
	if strings.Count(lock, none) != 1 {
		t.Fatalf("the lock holds %q %d times, want once:\n%s", none, strings.Count(lock, none), lock)
	}
	lock = strings.Replace(lock, none, `"tools":[{"digest":"sha256:`+strings.Repeat("0", 64)+`","path":"`+placed+`"}]`, 1)
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: unlistedPin(lineFrom), agentLockPath: lock, placed: "mine\n"})
	told, shown := len(j.told()), len(sayOf(j))
	j.p.Args = []string{"init", "--kind", "project"}
	code := j.run()
	said := j.told()[told:] + sayOf(j)[shown:]
	if way := wayOut(t); code != exit.NotReady || !strings.Contains(said, way) || strings.Contains(said, "preset --fresh") {
		t.Errorf("exit %d, want not ready on the way out of the pin alone:\n%s", code, said)
	}
}

// takenAway is j without its pin and its lock.
func takenAway(t *testing.T, j *journalProcess) {
	t.Helper()
	for _, file := range []string{pinPath, agentLockPath} {
		if err := j.p.World.Writer.Remove(j.root, file); err != nil {
			t.Fatal(err)
		}
	}
}

// TestTheWayOutOfAPinWithNoRulebooksEndsInAGreenCheck follows project.PinAnew:
// both files away, and the init it words, with the fingerprint the lock held.
// It ends done in the lock a new project of that release has, each other file of
// the project stays as it was but the history, which gains its line, and check
// ends done. A state file of an earlier day beside them ends the same way, and
// keeps its list of another source. Over a tag moved since, the same line is
// refused by the hash and writes nothing.
//
// Risk: a way out that ends in a third refusal, on the state file of this
// machine for one, or that takes the release a moved tag names now.
func TestTheWayOutOfAPinWithNoRulebooksEndsInAGreenCheck(t *testing.T) {
	t.Parallel()
	j, lock, hash := anewProject(t, unlistedPin(lineFrom), nil)
	if !strings.Contains(j.file(agentLockPath), `"fingerprint":"`+hash+`"`) {
		t.Fatalf("the lock does not hold the fingerprint %s:\n%s", hash, j.file(agentLockPath))
	}
	takenAway(t, j)
	// check opens a folder of the machine's own, and asks git for the files
	j.sc.out.Seed(filepath.FromSlash("/"), map[string]string{})
	j.sc.out.SeedRepo(j.root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}, Bases: noBaseRef()})
	was := folderFiles(t, j)
	endsGreen := func(t *testing.T) {
		t.Helper()
		j.p.Args = anewInit(hash)
		if code := j.run(); code != exit.Done || j.file(agentLockPath) != lock {
			t.Fatalf("exit %d, want the lock %s\nand not %s\n%s", code, lock, j.file(agentLockPath), j.told())
		}
		for file, text := range was {
			if now := j.file(file); now != text && !strings.HasPrefix(now, text) {
				t.Errorf("%s holds\n%s\nwant what it held first\n%s", file, now, text)
			}
		}
		j.p.Args = []string{"check"}
		if code := j.run(); code != exit.Done {
			t.Errorf("check ends %d\n%s%s", code, j.told(), sayOf(j))
		}
	}
	endsGreen(t)
	takenAway(t, j)
	const statePath, other = ".gragas/state.json", `{"read":"2026-01-02","releases":["0.1.0"],"source":"https://example.test/other.git"}`
	if err := j.p.World.Writer.Replace(j.root, statePath, []byte(`{"format":2,"withdrawn":[`+other+`]}`+"\n")); err != nil {
		t.Fatal(err)
	}
	endsGreen(t)
	if now := j.file(statePath); !strings.Contains(now, other) || !strings.Contains(now, lineFrom) {
		t.Errorf("the state file holds\n%s\nwant the other source's list as it was, and this one's", now)
	}

	moved, movedHash := releasedInit(t, map[string]string{"changelog.json": "{}\n"})
	if movedHash == hash {
		t.Fatal("the moved tag holds the same release")
	}
	moved.sc.out.Seed(".", was)
	was = folderFiles(t, moved)
	moved.p.Args = anewInit(hash)
	if code := moved.run(); code != exit.Refused || moved.sc.closing() != model.Refused || !strings.Contains(moved.told(), "hash-mismatch") {
		t.Errorf("over a tag moved the line ends %d, want it refused by the hash\n%s", code, moved.told())
	}
	if now := folderFiles(t, moved); !maps.Equal(now, was) {
		t.Errorf("a refused init wrote: the folder holds\n%v\nwant\n%v", now, was)
	}
}

// TestAPinOfAFolderIsWrittenAnewByHand follows the last words of
// project.PinAnew: over a pin with no rulebooks and no version, the lock goes and
// the pin holds format, tags and the member as the words give it, with the
// project's own name and folder in it, and the places in that object if it had
// them. check then ends done.
//
// Risk: a member the words give in part, so the pin is refused once more, or
// places the project named and the new pin cannot hold.
func TestAPinOfAFolderIsWrittenAnewByHand(t *testing.T) {
	t.Parallel()
	for name, places := range map[string]string{"no places": "", "places": `"places": {"views": ["a/**"]}`} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			folderAnew(t, places)
		})
	}
}

// folderAnew writes the pin of a folder anew, with the member places, "" for
// none, and holds check to it.
func folderAnew(t *testing.T, places string) {
	t.Helper()
	had := ""
	if places != "" {
		had = places + ","
	}
	j, lock, _ := anewProject(t, `{"format":1,`+had+`"rulebook":"demo","source":"book","tags":["part:base"]}`+"\n", nil)
	w := j.sc.out
	got, err := w.Ports().Medium.Held(t.Context(), lineFrom, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	held := folderFiles(t, j)
	for at, text := range lockedFiles(t, w, got.Root, lock) {
		// a rulebook that is a folder of the repository is held to the words too
		held["book/"+at] = strings.ReplaceAll(text, "is handled", "names its cause")
	}
	// the book knows one place, as its tables would say
	w.ReadBooks(coreapi.LoadQueries(), func(data []byte) (model.Book, bool) {
		var file struct{ Book *model.Book }
		if json.Unmarshal(data, &file) != nil || file.Book == nil {
			return model.Book{}, false
		}
		file.Book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Line: "where the views lie", Example: `["a/**"]`}}
		return *file.Book, true
	})
	w.Seed(".", held)
	w.Seed(filepath.FromSlash("/"), map[string]string{})
	w.SeedBundles("book", nil)
	w.SeedRepo(j.root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}, Bases: noBaseRef()})
	j.p.Args = []string{"check"}
	if code := j.run(); code != exit.NotReady || !strings.Contains(j.told()+sayOf(j), folderMember) {
		t.Fatalf("exit %d, want the member said\n%s%s", code, j.told(), sayOf(j))
	}
	takenAway(t, j)
	member := folderMember
	for _, r := range [][2]string{{"the rulebook", "demo"}, {"the folder", "book"}} {
		if strings.Count(member, r[0]) != 1 {
			t.Fatalf("the member holds %q %d times, want once: %s", r[0], strings.Count(member, r[0]), member)
		}
		member = strings.Replace(member, r[0], r[1], 1)
	}
	if places != "" {
		member = strings.Replace(member, "}]", ", "+places+"}]", 1)
	}
	held = folderFiles(t, j)
	held[pinPath] = `{"format": 1, ` + member + `, "tags": ["part:base"]}` + "\n"
	w.Seed(".", held)
	told, shown := len(j.told()), len(sayOf(j))
	if code := j.run(); code != exit.Done {
		t.Errorf("check ends %d\n%s%s", code, j.told()[told:], sayOf(j)[shown:])
	}
}

// TestTheWayOutNamesFlagsInitHas holds each flag project.PinAnew names to init's.
func TestTheWayOutNamesFlagsInitHas(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile("init.go")
	if err != nil {
		t.Fatal(err)
	}
	named := 0
	for word := range strings.FieldsSeq(wayOut(t)) {
		if flag, ok := strings.CutPrefix(strings.TrimRight(word, ",.:"), "--"); ok {
			named++
			if !strings.Contains(string(source), `"`+flag+`"`) {
				t.Errorf("init has no --%s", flag)
			}
		}
	}
	if named < 9 {
		t.Errorf("the way out names %d flags, want each that answers for the pin", named)
	}
}

// TestTheWayOutCountsNoPluginAsApproved: the history a project keeps is no yes
// of this machine. Where the release ships a plugin this machine has not
// approved, the init of project.PinAnew ends not ready on that approval's line
// and writes nothing.
//
// Risk: a project set up anew takes a plugin for approved by a file beside it.
func TestTheWayOutCountsNoPluginAsApproved(t *testing.T) {
	t.Parallel()
	const history = ".gragas/history.jsonl"
	before, _, _ := anewProject(t, unlistedPin(lineFrom), nil)
	j, hash := releasedInit(t, shippedPlugins(t, []string{"standin@1.0.0"}, false))
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", history: before.file(history)})
	was := folderFiles(t, j)
	j.p.Args = anewInit(hash)
	if code := j.run(); code != exit.NotReady || !strings.Contains(j.told(), "has 1 plugin not approved on this machine") || !strings.Contains(j.told(), "gragas plugin approve --from "+lineFrom) {
		t.Errorf("exit %d, want not ready on the approval\n%s", code, j.told())
	}
	if now := folderFiles(t, j); !maps.Equal(now, was) {
		t.Errorf("the folder holds\n%v\nwant what it held\n%v", now, was)
	}
}

// TestALockOfTheFormBeforeIsSetUpAnew: over a lock of format 4 check ends not
// ready naming the lock's form and the way out, and that way works where it
// stands: with the lock taken away, init makes it from the release the pin
// names, the same bytes as before.
//
// Risk: a person told to run a command that refuses over what the lock left.
// Planted failure: init refusing a project whose lock is taken away.
func TestALockOfTheFormBeforeIsSetUpAnew(t *testing.T) {
	t.Parallel()
	line := applyLine(t, unlockedInit(t, nil))
	made := unlockedInit(t, nil, line...)
	if code := made.run(); code != exit.Done {
		t.Fatalf("the lock is not made: exit %d\n%s", code, made.told())
	}
	pin, lock := made.file(pinPath), made.file(agentLockPath)
	older := strings.Replace(lock, `"format":5`, `"format":4`, 1)

	j := unlockedInit(t, nil)
	j.p.Args = []string{"check"}
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: pin, agentLockPath: older})
	code := j.run()
	if said := j.told() + sayOf(j); code != exit.NotReady || !strings.Contains(said, "the lock is of format 4") || !strings.Contains(said, "take .gragas/lock.json away and run gragas init") || !strings.Contains(inOneLine(said), "run gragas init --agents") {
		t.Errorf("check: exit %d, want not ready naming the form and the way out\n%s", code, said)
	}

	anew := unlockedInit(t, nil, line...)
	anew.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: pin})
	if code := anew.run(); code != exit.Done {
		t.Fatalf("init with the lock taken away: exit %d\n%s", code, anew.told()+sayOf(anew))
	}
	if got := anew.file(agentLockPath); got != lock || anew.file(pinPath) != pin {
		t.Errorf("init made the lock %s, want %s", got, lock)
	}
}
