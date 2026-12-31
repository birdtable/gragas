package coreapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// shipsHarness adds the harness fixture 1.0.0 to a release's files.
func shipsHarness(tree map[string]string) {
	tree["plugins/fixture/1.0.0/plugin.json"] = string(harnessManifest("fixture", "1.0.0"))
	tree["plugins/fixture/1.0.0/plugin.wasm"] = string(listWasm())
}

// optInSeveral approves the harness fixture on this machine and opts the
// project in to it.
func (s severalProject) optInSeveral(t *testing.T) {
	t.Helper()
	s.installs(t, "1.0.0", listWasm())
	s.optsIn(t, "opt-in")
}

// optsIn runs the opt-in to the harness fixture.
func (s severalProject) optsIn(t *testing.T, run string) {
	t.Helper()
	s.optsInOn(t, s.served(), run)
}

// optsInOn is optsIn over the ports p.
func (s severalProject) optsInOn(t *testing.T, p port.Ports, run string) {
	t.Helper()
	in := coreapi.AgentsIn(t.Context(), p, s.root, []string{"fixture"}, manifested(s.w))
	done := in(coreapi.Lines{Command: "gragas init --agents fixture", Applies: "gragas init --agents fixture --apply", Who: testWho}, run, "v0.0.0-test").Apply(t.Context(), "")
	if done.Word != model.Done {
		t.Fatalf("the opt-in ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
	}
}

// installs has this machine approve the harness fixture at version over module.
func (s severalProject) installs(t *testing.T, version string, module []byte) {
	t.Helper()
	sum := pluginbundle.BundleOf([]model.File{{Path: "plugin.json", Data: harnessManifestOver("fixture", version, module)}, {Path: "plugin.wasm", Data: module}}).Read
	if err := s.w.Ports().Trust.Approve(t.Context(), model.Approval{Digest: sum, Ref: "fixture@" + version, Grants: sum}); err != nil {
		t.Fatal(err)
	}
}

// agentTables answers the queries the files for agents are built from: a row
// of the index for each rule in the files loaded, the rules taken nowhere from
// the rows of rule_answers loaded, and nothing of any other. So a file says
// which releases it was built from. seen, where given, gathers each answer of
// the rules taken nowhere, which says by which pin the facts were loaded.
type agentTables struct {
	port.Store
	seen *[]string
}

func (s agentTables) Load(ctx context.Context, tables []contract.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	book, err := s.Store.Load(ctx, tables, checks, definitions, files)
	if err != nil {
		return nil, err
	}
	var rows [][]any
	taken := map[string]bool{}
	for _, f := range files {
		for _, m := range statement.FindAllSubmatch(f.Data, -1) {
			rows = append(rows, []any{"demo", "base", "", "", "", fmt.Sprintf("go.style.%d", len(rows)+1), string(m[1]), ""})
		}
		if f.Name != "rule_answers.jsonl" {
			continue
		}
		for line := range strings.Lines(string(f.Data)) {
			var row struct {
				ID      string `json:"rule_id"`
				Verdict string `json:"verdict"`
			}
			if err := json.Unmarshal([]byte(line), &row); err != nil {
				return nil, err
			}
			taken[row.ID] = taken[row.ID] || row.Verdict != "left_out" && row.Verdict != "not_taken"
		}
	}
	var none []string
	for _, id := range slices.Sorted(maps.Keys(taken)) {
		if !taken[id] {
			none = append(none, id)
		}
	}
	return agentBook{book, rows, none, s.seen}, nil
}

type agentBook struct {
	port.Rulebook
	rows [][]any
	none []string
	seen *[]string
}

func (b agentBook) Select(ctx context.Context, query string, params ...any) (model.StoreRows, error) {
	switch {
	case strings.Contains(query, "AS docs_url FROM rule_file_groups"):
		return model.StoreRows{Columns: []string{"rulebook", "part", "tags", "excluded", "patterns", "rule_id", "statement", "page"}, Rows: b.rows}, nil
	case strings.Contains(query, "HAVING bool_and(verdict IN"):
		if b.seen != nil {
			*b.seen = append(*b.seen, strings.Join(b.none, " "))
		}
		var out [][]any
		for _, id := range b.none {
			out = append(out, []any{id})
		}
		return model.StoreRows{Columns: []string{"rule_id"}, Rows: out}, nil
	case slices.Contains(agentAsks(), query), slices.Contains(savedQueries("agent-index", "review-rules"), query):
		return model.StoreRows{}, nil
	}
	return b.Rulebook.Select(ctx, query, params...)
}

var statement = regexp.MustCompile(`"statement": ?"([^"]*)"`)

// savedQueries is the text of each shipped query of names.
func savedQueries(names ...string) []string {
	data, err := os.ReadFile("../../host/assets/queries/saved_queries.jsonl")
	if err != nil {
		panic(err)
	}
	var out []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		var q struct{ Name, SQL string }
		if err := json.Unmarshal([]byte(line), &q); err != nil {
			panic(err)
		}
		if slices.Contains(names, q.Name) {
			out = append(out, strings.TrimSpace(q.SQL))
		}
	}
	return out
}

