package root

import (
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// TestAProjectsCheckAndBuildsAskForTheCompiler: of the commands run here,
// check, preset, upgrade and init run in a project, and check, preset, prove and
// release in a rulebook, ask the host for its compiler, once, and every other
// leaves the host on its interpreter. A folder that is a rulebook and a project
// asks once too, a book below the folder counts, and where there is none
// nothing is asked. Every command of the tree has a row, so one added later is red
// until it has one.
// Where the wish is an error the command ends there.
// Planted failure: the wish made where the host is, which every command pays.
func TestAProjectsCheckAndBuildsAskForTheCompiler(t *testing.T) {
	t.Parallel()
	type row struct {
		args     []string
		rulebook bool // run in a rulebook's folder, not a project's
		pinned   bool // the rulebook's folder holds a project's pin too
		below    bool // the book lies in a folder below, as a repository keeps it
		want     int
	}
	rows := map[string]row{
		"check":                   {args: []string{"check"}, want: 1},
		"check in a rulebook":     {args: []string{"check"}, rulebook: true, want: 1},
		"check in both":           {args: []string{"check"}, rulebook: true, pinned: true, want: 1},
		"baseline":                {args: []string{"baseline"}},
		"bind":                    {args: []string{"bind"}},
		"cache":                   {args: []string{"cache"}},
		"cache clear":             {args: []string{"cache", "clear"}},
		"cache list":              {args: []string{"cache", "list"}},
		"contract":                {args: []string{"contract"}},
		"contract fields":         {args: []string{"contract", "fields"}},
		"contract fixture":        {args: []string{"contract", "fixture"}},
		"contract validate":       {args: []string{"contract", "validate"}},
		"coverage":                {args: []string{"coverage"}},
		"docs":                    {args: []string{"docs"}},
		"explorer":                {args: []string{"explorer"}},
		"fetch":                   {args: []string{"fetch"}},
		"handbook":                {args: []string{"handbook"}},
		"init":                    {args: []string{"init"}, want: 1},
		"init --places":           {args: []string{"init", "--places", "places.json"}, want: 1},
		"journal":                 {args: []string{"journal"}},
		"journal list":            {args: []string{"journal", "list"}},
		"leave":                   {args: []string{"leave"}},
		"plan":                    {args: []string{"plan", "--to", "1.1.0"}, want: 1},
		"journal recover":         {args: []string{"journal", "recover"}},
		"journal restore":         {args: []string{"journal", "restore"}},
		"query":                   {args: []string{"query"}},
		"status":                  {args: []string{"status"}},
		"tags":                    {args: []string{"tags"}},
		"tags add":                {args: []string{"tags", "add", "language:go"}},
		"tags remove":             {args: []string{"tags", "remove", "language:go"}},
		"tools":                   {args: []string{"tools"}},
		"upgrade":                 {args: []string{"upgrade"}, want: 1},
		"switch":                  {args: []string{"switch", "globex", "2.0.0", "--from", globexFrom, "--content-hash", "t2:" + strings.Repeat("0", 64)}, want: 1},
		"preset in a project":     {args: []string{"preset"}, want: 1},
		"preset --check":          {args: []string{"preset", "--check"}, want: 1},
		"raise":                   {args: []string{"raise", "std.errors.2"}},
		"verify":                  {args: []string{"verify"}},
		"verify approve":          {args: []string{"verify", "approve"}},
		"version":                 {args: []string{"version"}},
		"withdraw":                {args: []string{"withdraw"}},
		"archive":                 {args: []string{"archive"}},
		"explain":                 {args: []string{"explain", "std.errors.2"}},
		"waive":                   {args: []string{"waive", "std.errors.2"}},
		"preset":                  {args: []string{"preset"}, rulebook: true, want: 1},
		"preset --check book":     {args: []string{"preset", "--check"}, rulebook: true, want: 1},
		"preset in both":          {args: []string{"preset"}, rulebook: true, pinned: true, want: 1},
		"prove":                   {args: []string{"prove"}, rulebook: true, want: 1},
		"prove --show":            {args: []string{"prove", "--show"}, rulebook: true},
		"release":                 {args: []string{"release", "--releases", "out"}, rulebook: true, want: 1},
		"release of a book below": {args: []string{"release", "--releases", "out"}, rulebook: true, below: true, want: 1},
		"release with no book":    {args: []string{"release", "--releases", "out"}},
		"release --apply":         {args: []string{"release", "--releases", "out", "--apply"}, rulebook: true, want: 1},
		"release review":          {args: []string{"release", "review", "no-loops", "--reviewer", "me"}, rulebook: true},
		"release tag":             {args: []string{"release", "tag"}, rulebook: true},
		"rule":                    {args: []string{"rule"}, rulebook: true},
		"rule demote":             {args: []string{"rule", "demote"}, rulebook: true},
		"rule edit":               {args: []string{"rule", "edit"}, rulebook: true},
		"rule new":                {args: []string{"rule", "new"}, rulebook: true},
		"source":                  {args: []string{"source"}, rulebook: true},
		"source new":              {args: []string{"source", "new"}, rulebook: true},
		"decision":                {args: []string{"decision"}, rulebook: true},
		"decision new":            {args: []string{"decision", "new"}, rulebook: true},
		"decision govern":         {args: []string{"decision", "govern"}, rulebook: true},
		"rule promote":            {args: []string{"rule", "promote"}, rulebook: true},
		"rule retire":             {args: []string{"rule", "retire"}, rulebook: true},
		"schema":                  {args: []string{"schema"}, rulebook: true},
		"validate":                {args: []string{"validate"}, rulebook: true},
		"plugin add":              {args: []string{"plugin", "add", "."}, rulebook: true},
		"plugin approve":          {args: []string{"plugin", "approve", "--from-lock"}},
		"plugin contract":         {args: []string{"plugin", "contract"}},
		"plugin list":             {args: []string{"plugin", "list"}},
		"plugin record":           {args: []string{"plugin", "record", "."}, rulebook: true},
		"plugin test":             {args: []string{"plugin", "test", "."}, rulebook: true},
		"plugin upgrade":          {args: []string{"plugin", "upgrade", ".", "x"}, rulebook: true},
	}

	var commands []string
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Runnable() && c.HasParent() {
			_, path, _ := strings.Cut(c.CommandPath(), " ")
			commands = append(commands, path)
		}
		for _, k := range c.Commands() {
			walk(k)
		}
	}
	walk(tree(t))
	for _, c := range commands {
		if _, ok := rows[c]; !ok {
			t.Errorf("the command %q has no row", c)
		}
	}

	for name, c := range rows {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:std", "--apply")
			j.sc.out.Seed(filepath.FromSlash("/"), nil)
			j.run()
			j.sc.out.SeedBundles(".", nil)
			seedGlobex(t, j) // the release the switch goes to
			// the folders the cache commands list
			for _, own := range []string{j.p.Config.CacheDir, j.p.Config.StateDir} {
				j.sc.out.Seed(own, nil)
			}
			folder := map[string]string{".git": "gitdir: x\n", "go.mod": "module example.org/p\n", "places.json": `{"places":{"v":["a"]}}`}
			if c.rulebook {
				at := rulebookFile
				if c.below {
					at = "rulebook/" + rulebookFile
				}
				folder[at] = releaseFile(demoBundle(t))
			}
			if !c.rulebook || c.pinned {
				folder[pinPath], folder[".gragas/lock.json"] = j.file(pinPath), j.file(".gragas/lock.json")
			}
			j.sc.out.Seed(".", folder)
			if c.rulebook && c.args[0] == "release" {
				seedContract(t, j.sc.out) // release reads its table of actions
			}
			asked := 0
			var wish error
			j.p.Compile = func() error { asked++; return wish }
			j.p.Args, j.p.Stdout = c.args, io.Discard
			code := j.run()
			if asked != c.want {
				t.Errorf("exit %d, the compiler asked for %d times; want %d", code, asked, c.want)
			}
			if c.want == 0 {
				return
			}
			wish = errors.New("too late")
			if code = j.run(); code == 0 || !strings.Contains(j.told(), "ask for the compiler: too late") {
				t.Errorf("with the wish refused: exit %d; want the command ended by it\n%s", code, j.told())
			}
		})
	}
}
