package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/dev/say"
	"github.com/birdtable/gragas/internal/digest"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
)

const pluginLimitsUsage = `usage: gragas-dev plugin-limits [-C root]
`

// The released modules the host's limits are held to: every plugin the
// rulebook's lock names at rulebookCommit, and the ESLint module of
// gragas-plugins at eslintCommit, named by its own sha256.
const (
	rulebookRepo   = "https://github.com/birdtable/rulebook"
	rulebookCommit = "29c45c0cd7bdf3fc1b20f426dfb7510407d8d0f9"
	pluginsRepo    = "https://github.com/birdtable/gragas-plugins"
	eslintCommit   = "87add0159c7a4c947f41c437b072817ebb447c57"
	eslintSHA256   = "2c6f4e862da7e93aeaa682fe674514b95ce8deb77567547f99106c7a430d71c8"
)

// shippedTest is the test of internal/host/plugin that opens each module of
// gragas's plugins folder and of releasedModules under the host's limits, and
// alikeTest the one that wants each of releasedModules to answer its recorded
// cases alike in both engines.
const (
	shippedTest     = "TestNoLimitRefusesAShippedPlugin"
	alikeTest       = "TestTheReleasedPluginsAnswerAlikeInBothModes"
	releasedModules = ".gragas/limit-modules"
)

// tscTest is the journey of internal/journeys that runs gragas with the released
// tsc plugin, whose bundle's folder it takes from journeyPluginVar. It reads
// tscVersion of the plugin, the one the rulebook's lock names.
const (
	tscTest          = "TestCheckReadsATscBaseInAPackageBeside"
	journeyPluginVar = "GRAGAS_DEV_JOURNEY_PLUGIN"
	tscVersion       = "tsc/5.0.0"
)

// runPluginLimits is `plugin-limits`: no limit of the host refuses a released
// plugin, and each answers its recorded cases with the same bytes in both
// engines. With the released tsc plugin, gragas then judges a config that
// extends a base in a package beside it, in a journey that approves that
// plugin in a state folder of its own. It runs code fetched from another
// repository, so it runs on GitHub Actions alone.
func runPluginLimits(ctx context.Context, environ []string, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("plugin-limits", flag.ContinueOnError)
	fl.SetOutput(stderr)
	root := fl.String("C", ".", "the tree holding internal/host/plugin")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 {
		talk.Text(pluginLimitsUsage)
		return exitUsage
	}
	if code, left := leftOutOffGitHub(talk, environ, "plugin-limits", "loads released plugins", "the limits to the released plugins", "no plugin was opened"); left {
		return code
	}
	n, err := pluginLimits(ctx, environ, *root, stdout)
	if err != nil {
		talk.Text("gragas-dev plugin-limits: " + err.Error() + "\n")
		return exitFailed
	}
	(&say.Speaker{W: stdout}).Text(fmt.Sprintf("plugin-limits: %d released module(s) opened under the host's limits and answered alike in both engines\n", n))
	return exitDone
}