// agentAsks are the other queries of the files for agents, answered with no
// row.
func agentAsks() []string {
	return []string{
		"SELECT matcher_id, tag_id, matcher_kind, pattern, name FROM tag_matchers ORDER BY matcher_id",
		"SELECT dimension_id, when_missing FROM dimensions ORDER BY dimension_id",
		"SELECT dimension_id, tag_id FROM tags ORDER BY tag_id",
		"SELECT DISTINCT unnest(files) AS pattern FROM rules ORDER BY pattern",
		"SELECT rule_id, unnest(files) FROM rules",
		"SELECT other_rulebook FROM rulebook_base UNION ALL SELECT other_rulebook FROM rulebook_bases ORDER BY 1",
		"SELECT other_rulebook FROM rulebook_base WHERE NOT EXISTS (SELECT 1 FROM rulebook_bases) ORDER BY other_rulebook",
		"SELECT agents_max_file_bytes FROM rulebook",
		"SELECT part, tags, excluded, patterns, rule_id FROM rule_file_groups ORDER BY part, tags, excluded, rule_id",
	}
}

// manifested is severalAsk with the manifest of the files written.
func manifested(w *porttest.World) coreapi.ProjectAsk {
	a := severalAsk(w)
	a.Files.Manifest = ".gragas/manifest.json"
	return a
}

// shippedAssets is the world's assets with the shipped queries.
type shippedAssets struct{ port.Assets }

func (s shippedAssets) Read(name string) ([]byte, error) {
	if strings.HasPrefix(name, "queries/") {
		return os.ReadFile("../../host/assets/" + name)
	}
	return s.Assets.Read(name)
}

// served is the world's ports with the program's own reader of a pinned
// project's plugins and the tables above.
func (s severalProject) served() port.Ports {
	p := s.w.Ports()
	p.Bundles = coreapi.NewPinnedBundles(coreapi.PinnedSource{
		Own: &porttest.Bundles{}, Ports: p, Readers: func() (port.Readers, error) { return port.Readers{Medium: p.Medium, Remote: p.Remote}, nil },
		Cache: releasesCache, PinFile: ".gragas/pin.json", Lock: ".gragas/lock.json",
	})
	p.Store = agentTables{Store: p.Store}
	p.Assets = shippedAssets{p.Assets}
	return p
}

// harnessManifestOver is harnessManifest of name at version over module.
func harnessManifestOver(name, version string, module []byte) []byte {
	return []byte(strings.Replace(string(harnessManifest(name, version)), digest.Prefixed(listWasm()), digest.Prefixed(module), 1))
}

// shipsHarnessAt adds the harness fixture at version, over module, to a
// release's files.
func shipsHarnessAt(tree map[string]string, version string, module []byte) {
	tree["plugins/fixture/"+version+"/plugin.json"] = string(harnessManifestOver("fixture", version, module))
	tree["plugins/fixture/"+version+"/plugin.wasm"] = string(module)
}

