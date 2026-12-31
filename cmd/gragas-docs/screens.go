package main

// The goldens of the journeys that hold the root help's whole list of
// commands. A new command changes each, and none of them is read by a person
// for what it says: the list is the registry's rows, drawn. So they are made
// here, by the tree's own run over the terminal main draws with, and the
// journeys compare what the built binary prints with them. The help of one
// command stays recorded and read by hand.
//
// Two kinds of golden with the list are not made here, because they are what a
// terminal shows and not what the program writes: pty-help-80 and the
// pty-menu ones.

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/term"
)

const (
	screensDir = "internal/journeys/testdata"
	// stateVarFile names the variable the help's goldens print for the state
	// folder, whatever system makes them.
	stateVarFile = screensDir + "/help-state-var.txt"
)

// screen is one golden: the words after gragas, the place they are typed in,
// the width, and the exit code the run ends on.
type screen struct {
	name  string
	args  []string
	place root.Place
	cols  int
	code  int
	// document is a golden of standard output alone.
	document bool
}

// screens are the goldens made here. The journeys run help in their rulebook
// fixture, and the bare command in each of the four places.
func screens() []screen {
	var out []screen
	for _, cols := range []int{80, 60, 40} {
		w := "-" + strconv.Itoa(cols)
		out = append(out,
			screen{name: "help" + w, args: []string{"--help"}, place: root.PlaceRulebook, cols: cols, code: exit.Done},
			screen{name: "help-all" + w, args: []string{"--help", "--all"}, place: root.PlaceRulebook, cols: cols, code: exit.Done},
			screen{name: "json-help" + w, args: []string{"help", "--json"}, place: root.PlaceRulebook, cols: cols, code: exit.Done, document: true})
	}
	for _, menu := range []struct {
		name  string
		place root.Place
	}{{"rulebook", root.PlaceRulebook}, {"project", root.PlaceProject}, {"both", root.PlaceBoth}, {"neither", root.PlaceNeither}} {
		out = append(out, screen{name: "menu-piped-" + menu.name, place: menu.place, cols: 80, code: exit.Usage})
	}
	return out
}

// stateVar is the first line of the state variable's file that is not a
// comment.
func stateVar(read func(string) ([]byte, error)) (string, error) {
	b, err := read(stateVarFile)
	if err != nil {
		return "", fmt.Errorf("read the help's state variable: %w", err)
	}
	for l := range strings.SplitSeq(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			return l, nil
		}
	}
	return "", fmt.Errorf("%s names no variable: %w", stateVarFile, fs.ErrInvalid)
}

// drawScreens makes each screen's golden, with its path.
func drawScreens(ctx context.Context, read func(string) ([]byte, error)) ([]root.Document, error) {
	named, err := stateVar(read)
	if err != nil {
		return nil, err
	}
	here, there := root.HelpStateRow(named)
	var out []root.Document
	for _, s := range screens() {
		data, err := s.draw(ctx)
		if err != nil {
			return nil, err
		}
		out = append(out, root.Document{Path: screensDir + "/" + s.name + ".golden", Data: []byte(strings.ReplaceAll(data, here, there))})
	}
	return out, nil
}

// draw runs the tree as a pipe would see it, COLUMNS at the screen's width.
func (s screen) draw(ctx context.Context) (string, error) {
	var stdout, stderr bytes.Buffer
	out := term.New(term.Options{Out: &stdout, Err: &stderr, PipeColumns: s.cols})
	diag := term.New(term.Options{Out: &stderr})
	code := root.DrawScreen(ctx, s.place, out, root.Process{Args: s.args, Stdout: &stdout, Diagnostics: diag, Draw: out.Execute, Flags: out.AddFlags})
	if code != s.code {
		return "", fmt.Errorf("%s ended %d, not %d: %s", s.name, code, s.code, stderr.String())
	}
	if s.document {
		return stdout.String(), nil
	}
	typed := strings.Join(append([]string{"gragas"}, s.args...), " ")
	return "$ " + typed + "\n--- stdout\n" + stdout.String() + "--- stderr\n" + stderr.String(), nil
}
