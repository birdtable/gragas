package coreapi

// Which checker code a proof loads. A proof has no release and no installed
// package: it loads the rulebook's own build, checkers/<name>/ below the
// folder the cell is keyed from, through the package the rulebook's repository
// links to itself. A checker it cannot say that of has its rules not run.

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// rootPackageFile is the file Node reads of the folder a package is linked to.
const rootPackageFile = "package.json"

// proveCheckers is what a proof says of the checkers of code that the bindings
// of its book name.
type proveCheckers struct {
	tree port.Tree
	// root is the repository's, whose node_modules a run links, and home the
	// folder whose checkers/ holds the code.
	root, home model.Root
	rulebook   string
	say        proof.Say
	// sent is the digest of each checker the plugin is told of, by name, and
	// refused why each other one is not loaded.
	sent    map[string]model.Digest
	refused map[string]string
	// raised is why each binding of a checker that is sent is not run all the
	// same, by the binding's text.
	raised map[string]string
	// names are the checker of each binding, by the binding's text.
	names map[string]string
	// takes are the manifests of the served plugins that load checker code, by
	// tool.
	takes map[string]plugin.Tool
}

// checkedBy are the checkers the bindings of the tools in takes name, by the
// binding's text.
func checkedBy(rules []model.Rule, takes map[string]plugin.Tool) map[string]string {
	out := map[string]string{}
	for _, r := range rules {
		for _, b := range r.Bindings {
			if _, ok := takes[b.Tool]; ok && b.Checker != "" {
				out[proof.BindingText(b.Ref(r.ID))] = b.Checker
			}
		}
	}
	return out
}

// checkerAsk is what a proof has read when the checkers are judged: the
// repository's folder and the rulebook's below it, the plugins served, the
// pairs' examples and the rules chosen.
type checkerAsk struct {
	root, dir model.Root
	rep       BookReport
	served    map[string]port.Plugin
	pairs     []proof.Pair
	chosen    map[model.RuleID]bool
	// level is the one the run was asked for.
	level model.Level
}

// proveChain is the rulebook's book and chain without the bindings whose
// checker is not loaded, so they are in no preset and no job, with what was
// judged of the checkers and a line for each binding of chosen left out. With
// no plugin that loads checker code, no checker is judged.
func proveChain(ctx context.Context, p port.Ports, read checkerAsk) (book model.Book, chain model.Chain, checks proveCheckers, unloaded []string, err error) {
	book = read.rep.Book
	if checks, err = checkersProved(p.Tree, read.root, read.dir, read.rep, read.served, read.pairs); err != nil {
		return book, chain, checks, nil, err
	}
	if read.level == model.Sandboxed {
		checks.notSandboxed(heldLevel(p.Sandbox, model.Isolated) == model.Sandboxed)
	}
	checks.raise(p.FileNames, read.rep.Book.Rules, read.pairs)
	book.Rules, unloaded = checks.without(book.Rules, read.chosen)
	book, chain, err = presetChain(ctx, p, read.root, book)
	return book, chain, checks, unloaded, err
}

// checkersProved judges each checker a binding of the book names for a tool
// whose plugin in served loads checker code, over the examples of pairs.
func checkersProved(tree port.Tree, root, dir model.Root, rep BookReport, served map[string]port.Plugin, pairs []proof.Pair) (proveCheckers, error) {
	c := proveCheckers{tree: tree, root: root, home: rep.checkerHome(root, dir), rulebook: rep.Book.Identity.Name, say: rep.say,
		sent: map[string]model.Digest{}, refused: map[string]string{}, raised: map[string]string{}, takes: map[string]plugin.Tool{}}
	of := map[string]string{}
	for _, r := range rep.Book.Rules {
		for _, b := range r.Bindings {
			pl, ok := served[b.Tool]
			if !ok || b.Checker == "" {
				continue
			}
			loads, err := c.importedBy(pl.Manifest(), b.Checker)
			if err != nil {
				return c, err
			}
			if loads {
				c.takes[b.Tool], of[b.Checker] = pl.Manifest(), b.Tool
			}
		}
	}
	c.names = checkedBy(rep.Book.Rules, c.takes)
	for _, name := range slices.Compact(slices.Sorted(maps.Values(c.names))) {
		why, err := c.why(name, c.takes[of[name]], rep, pairs)
		if err != nil {
			return c, err
		}
		if why != "" {
			c.refused[name] = why
			continue
		}
		d, err := c.digest(name)
		if err != nil {
			return c, err
		}
		c.sent[name] = d
	}
	return c, nil
}

// notSandboxed refuses each checker that would be loaded, for a run at the
// sandboxed level: Node reads the package.json of the folder it loads the code
// from, which is a file, and the sandbox grants folders alone. The run would
// start and fail in Node's words. held is that the settings hold every
// program to that level, so no --level gets the code run.
func (c proveCheckers) notSandboxed(held bool) {
	way := "--level isolated runs it"
	if held {
		way = "the settings key sandbox set to none runs it"
	}
	for name := range c.sent {
		c.refused[name] = "at the sandboxed level Node cannot read the rulebook's " + rootPackageFile +
			", which it needs to load the code: " + way
		delete(c.sent, name)
	}
}