// agentsHeld holds the files for agents to the rules in texts, the lock's rows
// to the harness in the rows of those ships says, check to no finding and to
// the files judged, the approval of the lock to every plugin, and the opt-in
// run again to no refusal.
func (s severalProject) agentsHeld(t *testing.T, ships []bool, texts ...string) {
	t.Helper()
	lock := s.lock(t)
	var files strings.Builder
	for _, f := range lock.Written {
		files.WriteString(mustFile(t, s.w, s.root, f.Path))
	}
	for _, text := range texts {
		if !strings.Contains(files.String(), text) {
			t.Errorf("the files for agents lack %q:\n%s", text, files.String())
		}
	}
	var listed []model.LockPlugin
	for i, row := range lock.Rulebooks {
		at := slices.IndexFunc(row.Plugins, func(p model.LockPlugin) bool { return p.Name == "fixture" })
		if (at >= 0) != ships[i] {
			t.Errorf("row %d of the lock lists %+v; want the harness %v", i, row.Plugins, ships[i])
		}
		if at >= 0 {
			listed = append(listed, row.Plugins[at])
		}
	}
	if len(listed) > 1 && !reflect.DeepEqual(listed[0], listed[1]) {
		t.Errorf("the rows list two builds of the harness: %+v", listed)
	}
	now := s.files(t)
	index := map[string]string{".gragas/pin.json": now[0], ".gragas/lock.json": now[1]}
	seededRepo(s.w, s.root, maps.Clone(index))
	a := manifested(s.w)
	a.Plugins = coreapi.AuditPlugins{Plugins: s.w.Ports().Plugins, Root: s.root}
	got, err := coreapi.CheckProjectAt(t.Context(), s.served(), string(s.root), ".gragas/pin.json", a)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Findings) > 0 {
		t.Errorf("check finds %+v", got.Findings)
	}
	for _, n := range got.NotChecked {
		if said := fmt.Sprintf("%+v", n); strings.Contains(said, "not held to what the release renders") {
			t.Errorf("check does not judge the files for agents: %s", said)
		}
	}
	s.shows(t)
	s.optsIn(t, "opt-in-again")
}

// shows holds the approval of the lock to every plugin its rows name.
func (s severalProject) shows(t *testing.T) {
	t.Helper()
	p := s.served()
	shown, err := coreapi.ShowLock(t.Context(), p.Bundles, p.Trust, relativeTree{p.Tree}, s.root)
	if err != nil {
		t.Errorf("ShowLock: %v", err)
		return
	}
	if _, err := coreapi.LockRows(shown); err != nil {
		t.Errorf("LockRows: %v", err)
	}
	want := map[string]bool{}
	for _, row := range s.lock(t).Rulebooks {
		for _, p := range row.Plugins {
			want[p.Name+"@"+p.Version] = true
		}
	}
	for _, a := range shown {
		delete(want, a.Name+"@"+a.Version)
	}
	if len(want) > 0 {
		t.Errorf("the approval of the lock does not show %v", want)
	}
}

// relativeTree answers Within for the world's project, whose root is no
// absolute path and which holds no link.
type relativeTree struct{ port.Tree }

func (relativeTree) Within(root model.Root, abs string) (string, error) {
	rel, ok := strings.CutPrefix(abs, string(root)+"/")
	if !ok {
		return "", port.ErrOutside
	}
	return rel, nil
}

// nextRelease is the next release of the rulebook at, at version, with a word
// more in its first rule, and what brings it.
func (s severalProject) nextRelease(t *testing.T, at int, version, word string, ships func(map[string]string)) string {
	t.Helper()
	rulebook, from, next := "second", secondFrom, secondBook(t)
	if at == 0 {
		rulebook, from, next = "fixture-parent", bookFrom, followedBook(t)
	}
	next.Identity.Version = version
	next.Rules = slices.Clone(next.Rules)
	next.Rules[0].Statement += word
	tree, _ := parentRelease(bookText(t, next))
	if ships != nil {
		ships(tree)
	}
	s.w.SeedAnnotatedRelease(from, "v"+version, rulebook, tree)
	return rulebook
}

// upgradesAgents applies the upgrade of rulebook over the ports of served.
func (s severalProject) upgradesAgents(t *testing.T, rulebook string) {
	t.Helper()
	ch, r, err := s.askOn(t, s.served(), rulebook)
	applied(t, ch, r, err)
}

