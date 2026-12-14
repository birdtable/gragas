package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// RulePair is the change that adds an example pair to a rule of the
// rulebook in ask.Root: the record in the rule's pairs, which lifecycle
// plans, and the two files under pairs/<id>/<n>/, held here to what
// proof.LoadPairs reads back. The good and bad files are read from the
// root, each at most proof.MostExample bytes. A number left out is the next
// free one, past the rule's pairs and the folders pairs/<id>/ holds. A number
// whose folder holds other files is refused, and one that holds these files
// already writes nothing more, so an identical second run is "nothing to do".
func RulePair(ctx context.Context, p port.Ports, ask model.ChangeAsk, req model.AddPair) (*Change, *model.Refusal, error) {
	var ex extraFiles
	plan := func(_ context.Context, b model.Book, f model.PlanFiles, m lifecycle.Moment) (lifecycle.Plan, error) {
		ex = extraFiles{}
		r := req
		r.Files = f
		pairs := path.Join(path.Dir(f.History), proof.PairsDir, r.ID)
		taken, err := pairFolders(p.Tree, ask.Root, pairs)
		if err != nil {
			return lifecycle.Plan{}, err
		}
		r.Taken = taken
		if i := slices.IndexFunc(b.Rules, func(x model.Rule) bool { return string(x.ID) == r.ID }); i >= 0 && r.Number == 0 {
			r.Number = samePair(p.Tree, ask.Root, pairs, b.Rules[i], r)
			if r.Number == 0 {
				r.Number = lifecycle.NextPair(b.Rules[i], taken)
			}
		}
		pl, err := lifecycle.PlanRulePair(b, r, m)
		if err != nil {
			return lifecycle.Plan{}, fmt.Errorf("plan the rule pair: %w", err)
		}
		ex, err = pairFiles(p.Tree, ask.Root, pairs, r)
		if err != nil {
			return lifecycle.Plan{}, err
		}
		var lines []string
		for _, t := range ex.targets {
			lines = append(lines, t.Path+": writes the "+strings.SplitN(path.Base(t.Path), ".", 2)[0]+" example")
		}
		if len(pl.Delta.Changes) == 0 && len(lines) > 0 {
			lines = append(lines, f.History+": appends one entry (pair)")
		}
		return lifecycle.WithWritten(pl, lines), nil
	}
	return composeWith(ctx, p, ask, byID(req.ID, false), plan, func() extraFiles { return ex })
}

// pairFolders are the numbers of the folders dir, the rule's pairs/<id>/ in the
// rulebook's folder, holds, sorted: the numbers a new pair passes over. A
// name that is not a number is not one.
func pairFolders(tree port.Tree, root model.Root, dir string) ([]int, error) {
	entries, err := tree.List(root, dir, model.Every)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}
	var out []int
	for _, e := range entries {
		first, _, _ := strings.Cut(strings.TrimPrefix(e.Path, dir+"/"), "/")
		if n, err := strconv.Atoi(first); err == nil && n > 0 && strconv.Itoa(n) == first && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out, nil
}

// samePair is the number of a pair rule lists as r's target whose folder
// holds r's two files already, 0 for none: the same pair given again with no
// number is that pair, and plans nothing.
func samePair(tree port.Tree, root model.Root, pairs string, rule model.Rule, r model.AddPair) int {
	for _, p := range rule.Pairs {
		if p.Target != r.Target {
			continue
		}
		r.Number = p.Number
		if ex, err := pairFiles(tree, root, pairs, r); err == nil && len(ex.targets) == 0 {
			return p.Number
		}
	}
	return 0
}

