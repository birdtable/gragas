package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/birdtable/gragas/internal/dev/say"

	"golang.org/x/mod/modfile"
	modversion "golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

// errPseudo is the pseudo-version check finding something wrong.
var errPseudo = errors.New("a module pins a commit or a prerelease, not a release tag")

// pseudoModules are the go.mod files the pseudo-version check holds, by path
// from the repository's root: the root module's, the tools module's and the store module's (the nested
// module that links DuckDB through cgo, which the root never imports). Each
// is expected, so one that is missing or cannot be read is a finding, never
// a pass.
func pseudoModules() []string { return []string{"go.mod", "tools/go.mod", "store/go.mod"} }

// runPseudo is `pseudo-versions [-C dir]`: the commit tier's offline hold on
// what the two modules pin (supply.health.2). It reads the files and nothing
// else: no go command, no module proxy and no network.
func runPseudo(args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("pseudo-versions", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the repository holding go.mod and tools/go.mod")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 {
		talk.Text(usage)
		return exitUsage
	}
	if err := pseudoCommand(*dir, &say.Speaker{W: stdout}); err != nil {
		talk.Text("gragas-dev pseudo-versions: " + err.Error() + "\n")
		return exitFailed
	}
	return exitDone
}

// pseudoCommand holds the go.mod files of the repository in dir, read through
// an os.Root so no path leaves it, and says each finding.
func pseudoCommand(dir string, out *say.Speaker) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open the repository: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	findings, held := pseudoFindings(root.FS())
	for _, f := range findings {
		out.Text(f + "\n")
	}
	if len(findings) != 0 {
		return errors.Join(fmt.Errorf("%w: %d findings", errPseudo, len(findings)), out.Err)
	}
	out.Text("no module requires a pseudo-version or a prerelease directly\n")
	out.Text(countLine(held, "requires") + "\n")
	return out.Err
}

// pseudoFindings holds each file of pseudoModules, read through fsys, and
// returns a line for each finding and the count of the lines it held.
//
// supply.health.2 (rulebook 1.1.0, proposed) words the hold: "only a
// prerelease tag or a pseudo-version on a direct requirement needs a pilot
// entry in the allow file; indirect lines are left out because the module
// graph brings them in". So a require marked // indirect is left out, and
// every other require is held: a pseudo-version there pins a commit, which a
// tag's history does not hold and which may be a pull request never merged,
// and a prerelease tag pins a version its makers have not released.
// The // indirect mark cannot hide a direct require: the tidy member runs
// go mod tidy -diff over both modules before this check, and it is red when a
// mark is not the one tidy writes. A replace is held too, indirect or not: it
// is written by hand, never brought in by the graph, and a replace to a
// pseudo-version or a prerelease pins one in place of the tag the require
// names.
//
// A file that is missing, cannot be read or does not parse is a finding: what
// is not read is not held. The versions are read by golang.org/x/mod, as go
// reads them: a pseudo-version is module.IsPseudoVersion's, in all three of
// its forms, and a prerelease is golang.org/x/mod/semver's.
func pseudoFindings(fsys fs.FS) (findings []string, held int) {
	for _, name := range pseudoModules() {
		data, err := fs.ReadFile(fsys, name)
		if errors.Is(err, fs.ErrNotExist) {
			findings = append(findings, name+": missing, so nothing it requires is held; the check expects it")
			continue
		}
		if err != nil {
			findings = append(findings, name+": cannot be read, so nothing it requires is held: "+err.Error())
			continue
		}
		f, err := modfile.Parse(name, data, nil)
		if err != nil {
			findings = append(findings, name+": does not parse, so nothing it requires is held: "+err.Error())
			continue
		}
		for _, r := range f.Require {
			if r.Indirect {
				continue
			}
			held++
			if what := pinsWhat(r.Mod.Version); what != "" {
				findings = append(findings, fmt.Sprintf("%s:%d: %s requires %s, %s (supply.health.2); require a release tag", name, r.Syntax.Start.Line, r.Mod.Path, r.Mod.Version, what))
			}
		}
		for _, r := range f.Replace {
			held++
			if what := pinsWhat(r.New.Version); what != "" {
				findings = append(findings, fmt.Sprintf("%s:%d: %s is replaced by %s %s, %s (supply.health.2); replace it by a release tag", name, r.Syntax.Start.Line, r.Old.Path, r.New.Path, r.New.Version, what))
			}
		}
	}
	return findings, held
}

// pinsWhat says what a version the check refuses pins, or "" for a release tag.
// A pseudo-version is named first, so one after a prerelease
// (v1.3.0-rc.1.0.2024…) is a pseudo-version, a commit. A replace by a local
// directory has no version, and is not a pin.
func pinsWhat(version string) string {
	switch {
	case modversion.IsPseudoVersion(version):
		return "a pseudo-version: a commit, not a tag"
	case semver.Prerelease(version) != "":
		return "a prerelease: a tag its makers have not released"
	}
	return ""
}