// applied applies the change planned.
func applied(t *testing.T, ch *coreapi.Change, r *model.Refusal, err error) {
	t.Helper()
	if err != nil || r != nil {
		t.Fatalf("refused: %s %v", said(r), err)
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("apply ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
	}
}

// TestAnUpgradeOfOneOfSeveralWritesTheAgentFiles: the files for agents of a
// project of several rulebooks are written from the new release of the one that
// moved and the locked release of every other, whichever of them ships the
// harness. A rulebook's row of the lock takes no plugin of another's release,
// and the first row lists the harness that wrote files. Risk: the files stay at
// the old release with nothing said, or a harness another rulebook ships is
// refused as missing.
func TestAnUpgradeOfOneOfSeveralWritesTheAgentFiles(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		moves   int
		shipper int
		rows    []bool
		anew    bool
	}{
		"the second ships a new build":      {moves: 1, shipper: 1, rows: []bool{true, true}, anew: true},
		"the second moves and ships it":     {moves: 1, shipper: 1, rows: []bool{true, true}},
		"the second moves, the first ships": {moves: 1, shipper: 0, rows: []bool{true, false}},
		"the first moves, the second ships": {moves: 0, shipper: 1, rows: []bool{true, true}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveralOf(t, func(i int, tree map[string]string) map[string]string {
				if i == c.shipper {
					shipsHarness(tree)
				}
				return tree
			})
			s.optInSeveral(t)

			version := "1.1.0"
			if c.moves == 0 {
				version = "1.0.0"
			}
			module := listWasm()
			if c.anew {
				// the same module with a section of no meaning after it
				module = append(module, 0, 2, 1, 'x')
				s.installs(t, "1.0.0", module)
			}
			s.upgradesAgents(t, s.nextRelease(t, c.moves, version, " Again.", func(tree map[string]string) {
				if c.moves == c.shipper {
					shipsHarnessAt(tree, "1.0.0", module)
				}
			}))

			s.agentsHeld(t, c.rows, " Again.", " Apart.")
		})
	}
}

// TestASwitchOfOneOfSeveralWritesTheAgentFiles: as an upgrade, for a switch of
// one rulebook to another.
func TestASwitchOfOneOfSeveralWritesTheAgentFiles(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		shipper int
		rows    []bool
	}{
		"the one left and its target ship it": {shipper: 1, rows: []bool{true, true}},
		"the other ships it":                  {shipper: 0, rows: []bool{true, false}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			next := secondBook(t)
			next.Identity.Name = "third"
			next.Rules[0].Statement += " Again."
			mapped := mappedToThird(next)
			s := setUpSeveralOf(t, func(i int, tree map[string]string) map[string]string {
				if i == c.shipper {
					shipsHarness(tree)
				}
				return mapped(i, tree)
			})
			s.optInSeveral(t)

			var dress func(map[string]string)
			if c.shipper == 1 {
				dress = shipsHarness
			}
			ch, r, err := s.askSwitchOn(t, s.served(), "second", next, dress)
			applied(t, ch, r, err)

			s.agentsHeld(t, c.rows, " Again.", " Apart.")
		})
	}
}

// TestAHarnessOfALaterRulebookAloneStaysReadable: the first row of the lock
// lists a harness that only the second rulebook ships, and it is read from the
// second's release, after the opt-in and after the first moves. Risk: check
// ends not ready and the approval from the lock approves nothing, with nothing
// wrong in the project.
func TestAHarnessOfALaterRulebookAloneStaysReadable(t *testing.T) {
	t.Parallel()
	s := setUpSeveralOf(t, func(i int, tree map[string]string) map[string]string {
		if i == 1 {
			shipsHarness(tree)
		}
		return tree
	})
	s.optInSeveral(t)
	s.agentsHeld(t, []bool{true, true}, " Apart.")
}

