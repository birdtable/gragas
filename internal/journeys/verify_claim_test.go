package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/confine"
	testenv "github.com/birdtable/go-testkit"
)

// TestVerifyOfAClaimRunsNothingUnapprovedAndNothingUnboxed: a project's own
// rule is claimed by a linter gragas has no plugin for. verify starts nothing
// before a yes and names the way to it; verify approve shows the command and
// records the yes to its digest; with the block off verify then says it is
// missing and check says claimed, never proven. verify writes nothing into the
// project; check writes its own record there. Risk: a command of a pull request started with no yes, or
// started outside the block, or a claim shown as proven that never ran.
func TestVerifyOfAClaimRunsNothingUnapprovedAndNothingUnboxed(t *testing.T) {
	t.Parallel()
	env, _, _, dir := initOnBuiltRelease(t, standinBound)
	pin := filepath.Join(".gragas", "pin.json")
	write(t, dir, pin, strings.Replace(read(t, dir, pin), "{",
		`{"own":"own","name":"acme","change":[{"rule":"acme.errors.5","by":{"tool":"ktlint","rule":"no-x"},"try":["ktlint","{file}"],"reason":"ktlint holds it"}],`, 1))
	files, _ := twelveOwnRules()
	put(t, dir, files)
	commitAll(t, dir, env)
	tools, err := confine.Resolve(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	program := testenv.Build("./internal/host/tool/testdata/standin/prog").Install(t, tools, "ktlint")
	env["PATH"] = tools + string(os.PathListSeparator) + env["PATH"]
	before := filesBelow(t, dir)

	digest := regexp.MustCompile(`command-sha256:[0-9a-f]{64}`)
	root := rootName(t, dir)
	// a path is shown with slashes on every system, and a program with its suffix
	named := strings.NewReplacer(root, "<project>", filepath.ToSlash(root), "<project>", dir, "<project>", filepath.ToSlash(dir), "<project>",
		tools, "<tools>", filepath.ToSlash(tools), "<tools>", filepath.Base(program), "ktlint")
	golden := func(name string, r result, args ...string) {
		t.Helper()
		const masked = "command-sha256:<digest>"
		r.stdout = digest.ReplaceAllString(named.Replace(r.stdout), masked)
		r.stderr = digest.ReplaceAllString(named.Replace(r.stderr), masked)
		for i := range args {
			args[i] = digest.ReplaceAllString(args[i], masked)
		}
		uitest.Golden(t, name, transcript(args, r))
	}

	env["COLUMNS"] = "80"
	r := run(t, dir, env, "verify")
	ends(t, "verify with no yes", r, 4, "claim", "verify approve")
	// the rows above the claims say where a tool was looked for, in folders of
	// this run
	_, claims, ok := strings.Cut(r.stdout, "\nClaims\n")
	if !ok {
		t.Fatalf("verify lists no claims:\n%s", r.stdout)
	}
	r.stdout = "Claims\n" + claims
	golden("verify-claim-unapproved-80", r, "verify")

	env["COLUMNS"] = "200"
	r = run(t, dir, env, "verify", "approve")
	ends(t, "verify approve", r, 0, "Name the caller 5.", "nothing was recorded yet")
	shown := digest.FindString(r.stdout)
	golden("verify-approve-200", r, "verify", "approve")
	r = run(t, dir, env, "verify", "approve", "--digest", shown, "--apply")
	ends(t, "verify approve --apply", r, 0, "approved on this machine")
	golden("verify-approve-apply-200", r, "verify", "approve", "--digest", shown, "--apply")

	ends(t, "verify with the block off", run(t, dir, env, "verify"), 4, "sandbox missing")
	after := filesBelow(t, dir)
	for path, text := range before {
		if after[path] != text {
			t.Errorf("verify changed %s", path)
		}
	}
	for path := range after {
		if _, ok := before[path]; !ok {
			t.Errorf("verify wrote %s", path)
		}
	}
	// check writes its own record into the project, so it goes last
	if got := flat(run(t, dir, env, "check").stdout); !strings.Contains(got, "claimed by ktlint no-x") || strings.Contains(got, "proven on this machine") {
		t.Errorf("check says of the claim:\n%s", got)
	}
}

// TestAClaimsCommandReadsAndWritesNothingOfTheProjectBehindTheBlock: after the
// yes, the command tries to read a file of the project by its full path and to
// write beside it. It names the rule only where both are denied, so proven says
// they were, and the project is byte for byte as before. Risk: a claim's
// command reads or changes the project it is tried for.
func TestAClaimsCommandReadsAndWritesNothingOfTheProjectBehindTheBlock(t *testing.T) {
	t.Parallel()
	env, _, _, dir := initOnBuiltRelease(t, standinBound)
	pin := filepath.Join(".gragas", "pin.json")
	held, err := json.Marshal(filepath.Join(rootName(t, dir), pin))
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, pin, strings.Replace(read(t, dir, pin), "{",
		`{"own":"own","name":"acme","change":[{"rule":"acme.errors.5","by":{"tool":"ktlint","rule":"no-x"},"try":["ktlint","claim",`+string(held)+`,"{file}"],"reason":"ktlint holds it"}],`, 1))
	files, _ := twelveOwnRules()
	put(t, dir, files)
	commitAll(t, dir, env)
	tools, err := confine.Resolve(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	testenv.Build("./internal/host/tool/testdata/standin/prog").Install(t, tools, "ktlint")
	env["PATH"] = tools + string(os.PathListSeparator) + env["PATH"]
	block := standinRuns(t, dir, env)
	before := filesBelow(t, dir)

	env["COLUMNS"] = "200"
	shown := regexp.MustCompile(`command-sha256:[0-9a-f]{64}`).FindString(run(t, dir, env, "verify", "approve").stdout)
	ends(t, "verify approve --apply", run(t, dir, env, "verify", "approve", "--digest", shown, "--apply"), 0, "approved on this machine")
	r := run(t, dir, env, "verify")
	want := "of 1 claim: 1 proven, 0 claimed alone, 0 not checked"
	if !block {
		want = "sandbox missing"
	}
	if got := flat(r.stdout + r.stderr); !strings.Contains(got, want) {
		t.Errorf("verify, want %q:\n%s", want, got)
	}
	if after := filesBelow(t, dir); !maps.Equal(before, after) {
		t.Errorf("the project is not as before:\n%v\n%v", before, after)
	}
}