// raise refuses each binding of a checker whose example has the name of a
// config file the tool runs as code: it is run at the sandboxed level
// whatever was asked (byName), where no checker loads.
func (c proveCheckers) raise(names port.FileNames, rules []model.Rule, pairs []proof.Pair) {
	for _, r := range rules {
		for _, b := range r.Bindings {
			i := slices.IndexFunc(pairs, func(p proof.Pair) bool { return p.Rule == r.ID && p.Number == b.Pair })
			m, takes := c.takes[b.Tool]
			if _, sent := c.sent[b.Checker]; !sent || !takes || i < 0 {
				continue
			}
			example := proof.Case{Rule: r.ID, Binding: b, Pair: pairs[i]}
			if proof.Places(example) && slices.ContainsFunc(placedPaths(example), func(at string) bool { return namesCodeConfig(names, m.CodeConfigs, at) }) {
				c.raised[proof.BindingText(b.Ref(r.ID))] = "its example has the name of a config file the tool runs as code, so it is run at the sandboxed level, " +
					"where Node cannot read the rulebook's " + rootPackageFile + ", which it needs to load the code: give the example another name"
			}
		}
	}
}

// why is why the checker name is not loaded, "" where it is.
func (c proveCheckers) why(name string, m plugin.Tool, rep BookReport, pairs []proof.Pair) (string, error) {
	switch {
	case slices.ContainsFunc(rep.Checkers, func(d model.Checker) bool { return d.Name == name && d.From != "" }):
		return "it is the checker of another rulebook, and prove loads the rulebook's own alone", nil
	case !slices.Contains(m.Needs, plugin.FeatureEntryChecker):
		return fmt.Sprintf("the plugin %s@%s does not need %s, so it takes no checker code", m.Name, m.Version, plugin.FeatureEntryChecker), nil
	case !release.PackageName(c.rulebook):
		return "the rulebook's name is no package name", nil
	case m.ResolveFrom == nil || *m.ResolveFrom != packagesFolder:
		return "the plugin does not have a run resolve from " + packagesFolder, nil
	}
	if why, err := c.loads(name); err != nil || why != "" {
		return why, err
	}
	return c.nearer(name, rep.Book.Rules, pairs)
}

// digest is the digest of the files of the checker name, as a cell is keyed.
func (c proveCheckers) digest(name string) (model.Digest, error) {
	code, err := proof.CheckerCode(c.say, c.tree, c.home, []model.Rule{{Bindings: []model.Binding{{Checker: name}}}})
	if err != nil {
		return "", fmt.Errorf("read the checkers' code: %w", err)
	}
	return code[name], nil
}

// without is rules without the bindings whose checker is not loaded; said names
// each of the chosen rules', with why.
func (c proveCheckers) without(rules []model.Rule, chosen map[model.RuleID]bool) (out []model.Rule, said []string) {
	out = slices.Clone(rules)
	for i, r := range out {
		out[i].Bindings = slices.DeleteFunc(slices.Clone(r.Bindings), func(b model.Binding) bool {
			why, refused := c.refused[b.Checker]
			if !refused {
				why, refused = c.raised[proof.BindingText(b.Ref(r.ID))]
			}
			if _, takes := c.takes[b.Tool]; !takes || !refused {
				return false
			}
			if chosen == nil || chosen[r.ID] {
				said = append(said, c.saidOf(string(r.ID)+" ("+b.Tool+" "+b.Key+")", b.Checker, why))
			}
			return true
		})
	}
	return out, said
}

// saidOf is the line that says a binding was not run for its checker.
func (c proveCheckers) saidOf(binding, name, why string) string {
	return saidSentence(fmt.Sprintf("%s: not run: the checker %s is not loaded: %s", binding, model.ShownApart(name), why), c.say)
}

// after drops each cell of a checker that no longer is what was loaded: its
// files or the link changed while the run went on. said names them.
func (c proveCheckers) after(cells []model.Cell) (kept []model.Cell, said []string, err error) {
	changed := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(c.sent)) {
		why, err := c.loads(name)
		if err != nil {
			return nil, nil, err
		}
		if why == "" {
			d, err := c.digest(name)
			if err != nil {
				return nil, nil, err
			}
			if d != c.sent[name] {
				why = "its files changed while the run went on"
			}
		}
		if why != "" {
			changed[name] = why
		}
	}
	for _, cell := range cells {
		name := c.names[cell.Binding]
		if why, ok := changed[name]; ok {
			said = append(said, c.saidOf(cell.Binding, name, why))
			continue
		}
		kept = append(kept, cell)
	}
	return kept, said, nil
}

// tellCheckers has each plugin of served that loads checker code told on each
// entry of a build where the checker code of rules stands.
func tellCheckers(served map[string]port.Plugin, rules []model.Rule, rulebook string, sent map[string]model.Digest, takes map[string]plugin.Tool) {
	for tool := range takes {
		at := map[[2]string]string{}
		for _, r := range rules {
			for _, b := range r.Bindings {
				if _, told := sent[b.Checker]; told && b.Tool == tool {
					at[[2]string{b.Key, string(b.Target)}] = b.Checker
				}
			}
		}
		if pl, ok := served[tool]; ok && len(at) > 0 {
			served[tool] = toldChecker{Plugin: pl, rulebook: rulebook, at: at}
		}
	}
}

// toldChecker is a plugin whose build requests say where checker code stands.
type toldChecker struct {
	port.Plugin

	rulebook string
	// at is the checker of an entry, by its key and target.
	at map[[2]string]string
}

// Build asks the plugin with the checker set on each entry that has one.
func (p toldChecker) Build(ctx context.Context, in plugin.BuildRequest) (plugin.BuildResponse, error) {
	for _, pkg := range in.Packages {
		for i := range pkg.Entries {
			e := &pkg.Entries[i]
			if name, ok := p.at[[2]string{e.Key, string(e.Target)}]; ok {
				e.Checker = &plugin.BuildChecker{Package: p.rulebook, Folder: path.Join(model.CheckersDir, name)}
			}
		}
	}
	out, err := p.Plugin.Build(ctx, in)
	if err != nil {
		return out, fmt.Errorf("build: %w", err)
	}
	return out, nil
}