// TestARulebookThatDropsTheHarnessKeepsNoRowOfIt: a later rulebook that moves
// to a release without the harness keeps no row of it, so the first can move to
// another version of it. Risk: the row of the old version stays, and no plugin
// of the lock can be approved.
func TestARulebookThatDropsTheHarnessKeepsNoRowOfIt(t *testing.T) {
	t.Parallel()
	s := setUpSeveralOf(t, func(_ int, tree map[string]string) map[string]string {
		shipsHarness(tree)
		return tree
	})
	s.optInSeveral(t)

	s.upgradesAgents(t, s.nextRelease(t, 1, "1.1.0", " Again.", nil))
	s.agentsHeld(t, []bool{true, false}, " Again.")

	s.installs(t, "1.1.0", listWasm())
	s.upgradesAgents(t, s.nextRelease(t, 0, "1.0.0", " More.", func(tree map[string]string) {
		shipsHarnessAt(tree, "1.1.0", listWasm())
	}))
	s.agentsHeld(t, []bool{true, false}, " Again.", " More.")
}

// harnessRows holds the harness to the rows of the lock that want says, and the
// lock to reading back.
func (s severalProject) harnessRows(t *testing.T, want []bool) {
	t.Helper()
	var got []bool
	for _, row := range s.lock(t).Rulebooks {
		got = append(got, slices.ContainsFunc(row.Plugins, func(p model.LockPlugin) bool { return p.Name == "fixture" }))
	}
	if !slices.Equal(got, want) {
		t.Errorf("the rows of the lock list the harness %v; want %v", got, want)
	}
	s.shows(t)
}

// initsOn runs init of f over the project.
func (s severalProject) initsOn(t *testing.T, f coreapi.ProjectInit) {
	t.Helper()
	if done := newProjectInit(t, s.w, s.root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
	}
}

// rowsCell is one cell of the table of the lock's plugin rows: the harness
// ships with the rulebooks ships says, and next is the second's target.
type rowsCell struct {
	s     severalProject
	f     coreapi.ProjectInit
	ships []bool
	next  model.Book
}

// dress adds the harness to a release of the second rulebook where it ships it.
func (c rowsCell) dress(tree map[string]string) {
	if c.ships[1] {
		shipsHarness(tree)
	}
}

// TestTheRowsOfALockOfSeveralRulebooks: after each command that writes the
// plugin rows, the first row lists its own release's plugins and every harness
// that has a file in the written list, and a later row what its own release
// ships, whichever rulebook ships the harness. Risk: a lock that cannot be
// written or read, or a row that names a plugin its release has not.
func TestTheRowsOfALockOfSeveralRulebooks(t *testing.T) {
	t.Parallel()
	columns := map[string][]bool{"the first ships it": {true, false}, "the second ships it": {false, true}, "both ship it": {true, true}}
	// optedIn is the rows where the harness has files: the first lists it, whoever ships it
	optedIn := func(c rowsCell) []bool { return []bool{true, c.ships[1]} }
	initOver := func(parts []string) func(*testing.T, rowsCell) []bool {
		return func(t *testing.T, c rowsCell) []bool {
			t.Helper()
			c.s.optInSeveral(t)
			c.f.Parts, c.f.Moves = parts, true
			c.s.initsOn(t, c.f)
			return optedIn(c)
		}
	}
	for command, run := range map[string]func(*testing.T, rowsCell) []bool{
		"init, the first time": func(t *testing.T, c rowsCell) []bool {
			t.Helper()
			return c.ships
		},
		"the opt-in": func(t *testing.T, c rowsCell) []bool {
			t.Helper()
			c.s.optInSeveral(t)
			return optedIn(c)
		},
		"init over, with the same parts": initOver([]string{"base"}),
		"init over, with one part more":  initOver([]string{"base", "std"}),
		"upgrade": func(t *testing.T, c rowsCell) []bool {
			t.Helper()
			c.s.optInSeveral(t)
			c.s.upgradesAgents(t, c.s.nextRelease(t, 1, "1.1.0", " Again.", c.dress))
			return optedIn(c)
		},
		"switch": func(t *testing.T, c rowsCell) []bool {
			t.Helper()
			c.s.optInSeveral(t)
			ch, r, err := c.s.askSwitchOn(t, c.s.served(), "second", c.next, c.dress)
			applied(t, ch, r, err)
			return optedIn(c)
		},
		"the opt-out": func(t *testing.T, c rowsCell) []bool {
			t.Helper()
			c.s.optInSeveral(t)
			out := coreapi.AgentsOut(c.s.served(), c.s.root, []string{"fixture"}, coreapi.Lines{Command: "gragas init --no-agents fixture", Applies: "gragas init --no-agents fixture --apply", Who: testWho}, "opt-out", "v0.0.0-test")
			out.Confirm("fixture")
			if done := out.Apply(t.Context(), ""); done.Word != model.Done {
				t.Fatalf("the opt-out ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
			}
			return c.ships
		},
	} {
		for column, ships := range columns {
			t.Run(command+", "+column, func(t *testing.T) {
				t.Parallel()
				next := secondBook(t)
				next.Identity.Name = "third"
				mapped := mappedToThird(next)
				w, root, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
					if ships[i] {
						shipsHarness(tree)
					}
					return mapped(i, tree)
				})
				f.Parts = []string{"base"}
				c := rowsCell{s: severalProject{w: w, root: root}, f: f, ships: ships, next: next}
				c.s.initsOn(t, f)
				seededRepo(w, root, nil)
				w.CommitTip(secondFrom, "withdrawn.json", jsonLine(noneOut))
				w.CommitTip(bookFrom, "withdrawn.json", jsonLine(noneOut))

				want := run(t, c)
				c.s.harnessRows(t, want)
			})
		}
	}
	t.Run("one rulebook keeps the bytes of its lock", func(t *testing.T) {
		t.Parallel()
		tree, _ := parentRelease(bookText(t, followedBook(t)))
		shipsHarness(tree)
		w, _, f := projectInitWorldOf(t, tree, "")
		s := severalProject{w: w, root: w.Seed("repo", gitDir())}
		s.initsOn(t, f)
		seededRepo(w, s.root, nil)
		w.CommitTip(bookFrom, "withdrawn.json", jsonLine(noneOut))
		s.optInSeveral(t)
		was := s.files(t)[1]
		f.Moves = true
		s.initsOn(t, f)
		if now := s.files(t)[1]; now != was {
			t.Errorf("init over changes the lock:\n%s\nwas:\n%s", now, was)
		}
		s.harnessRows(t, []bool{true})
	})
}