// pairFiles are the writes of pair r.Number: its good and bad files read
// from the root and named good.<ext> and bad.<ext> in its folder below
// pairs, the rule's pairs/<id>/ in the rulebook's folder, where proof reads
// them. A file the folder holds with the same bytes is not written again;
// any other file there is a refusal, since the number names another pair.
func pairFiles(tree port.Tree, root model.Root, pairs string, r model.AddPair) (extraFiles, error) {
	sides := [2]struct{ word, from string }{{"good", r.Good}, {"bad", r.Bad}}
	var data [2][]byte
	var exts [2]string
	for i, s := range sides {
		b, ext, err := example(tree, root, s.word, s.from)
		if err != nil {
			return extraFiles{}, err
		}
		data[i], exts[i] = b, ext
	}
	if exts[0] != exts[1] {
		return extraFiles{}, &lifecycle.Refusal{Msg: fmt.Sprintf("the good file is .%s and the bad file .%s, and a pair's two files share one language", exts[0], exts[1]),
			Hint: "give two files with the same extension"}
	}
	dir := path.Join(pairs, strconv.Itoa(r.Number))
	want := map[string][]byte{"good." + exts[0]: data[0], "bad." + exts[1]: data[1]}
	have, err := heldPair(tree, root, dir, r, want)
	if err != nil {
		return extraFiles{}, err
	}
	out := extraFiles{read: []string{r.Good, r.Bad}}
	for i, s := range sides {
		name := path.Join(dir, s.word+"."+exts[i])
		out.written = append(out.written, name)
		was, held := have[name]
		if held && was == apply.DigestBytes(data[i]) {
			continue
		}
		out.targets = append(out.targets, model.Target{Path: name, Before: was, Data: data[i]})
	}
	return out, nil
}

// heldPair is the digest of each file the pair's folder holds already, by
// path. A file there that is not one of want's names, or that holds other
// bytes, is a refusal: the number is another pair's.
func heldPair(tree port.Tree, root model.Root, dir string, r model.AddPair, want map[string][]byte) (map[string]model.Digest, error) {
	entries, err := tree.List(root, dir, model.Every)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}
	used := &lifecycle.Refusal{Msg: fmt.Sprintf("%s holds other examples, so pair %d of %s is another pair", dir, r.Number, r.ID),
		Hint: "leave --number out for the next free one, or give one whose folder is not there"}
	out := map[string]model.Digest{}
	for _, e := range entries {
		if e.Dir {
			continue
		}
		data, ok := want[path.Base(e.Path)]
		if !ok || e.Size != int64(len(data)) {
			return nil, used
		}
		b, err := tree.Read(root, e.Path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Path, err)
		}
		if d := apply.DigestBytes(b); d == apply.DigestBytes(data) {
			out[e.Path] = d
			continue
		}
		return nil, used
	}
	return out, nil
}

// example reads one side of a pair from the root, at most proof.MostExample
// bytes, and its extension: the pair's language, letters and digits after
// the file name's last dot.
func example(tree port.Tree, root model.Root, word, from string) ([]byte, string, error) {
	refuse := func(hint, format string, args ...any) error {
		return &lifecycle.Refusal{Msg: fmt.Sprintf(format, args...), Hint: hint}
	}
	if from == "" {
		return nil, "", refuse("give the "+word+" example with --"+word+" <file>", "no %s file is given", word)
	}
	ext := strings.TrimPrefix(path.Ext(path.Base(from)), ".")
	if ext == "" || strings.ContainsFunc(ext, notWordRune) {
		return nil, "", refuse("name the file with the extension of its language, such as .go or .json", "the %s file %s has no extension of letters and digits, which says the pair's language", word, from)
	}
	b, err := tree.ReadWithin(root, from, proof.MostExample, port.SoleName)
	switch {
	case err == nil:
		return b, ext, nil
	case errors.Is(err, fs.ErrNotExist):
		return nil, "", refuse("give the file's path from the repository's root", "the %s file %s is not there", word, from)
	case errors.Is(err, port.ErrOutside):
		return nil, "", refuse("give a file inside the repository", "the %s file %s is outside the repository", word, from)
	case errors.Is(err, pluginbundle.ErrOverBound):
		return nil, "", refuse(fmt.Sprintf("a pair's file holds at most %d bytes: give a smaller example", proof.MostExample), "the %s file %s is over %d bytes", word, from, proof.MostExample)
	case errors.Is(err, port.ErrManyNames):
		return nil, "", refuse("give a file with one name, not one hard-linked", "the %s file %s has more than one name", word, from)
	}
	return nil, "", fmt.Errorf("read %s: %w", from, err)
}

// confinePairPath refuses a binding's pair path that proof would not place:
// one that is not relative, clean and inside the fixture (proof.Confine). A
// nil or empty path is none, and holds.
func confinePairPath(p *string) error {
	if p == nil || *p == "" || proof.Confine(*p) == nil {
		return nil
	}
	return &lifecycle.Refusal{Msg: fmt.Sprintf("the pair path %q does not name a place inside the fixture", *p),
		Hint: "give a relative path with no empty, \".\" or \"..\" part, such as src/bad.go"}
}

// notWordRune is a rune an extension of letters and digits does not hold.
func notWordRune(c rune) bool {
	return (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9')
}
