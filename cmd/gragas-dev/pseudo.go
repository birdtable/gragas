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
)

// errPseudo is the pseudo-version check finding something wrong.
var errPseudo = errors.New("a module pins a commit, not a tag")

// pseudoModules are the go.mod files the pseudo-version check holds, by path
// from the repository's root: the root module's and the tools module's. Each
// is expected, so one that is missing or cannot be read is a finding, never
// a pass.
func pseudoModules() []string { return []string{"go.mod", "tools/go.mod"} }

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
	out.Text("no module requires a pseudo-version directly\n")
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
// tag's history does not hold and which may be a pull request never merged.
// The // indirect mark cannot hide a direct require: the tidy member runs
// go mod tidy -diff over both modules before this check, and it is red when a
// mark is not the one tidy writes. A replace is held too, indirect or not: it
// is written by hand, never brought in by the graph, and a replace to a
// pseudo-version pins a commit in place of the tag the require names.
//
// A file that is missing, cannot be read or does not parse is a finding: what
// is not read is not held. The versions are read by golang.org/x/mod, as go
// reads them, and a pseudo-version is module.IsPseudoVersion's, in all three
// of its forms.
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
			if modversion.IsPseudoVersion(r.Mod.Version) {
				findings = append(findings, fmt.Sprintf("%s:%d: %s requires %s, a pseudo-version: a commit, not a tag (supply.health.2); require a tag", name, r.Syntax.Start.Line, r.Mod.Path, r.Mod.Version))
			}
		}
		for _, r := range f.Replace {
			held++
			if modversion.IsPseudoVersion(r.New.Version) {
				findings = append(findings, fmt.Sprintf("%s:%d: %s is replaced by %s %s, a pseudo-version: a commit, not a tag (supply.health.2); replace it by a tag", name, r.Syntax.Start.Line, r.Old.Path, r.New.Path, r.New.Version))
			}
		}
	}
	return findings, held
}