// takesAt writes a line of take of rule into the entry of the pin at.
func (s severalProject) takesAt(t *testing.T, at int, rule string) {
	t.Helper()
	var pin map[string]any
	if err := json.Unmarshal([]byte(s.files(t)[0]), &pin); err != nil {
		t.Fatal(err)
	}
	entries, _ := pin["rulebooks"].([]any)
	entry, _ := entries[at].(map[string]any)
	entry["take"] = []any{map[string]any{"rule": rule}}
	s.holds(t, "rulebooks", entries, nil)
}

// seeing is served with every answer of the rules taken nowhere kept in seen.
func (s severalProject) seeing(seen *[]string) port.Ports {
	p := s.served()
	p.Store = agentTables{Store: s.w.Ports().Store, seen: seen}
	return p
}

// readByThePinLeft holds during, the answers a move's agent files were written
// by, to what the pin it left on disk answers, asked again by the opt-in.
func (s severalProject) readByThePinLeft(t *testing.T, during []string) {
	t.Helper()
	var after []string
	s.optsInOn(t, s.seeing(&after), "opt-in-after")
	if len(during) == 0 || len(after) == 0 {
		t.Fatalf("no answer of the rules taken nowhere: %q, %q", during, after)
	}
	if during[len(during)-1] != after[len(after)-1] {
		t.Errorf("the move wrote the files with %q taken nowhere; the pin it left takes %q nowhere", during[len(during)-1], after[len(after)-1])
	}
}

// TestASwitchOfSeveralWithATakeWritesTheArrivedRules: the files for agents of
// a switch are written by the pin as the switch leaves it, where an entry has a
// take: one that stays, or the one switched. Risk: the pin on disk still names
// the rulebook left, so no rule of the arrived one is taken and the files lose
// them all with nothing said.
func TestASwitchOfSeveralWithATakeWritesTheArrivedRules(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		left        string
		at, takenAt int
	}{
		"the second, with a take on the first": {left: "second", at: 1, takenAt: 0},
		"the second, with a take on it":        {left: "second", at: 1, takenAt: 1},
		"the first, with a take on the second": {left: "fixture-parent", at: 0, takenAt: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			next := secondBook(t)
			if c.at == 0 {
				next = followedBook(t)
			}
			next.Identity.Name = "third"
			next.Rules = slices.Clone(next.Rules)
			next.Rules[0].Statement += " Again."
			mapped := mappedToThird(next)
			s := setUpSeveralOf(t, func(i int, tree map[string]string) map[string]string {
				shipsHarness(tree)
				if i == c.at {
					// the map of the release that is left
					return mapped(1, tree)
				}
				return tree
			})
			s.takesAt(t, c.takenAt, string(next.Rules[0].ID))
			s.optInSeveral(t)

			var during []string
			ch, r, err := s.askSwitchOn(t, s.seeing(&during), c.left, next, shipsHarness)
			applied(t, ch, r, err)

			s.readByThePinLeft(t, during)

			s.agentsHeld(t, []bool{true, true}, " Again.")
		})
	}
}