// pluginLimits writes the released modules and their recorded cases under
// releasedModules in root and runs shippedTest and alikeTest over them, then
// tscTest over the fetched tsc bundle. It answers how many modules passed
// both, and an error unless every one did and tscTest passed: what a test does
// not report as passed is never passed over.
func pluginLimits(ctx context.Context, environ []string, root string, stdout io.Writer) (n int, err error) {
	work, err := os.MkdirTemp("", "gragas-plugin-limits-")
	if err != nil {
		return 0, fmt.Errorf("a folder for the run: %w", err)
	}
	into := filepath.Join(root, filepath.FromSlash(releasedModules))
	if err := removeTree(into); err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, removeTree(work), removeTree(into)) }()
	modules, err := lockedModules(ctx, environ, work, into)
	if err != nil {
		return 0, err
	}
	if !slices.Contains(modules, tscVersion+"/plugin.wasm") {
		return 0, fmt.Errorf("the rulebook's plugin lock does not name %s, which %s reads", tscVersion, tscTest)
	}
	wasm, bundle, err := eslintModule(ctx, environ, work)
	if err != nil {
		return 0, err
	}
	if err := recorded(into, "eslint/by-digest", bundle); err != nil {
		return 0, err
	}
	eslint, err := written(into, "eslint/by-digest", wasm)
	if err != nil {
		return 0, err
	}
	modules = append(modules, eslint)
	res, err := progRun{
		name: "go", dir: root, env: overVars(environ, goEnv()), timeout: outputTimeout,
		args: []string{"test", "-count=1", "-v", "-run", "^(" + shippedTest + "|" + alikeTest + ")$", "./internal/host/plugin"},
	}.do(ctx)
	if err != nil {
		return 0, fmt.Errorf("go test: %w", err)
	}
	said := string(res.Stdout)
	(&say.Speaker{W: stdout}).Text(said)
	if res.Code != 0 {
		return 0, fmt.Errorf("a released plugin did not open or did not answer alike: %s", strings.TrimSpace(string(res.Stderr)))
	}
	if missing := unopened(said, modules); len(missing) != 0 {
		return 0, fmt.Errorf("the tests passed and did not report %s", strings.Join(missing, ", "))
	}
	// lockedModules held this folder to the lock's digest, and work holds it
	// until this function returns
	tsc := filepath.Join(work, "rulebook", "plugins", filepath.FromSlash(tscVersion))
	if err := tscJudged(ctx, environ, root, tsc, stdout); err != nil {
		return 0, err
	}
	return len(modules), nil
}

// tscJudged runs tscTest of the tree at root over the tsc bundle in folder.
func tscJudged(ctx context.Context, environ []string, root, folder string, stdout io.Writer) error {
	res, err := progRun{
		name: "go", dir: root, env: overVars(environ, append(goEnv(), journeyPluginVar+"="+folder)), timeout: outputTimeout,
		args: []string{"test", "-count=1", "-v", "-run", "^" + tscTest + "$", "./internal/journeys"},
	}.do(ctx)
	if err != nil {
		return fmt.Errorf("go test: %w", err)
	}
	said := string(res.Stdout)
	(&say.Speaker{W: stdout}).Text(said)
	if res.Code != 0 {
		return fmt.Errorf("gragas did not judge a config by the released tsc plugin: %s", strings.TrimSpace(string(res.Stderr)))
	}
	if missing := unjudged(said); len(missing) != 0 {
		return fmt.Errorf("the journey passed and did not report %s", strings.Join(missing, ", "))
	}
	return nil
}

// unjudged is the rows of tscTest that said, a verbose run of it, does not
// report as passed. A journey that was left out reports no row.
func unjudged(said string) []string {
	var missing []string
	for _, row := range []string{"held", "weaker"} {
		if name := tscTest + "/" + row; !strings.Contains(said, "--- PASS: "+name+" (") {
			missing = append(missing, name)
		}
	}
	return missing
}

// lockedModules writes under into the module of every plugin the rulebook's
// lock names, each from a bundle that has the lock's digest. A lock that
// cannot be read or names none is an error.
func lockedModules(ctx context.Context, environ []string, work, into string) ([]string, error) {
	book := filepath.Join(work, "rulebook")
	if err := checkedOut(ctx, environ, rulebookRepo, rulebookCommit, book); err != nil {
		return nil, err
	}
	bundles := hostfs.NewBundles(&hostfs.Tree{}, hostfs.DefaultLimits())
	refs, err := bundles.List(ctx, book)
	if err != nil {
		return nil, fmt.Errorf("the rulebook's plugin lock: %w", err)
	}
	if len(refs) == 0 {
		return nil, errors.New("the rulebook's plugin lock names no plugin")
	}
	modules := make([]string, 0, len(refs))
	for _, ref := range refs {
		b, err := bundles.Read(ctx, book, ref)
		if err != nil {
			return nil, fmt.Errorf("%s@%s: %w", ref.Name, ref.Version, err)
		}
		if b.Read != b.Locked {
			return nil, fmt.Errorf("%s@%s: its bundle's digest is %s, and the lock holds %s", ref.Name, ref.Version, b.Read, b.Locked)
		}
		rel, err := written(into, path.Join(ref.Name, ref.Version), b.Module)
		if err != nil {
			return nil, err
		}
		if err := recorded(into, path.Join(ref.Name, ref.Version), filepath.Join(book, "plugins", ref.Name, ref.Version)); err != nil {
			return nil, err
		}
		modules = append(modules, rel)
	}
	return modules, nil
}

