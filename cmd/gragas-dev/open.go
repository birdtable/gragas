package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/dev/gate"
	"github.com/birdtable/gragas/internal/dev/say"
)

// The lists open counts, in the order it prints them.
const (
	openNotBuilt     = "not-built"
	openBaselines    = "baselines"
	openExemptions   = "exemptions"
	openWaivers      = "waivers"
	openExperimental = "experimental"
)

func openLists() []string {
	return []string{openNotBuilt, openBaselines, openExemptions, openWaivers, openExperimental}
}

// errOpen is a list holding more than the caller accepted.
var errOpen = errors.New("an open list holds more than was accepted")

// accepted is the --accept flag, list=N: the most entries of a list the
// caller has taken into account.
type accepted map[string]int

// String is the flag package's.
func (a accepted) String() string { return "" }

// Set reads one list=N.
func (a accepted) Set(v string) error {
	name, count, found := strings.Cut(v, "=")
	n, err := strconv.Atoi(count)
	if !found || err != nil || n < 0 || !slices.Contains(openLists(), name) {
		return fmt.Errorf("%q is not list=N, with a list of %s", v, strings.Join(openLists(), ", "))
	}
	a[name] = n
	return nil
}

// runOpen is the open command with its flags.
func runOpen(m machine, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("open", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the repository whose lists are counted")
	accept := accepted{}
	fl.Var(accept, "accept", "list=N, repeated: that many entries of the list are accepted")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 {
		talk.Text(usage)
		return exitUsage
	}
	if err := openCommand(m, *dir, accept, &say.Speaker{W: stdout}); err != nil {
		talk.Text("gragas-dev open: " + err.Error() + "\n")
		return exitFailed
	}
	return exitDone
}

// openCommand prints a line for each open list of the repository at dir, and
// is errOpen when one holds more than accept allows it. It reads committed
// files and the pinned release, and writes nothing.
func openCommand(m machine, dir string, accept accepted, out *say.Speaker) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open the repository: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	counts, findings, err := openCounts(m, dir, root.FS())
	if err != nil {
		return err
	}
	var over []string
	for _, name := range openLists() {
		line := fmt.Sprintf("open: %s %d", name, counts[name])
		if counts[name] > accept[name] {
			over = append(over, fmt.Sprintf("%s %d, accepted %d", name, counts[name], accept[name]))
		}
		out.Text(line + "\n")
	}
	for _, f := range findings {
		out.Text(f + "\n")
	}
	if len(over) > 0 {
		return errors.Join(fmt.Errorf("%w: %s", errOpen, strings.Join(over, "; ")), out.Err)
	}
	return out.Err
}

// openCounts is each list's count, and the findings behind the exemptions'.
func openCounts(m machine, dir string, fsys fs.FS) (map[string]int, []string, error) {
	notBuilt, err := gate.ListOf(fsys, "docs/command-tree.json", "not_built")
	if err != nil {
		return nil, nil, fmt.Errorf("count not_built: %w", err)
	}
	// console_allow is the one list of gate/baselines.yaml whose rows are
	// debt with a date; the other rows are counts a test holds to their lists.
	consoleAllow, err := gate.ListOf(fsys, "gate/baselines.yaml", "console_allow")
	if err != nil {
		return nil, nil, fmt.Errorf("count console_allow: %w", err)
	}

	var book rulesOf
	bookErr := errors.New("no rulebook is read")
	if m.book != nil {
		book, bookErr = m.book(dir)
	}
	today := ""
	if m.today != nil {
		today = m.today()
	}
	held := holdExemptions(fsys, book, bookErr, today)
	waivers, err := gate.ListOf(fsys, "gate/exemptions.json", "exemptions")
	if err != nil {
		return nil, nil, fmt.Errorf("count exemptions: %w", err)
	}

	data, err := fs.ReadFile(fsys, "docs/surface.md")
	if err != nil {
		return nil, nil, fmt.Errorf("read the surface: %w", err)
	}

	return map[string]int{
		openNotBuilt:     len(notBuilt),
		openBaselines:    len(consoleAllow),
		openExemptions:   len(held.findings),
		openWaivers:      len(waivers),
		openExperimental: strings.Count(string(data), ") **experimental**"),
	}, held.findings, nil
}