// TestAnUpgradeOfSeveralWithATakeWritesByThePinItLeaves: as the switch, for an
// upgrade, which keeps the lines of take and re-keys a skip of a rule the new
// release renames.
func TestAnUpgradeOfSeveralWithATakeWritesByThePinItLeaves(t *testing.T) {
	t.Parallel()
	for name, renames := range map[string]bool{"a take": false, "a take and a skip re-keyed": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveralOf(t, func(_ int, tree map[string]string) map[string]string {
				shipsHarness(tree)
				return tree
			})
			s.takesAt(t, 0, "std.errors.1")
			if renames {
				s.skips(t, "second:std.errors.2")
			}
			s.optInSeveral(t)

			next := secondBook(t)
			next.Identity.Version = "1.1.0"
			next.Rules = slices.Clone(next.Rules)
			next.Rules[0].Statement += " Again."
			if renames {
				next.Rules[1].ID, next.Rules[1].Aliases = "std.errors.9", []model.RuleID{next.Rules[1].ID}
			}
			tree, _ := parentRelease(bookText(t, next))
			shipsHarness(tree)
			s.w.SeedAnnotatedRelease(secondFrom, "v1.1.0", "second", tree)
			var during []string
			ch, r, err := s.askOn(t, s.seeing(&during), "second")
			applied(t, ch, r, err)

			s.readByThePinLeft(t, during)
		})
	}
}

// TestAnUpgradeOfAJoinWritesNoTextOfThePrivateRulebook: the public rulebook of
// a join moves and then the private one, and after each the files for agents
// hold the public words and none of the private ones, and check finds nothing.
// Risk: a new release of either writes the private rulebook's text.
func TestAnUpgradeOfAJoinWritesNoTextOfThePrivateRulebook(t *testing.T) {
	t.Parallel()
	s := setUpSeveralOf(t, func(i int, tree map[string]string) map[string]string {
		if i == 0 {
			shipsHarness(tree)
		}
		return tree
	}, func(b *model.Book) { b.Identity.Private = true })
	s.optInSeveral(t)
	// private is what the private rulebook alone says, in each of its releases.
	private := []string{"Apart.", "Hidden.", "Secret."}
	holdsNone := func(after string) {
		t.Helper()
		written := s.lock(t).Written
		if len(written) == 0 {
			t.Fatalf("%s: no file is written for agents", after)
		}
		for _, f := range written {
			for _, text := range private {
				if strings.Contains(mustFile(t, s.w, s.root, f.Path), text) {
					t.Errorf("%s: %s holds %q", after, f.Path, text)
				}
			}
		}
	}
	holdsNone("after the opt-in")

	s.upgradesAgents(t, s.nextRelease(t, 0, "1.0.0", " Again.", shipsHarness))
	s.agentsHeld(t, []bool{true, false}, " Again.")
	holdsNone("after the public rulebook moved")

	next := secondBook(t)
	next.Identity.Private = true
	next.Rules[0].Statement += " Hidden."
	next.Rules[1].Statement += " Secret."
	s.releases(t, secondFrom, "1.1.0", next)
	s.upgradesAgents(t, "second")
	s.agentsHeld(t, []bool{true, false}, " Again.")
	holdsNone("after the private rulebook moved")
	if now := s.lock(t).Rulebooks; now[1].Version != "1.1.0" {
		t.Errorf("the private rulebook is at %s, not moved", now[1].Version)
	}
}