// eslintModule is the one ESLint module of eslintCommit whose sha256 is
// eslintSHA256, and the folder of the bundle that holds it.
func eslintModule(ctx context.Context, environ []string, work string) ([]byte, string, error) {
	from := filepath.Join(work, "plugins")
	if err := checkedOut(ctx, environ, pluginsRepo, eslintCommit, from); err != nil {
		return nil, "", err
	}
	found, err := filepath.Glob(filepath.Join(from, "plugins", "eslint", "*", "plugin.wasm"))
	if err != nil {
		return nil, "", fmt.Errorf("the ESLint modules: %w", err)
	}
	for _, file := range found {
		wasm, err := os.ReadFile(file)
		if err != nil {
			return nil, "", fmt.Errorf("an ESLint module: %w", err)
		}
		if digest.Hex(wasm) == eslintSHA256 {
			return wasm, filepath.Dir(file), nil
		}
	}
	return nil, "", fmt.Errorf("no ESLint module at %s has the sha256 %s", eslintCommit, eslintSHA256)
}

// checkedOut clones repo into dir at commit.
func checkedOut(ctx context.Context, environ []string, repo, commit, dir string) error {
	if _, err := output(ctx, environ, ".", nil, "git", "clone", "--quiet", "--no-checkout", repo, dir); err != nil {
		return err
	}
	_, err := output(ctx, environ, dir, nil, "git", "checkout", "--quiet", "--detach", commit)
	return err
}

// written writes wasm as into/name/plugin.wasm and answers the slash path
// under into, which names the module's subtest.
func written(into, name string, wasm []byte) (string, error) {
	dir := filepath.Join(into, filepath.FromSlash(name))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("the folder of %s: %w", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.wasm"), wasm, 0o600); err != nil {
		return "", fmt.Errorf("the module of %s: %w", name, err)
	}
	return name + "/plugin.wasm", nil
}

// recorded writes under into/name the request of each case of the bundle in
// from. A bundle with no case is an error: nothing would be compared.
func recorded(into, name, from string) error {
	requests, err := filepath.Glob(filepath.Join(from, "testdata", "cases", "*", "request.json"))
	if err != nil {
		return fmt.Errorf("%s: its recorded cases: %w", name, err)
	}
	if len(requests) == 0 {
		return fmt.Errorf("%s: no recorded case", name)
	}
	for _, request := range requests {
		data, err := os.ReadFile(request)
		if err != nil {
			return fmt.Errorf("a case of %s: %w", name, err)
		}
		dir := filepath.Join(into, filepath.FromSlash(name), "testdata", "cases", filepath.Base(filepath.Dir(request)))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("the folder of a case of %s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "request.json"), data, 0o600); err != nil {
			return fmt.Errorf("a case of %s: %w", name, err)
		}
	}
	return nil
}

// unopened is the modules of releasedModules that said, a verbose run of
// shippedTest and alikeTest, does not report as passed by both.
func unopened(said string, modules []string) []string {
	var missing []string
	for _, m := range modules {
		if !strings.Contains(said, "--- PASS: "+shippedTest+"/released/"+m+" (") || !strings.Contains(said, "--- PASS: "+alikeTest+"/"+m+" (") {
			missing = append(missing, m)
		}
	}
	return missing
}
