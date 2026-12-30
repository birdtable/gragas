// Package layers is the domain of a Go program's layer table: the one file
// that names its packages, the layer each sits in and what each may import
// (arch.layers.1, .8, .9). It reads the table, answers what may import what,
// and renders from it the layer document and the depguard rows of the lint
// file, so neither is written by hand.
package layers

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	hatch "github.com/birdtable/hatch/layers"

	"github.com/birdtable/gragas/internal/ordered"
)

// File is the table's file, from the repository root.
const File = "layers.yaml"

// The kinds of layer (arch.ports.1), as hatch/layers reads them.
const (
	KindPure    = hatch.KindPure
	KindEdge    = hatch.KindEdge
	KindHost    = hatch.KindHost
	KindStandIn = hatch.KindStandIn
	KindTests   = hatch.KindTests
)

// ErrTable is a layer table that cannot be read as one.
var ErrTable = hatch.ErrTable

// milestone is a milestone of the architecture's phasing.
var milestone = regexp.MustCompile("^M(0[ab]|[1-9]|10)$")

// taskID is a task of a milestone: a milestone, a hyphen and a number.
var taskID = regexp.MustCompile("^M(0[ab]|[1-9]|10)-[0-9]+$")

// Table is a program's layer table.
type Table struct {
	// Module is the module path every package path is relative to.
	Module string
	// tree is the packages of the repository, set by WithTree: with it, a
	// pattern is written as one rule for each package it holds.
	tree []string
	// DocFile, LintFile and EslintFile are the files the table renders, from
	// the repository root.
	DocFile, LintFile, EslintFile string
	// LintBase and LintProject are the two files the lint file is joined from
	// with the table: the shared base, and the project's overrides.
	LintBase, LintProject string
	// About is the document's opening paragraph.
	About string
	// Rows are the layers, in the order written.
	Rows []Row
	// Effects are the packages only an edge or an adapter imports, and the
	// reason a breach says.
	Effects    []string
	EffectsWhy string
	// EffectCalls are calls, as package path dot name, that reach the world
	// from a package a pure layer may import.
	EffectCalls []string
	// External is every library and its one owner.
	External []External
	// Shared is the shared registry, gate/shared.json, whose bans the lint
	// file holds; nil renders none (arch.shared.8).
	Shared *Shared
	// Ports are the ports, with their adapters and fake.
	Ports Ports
	// Programs are the outside programs, each with the one adapter package
	// that starts it (arch.ports.6, cli.process.1).
	Programs []Program
	// Platform is the words no core file holds: system roots, OS tools and
	// OS names (arch.ports.4, arch.ports.5).
	Platform Platform
	// Source is what the source test holds core and cli files to.
	Source Source
	// Contexts are the bounded contexts, whose packages refuse one another
	// (arch.ports.8).
	Contexts Contexts
	// Explorer is the TypeScript workspace's modules and their allowed imports.
	Explorer Explorer
}

// Contexts are the bounded contexts: each is the package internal/core/<name>,
// and no one of them imports another.
type Contexts struct {
	Why   string
	Names []string
}

// Explorer is the explorer workspace's modules, each with the modules it may
// import.
type Explorer struct {
	Why     string
	Modules []Module
}

// Module is one module of the explorer. A name ending in /* stands for each
// folder below it, which may not import one another.
type Module struct {
	Name, Path string
	May        []string
}

// Row is one layer.
type Row struct {
	Layer, Kind string
	// Packages are the layer's packages, relative to the module.
	Packages []string
	// Patterns are folders whose every package below joins the layer, written
	// folder/...: a new package there is no new line (the layer holds the
	// folder). A pattern is also a name a row may list in May.
	Patterns []string
	// Carves are the packages another row lists that this row's patterns hold
	// and the row gives up: each is held by its own row, and the table says so
	// here, so a package taken out of a pattern shows in the diff.
	Carves []string
	// Holds says what the packages hold; Template where the template puts
	// the layer, or why it sits where it does.
	Holds, Template string
	// May are the packages of the module the layer's packages may import,
	// beside their own and the stand-ins.
	May []string
	// Std are the standard packages a pure layer's non-test files may
	// import, each exactly: an allow list (arch.ports.1).
	Std []string
	// Why is the reason a forbidden import says.
	Why string
	// Until is the milestone by which a temporary row is gone, or empty.
	Until string
	// Product is why the row's packages stay in this program, and
	// Home is the platform repository they belong to; a row names at most one.
	Product, Home string
}

// Also is one other owner of a library: Until is the task that ends it, Why the
// reason it stays when no task does, and Files narrows it to some of its files.
type Also = hatch.Also

// TestsOnly is the item of Files that stands for an owner's test files.
const TestsOnly = hatch.TestsOnly

// alsoGlobs are the depguard file globs of an also's owner, to be spared the
// ban: its whole folder when Files names nothing, else the files it names.
func alsoGlobs(a Also) []string {
	if len(a.Files) == 0 {
		return []string{"!**/" + a.Owner + "/*.go"}
	}
	out := make([]string, 0, len(a.Files))
	for _, f := range a.Files {
		if f == TestsOnly {
			f = "*_test.go"
		}
		out = append(out, "!**/"+a.Owner+"/"+f)
	}
	return out
}

// External is a library, by import path prefix, and the one package that
// imports it; Owner is "" for a library imported nowhere.
type External struct {
	Path, Owner, Why string
	// Within are patterns (folder/...) whose every package may import the
	// library beside the owner.
	Within []string
	// Also are the other owners: packages that import the library beside the
	// owner. One that is going names the task that moves it off (Until, a
	// task's id); one that stays says why. An also that no longer imports the
	// library fails the layer test, so a row cannot outlive its move.
	Also []Also
	// Pure is a library a pure package may import.
	Pure bool
	// Replaces are the import paths this library took the place of: each is
	// banned by name in every file, and the failure says what to import
	// instead (supply.intake.1).
	Replaces []string
	// TestsOnly is a library nothing but a test file imports (tests: only):
	// the owner and each also that names no files are spared in their test
	// files alone, so a non-test file that imports it is refused.
	TestsOnly bool
}

// OwnerGlob is the depguard file glob of the owner, to be spared the ban:
// its whole folder, or its test files when the row is tests only.
func (e External) OwnerGlob() string {
	if e.TestsOnly {
		return "!**/" + e.Owner + "/*_test.go"
	}
	return "!**/" + e.Owner + "/*.go"
}

// Ports are the port package's ports.
type Ports struct {
	// Fake is the stand-in that fills every port.
	Fake string
	// Carries are the port package's other interfaces.
	Carries []string
	List    []Port
}

// Platform is the words of one system or another: path roots a core file
// never starts a string with, OS tools and OS names it never names.
type Platform struct {
	Roots, Tools, Names []string
	// Homes are system folders below a home: Library/LaunchAgents.
	Homes []string
}

// Source is the source test's table: the folders whose Go strings and names
// stay free of any rulebook or tool (arch.ports.2), the shape of a rule id,
// the tools and their config formats, the package names the template
// refuses (arch.structure.7), the line limit of one layer's files, and the
// init functions outside main, which only fall.
type Source struct {
	Scope, Tools, Formats, Refused []string
	RuleID                         string
	LimitLayer                     string
	LimitLines, Inits              int
}

// Program is an outside program and the one adapter package that starts it.
// The adapter is a host package that exists: a program joins the table in the
// pull request that builds its adapter.
type Program struct {
	Name, Adapter string
	// File is the one file of the adapter that starts the program, when the
	// package is not the only place that may import os/exec: "" is the whole
	// package.
	File string
	// Via is the library, an external row the adapter owns, that starts the
	// program for the adapter: the adapter checks the path and hands it on,
	// and starts nothing of its own, so no exclusion is written for it and
	// it may not import os/exec. "" is the adapter starting it itself.
	Via string
}

// Port is one port, the subject it is, and the adapter that fills it.
type Port struct {
	Name, Subject, Adapter, Why string
}

// Parse reads the table from data: hatch/layers reads what it knows and holds
// it to itself, then this package reads its own keys and holds those. An error
// matches ErrTable.
func Parse(data []byte) (*Table, error) {
	// the keys of this program's table that the library does not read: it
	// admits them, and this package reads and holds them
	h, err := hatch.Parse(data, hatch.Extra("ports", "platform", "source", "contexts", "explorer", "renders.eslint",
		"layers.template", "layers.until", "layers.product", "layers.home", "external.tests", "programs.via"))
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	v, err := ordered.ParseYAML(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTable, err)
	}
	doc, ok := v.(*ordered.Map)
	if !ok {
		return nil, fmt.Errorf("%w: not a mapping", ErrTable)
	}
	p := &parser{}
	t := p.table(h, doc)
	p.check(t)
	if len(p.bad) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrTable, strings.Join(p.bad, "; "))
	}
	return t, nil
}

// parser gathers the problems of one table.
type parser struct {
	bad []string
}

func (p *parser) add(line int, format string, args ...any) {
	p.bad = append(p.bad, fmt.Sprintf("line %d: ", line)+fmt.Sprintf(format, args...))
}

// keys refuses a key of m not in known, and a missing one of need.
func (p *parser) keys(m *ordered.Map, known, need []string) {
	for _, k := range m.Keys() {
		if !slices.Contains(known, k) {
			p.add(m.KeyLine(k), "%s is not a key of the layer table here", k)
		}
	}
	p.need(m, need...)
}

// need refuses a key of keys that m does not hold, or holds empty.
func (p *parser) need(m *ordered.Map, keys ...string) {
	for _, k := range keys {
		if !m.Truthy(k) {
			p.add(m.Line, "%s is missing", k)
		}
	}
}

// productOrHome refuses a row that names both a product and a home: a package
// stays in this program or belongs elsewhere, not both.
func (p *parser) productOrHome(m *ordered.Map) {
	if m.Truthy("product") && m.Truthy("home") {
		p.add(m.KeyLine("product"), "layer %s: a row names a product or a home, not both", m.Str("layer"))
	}
}

// table joins hatch's reading to this program's keys. The rows of doc and of h
// are the same rows in the same order: hatch refuses an item that is no map.
func (p *parser) table(h *hatch.Table, doc *ordered.Map) *Table {
	p.need(doc, "module", "renders", "about", "layers", "effects", "ports", "platform", "source", "contexts", "explorer")
	t := &Table{Module: h.Module, About: h.About, DocFile: h.DocFile, LintFile: h.LintFile, LintBase: h.LintBase, LintProject: h.LintProject,
		Effects: h.Effects, EffectsWhy: h.EffectsWhy, EffectCalls: h.EffectCalls}
	if r := doc.Sub("renders"); r != nil {
		p.need(r, "doc", "lint", "lint-base", "lint-project", "eslint")
		t.EslintFile = r.Str("eslint")
	}
	if e := doc.Sub("effects"); e != nil {
		p.need(e, "why", "packages")
	}
	for i, m := range ordered.Maps(doc.List("layers")) {
		r := h.Rows[i]
		p.need(m, "layer", "kind", "holds", "template", "why")
		p.productOrHome(m)
		if u := m.Str("until"); u != "" && !milestone.MatchString(u) {
			p.add(m.KeyLine("until"), "layer %s: until %q is no milestone (M0a, M0b, M1 to M10)", r.Layer, u)
		}
		if r.Kind == KindPure && !m.Truthy("std") {
			p.add(m.Line, "layer %s: a pure layer, and only a pure layer, lists its standard packages in std", r.Layer)
		}
		t.Rows = append(t.Rows, Row{Layer: r.Layer, Kind: r.Kind, Packages: r.Packages, Patterns: r.Patterns, Carves: r.Carves,
			Holds: r.Holds, May: r.May, Std: r.Std, Why: r.Why,
			Template: m.Str("template"), Until: m.Str("until"), Product: m.Str("product"), Home: m.Str("home")})
	}
	p.externals(h, doc, t)
	if pl := doc.Sub("platform"); pl != nil {
		p.keys(pl, []string{"roots", "tools", "names", "homes"}, []string{"roots", "tools", "names"})
		t.Platform = Platform{Roots: ordered.Strings(pl.List("roots")), Tools: ordered.Strings(pl.List("tools")),
			Names: ordered.Strings(pl.List("names")), Homes: ordered.Strings(pl.List("homes"))}
	}
	t.Source = p.sourceTable(doc)
	t.Contexts, t.Explorer = p.contextsTable(doc), p.explorerTable(doc)
	if ps := doc.Sub("ports"); ps != nil {
		p.keys(ps, []string{"fake", "carries", "list"}, []string{"fake"})
		t.Ports = Ports{Fake: ps.Str("fake"), Carries: ordered.Strings(ps.List("carries"))}
		for _, m := range ordered.Maps(ps.List("list")) {
			p.keys(m, []string{"port", "subject", "adapter", "why"}, []string{"port", "subject", "adapter"})
			t.Ports.List = append(t.Ports.List, Port{Name: m.Str("port"), Subject: m.Str("subject"), Adapter: m.Str("adapter"), Why: m.Str("why")})
		}
	}
	for i, m := range ordered.Maps(doc.List("programs")) {
		pr := h.Programs[i]
		t.Programs = append(t.Programs, Program{Name: pr.Name, Adapter: pr.Adapter, File: pr.File, Via: m.Str("via")})
	}
	return t
}

// check holds this program's keys to the table: the contexts apart from one
// another, the explorer's modules without a cycle, the fake and each port's
// adapter where they belong, and each via a library its adapter owns. What
// hatch/layers holds of the rows it has held already.
func (p *parser) check(t *Table) {
	known := func(pkg string) bool {
		return slices.ContainsFunc(t.Rows, func(r Row) bool {
			return slices.Contains(r.Packages, pkg) || slices.Contains(r.Patterns, pkg)
		}) || slices.ContainsFunc(t.Rows, func(r Row) bool {
			return slices.ContainsFunc(r.Patterns, func(pat string) bool { return Under(pat, pkg) })
		})
	}
	p.contexts(t, known)
	p.explorer(t)
	if r := t.RowOf(t.Ports.Fake); r == nil || r.Kind != KindStandIn {
		p.bad = append(p.bad, fmt.Sprintf("the fake %s is not a stand-in", t.Ports.Fake))
	}
	for _, port := range t.Ports.List {
		if !t.isHost(port.Adapter) {
			p.bad = append(p.bad, fmt.Sprintf("port %s: its adapter %s is not in a host layer", port.Name, port.Adapter))
		}
	}
	p.programs(t)
}

// programs holds each via: a library that starts a program for its adapter is
// one the adapter owns, and no file of the adapter starts it.
func (p *parser) programs(t *Table) {
	for _, pr := range t.Programs {
		if pr.Via != "" && pr.File != "" {
			p.bad = append(p.bad, fmt.Sprintf("program %s: via %s starts it, so no file of the adapter does", pr.Name, pr.Via))
		}
		if pr.Via != "" && !slices.ContainsFunc(t.External, func(e External) bool { return e.Path == pr.Via && e.Owner == pr.Adapter }) {
			p.bad = append(p.bad, fmt.Sprintf("program %s: via %s is no external library its adapter %s owns", pr.Name, pr.Via, pr.Adapter))
		}
	}
}

// view is the table as hatch/layers answers over it. The library knows no key
// of this program's, so what one narrows is applied before it is asked: an also
// of a tests only library names its test files already, and a program a library
// starts for its adapter (via) is left out.
func (t *Table) view() *hatch.Table {
	v := &hatch.Table{Module: t.Module, Effects: t.Effects, Rows: make([]hatch.Row, len(t.Rows))}
	for i, r := range t.Rows {
		v.Rows[i] = hatch.Row{Layer: r.Layer, Kind: r.Kind, Packages: r.Packages, Patterns: r.Patterns, May: r.May, Std: r.Std}
	}
	for _, e := range t.External {
		v.External = append(v.External, hatch.External{Path: e.Path, Owner: e.Owner, Also: e.Also})
	}
	for _, pr := range t.Programs {
		if pr.Via == "" {
			v.Programs = append(v.Programs, hatch.Program{Name: pr.Name, Adapter: pr.Adapter})
		}
	}
	return v
}

// ProgramAdapters are the packages that start an outside program themselves,
// each once, in the order the table names them: a program a library starts
// for its adapter (via) spares no package.
func (t *Table) ProgramAdapters() []string { return t.view().ProgramAdapters() }

// contexts holds the contexts table: each context is the package
// internal/core/<name>, in a layer, and no layer lets a context
// import another (arch.ports.8).
func (p *parser) contexts(t *Table, known func(string) bool) {
	seen := map[string]bool{}
	for _, name := range t.Contexts.Names {
		pkg := ContextPackage(name)
		switch {
		case !contextName.MatchString(name) || name == "api":
			p.bad = append(p.bad, fmt.Sprintf("contexts: %q is no context name", name))
		case seen[name]:
			p.bad = append(p.bad, fmt.Sprintf("contexts: %s is listed twice", name))
		case !known(pkg):
			p.bad = append(p.bad, fmt.Sprintf("contexts: %s is in no layer", pkg))
		}
		seen[name] = true
	}
	ctx := t.ContextPackages()
	for _, r := range t.Rows {
		if !slices.ContainsFunc(r.Packages, func(pk string) bool { return slices.Contains(ctx, pk) }) {
			continue
		}
		for _, m := range r.May {
			if slices.Contains(ctx, m) {
				p.bad = append(p.bad, fmt.Sprintf("layer %s holds a context and may import the context %s: contexts never import one another", r.Layer, m))
			}
		}
	}
}

// explorer holds the explorer table: each module once, each import a module
// of the table and not itself, and no cycle among them (arch.layers.1).
func (p *parser) explorer(t *Table) {
	names := map[string]bool{}
	for _, m := range t.Explorer.Modules {
		if names[m.Name] {
			p.bad = append(p.bad, fmt.Sprintf("explorer: module %s is listed twice", m.Name))
		}
		names[m.Name] = true
	}
	for _, m := range t.Explorer.Modules {
		for _, imp := range m.May {
			switch {
			case imp == m.Name:
				p.bad = append(p.bad, fmt.Sprintf("explorer: module %s may import itself", m.Name))
			case !names[imp]:
				p.bad = append(p.bad, fmt.Sprintf("explorer: module %s may import %s, which is no module", m.Name, imp))
			}
		}
	}
	if cycle := t.Explorer.cycle(); cycle != "" {
		p.bad = append(p.bad, "explorer: imports run in a circle: "+cycle)
	}
}

// cycle is a path of module names that leads back to its start, or empty.
func (e Explorer) cycle() string {
	may := map[string][]string{}
	for _, m := range e.Modules {
		may[m.Name] = m.May
	}
	const (
		visiting = 1
		done     = 2
	)
	state := map[string]int{}
	var walk func(name string, path []string) string
	walk = func(name string, path []string) string {
		switch state[name] {
		case visiting:
			return strings.Join(append(path, name), " -> ")
		case done:
			return ""
		}
		state[name] = visiting
		for _, next := range may[name] {
			if c := walk(next, append(path, name)); c != "" {
				return c
			}
		}
		state[name] = done
		return ""
	}
	for _, m := range e.Modules {
		if c := walk(m.Name, nil); c != "" {
			return c
		}
	}
	return ""
}

// contextName is what a context is called: one lower-case word.
var contextName = regexp.MustCompile("^[a-z]+$")

// ContextPackage is the package of the context name, relative to the module.
func ContextPackage(name string) string { return "internal/core/" + name }

// ContextPackages are the packages of the contexts, in the table's order.
func (t *Table) ContextPackages() []string {
	out := make([]string, len(t.Contexts.Names))
	for i, n := range t.Contexts.Names {
		out[i] = ContextPackage(n)
	}
	return out
}

// RowOf is the row holding pkg, a path relative to the module, or nil when
// no row holds it. A row that lists pkg holds it even where another row's
// pattern reaches it: the listed row carves its package out of the pattern.
func (t *Table) RowOf(pkg string) *Row {
	v := t.view()
	r := v.RowOf(pkg)
	for i := range v.Rows {
		if r == &v.Rows[i] {
			return &t.Rows[i]
		}
	}
	return nil
}

// StandIns are the packages of the stand-in rows.
func (t *Table) StandIns() []string { return t.view().StandIns() }

// May is whether from may import to, both relative to the module: its own
// package, a package its row may import, and, from a test, a stand-in.
func (t *Table) May(from, to string, test bool) bool { return t.view().May(from, to, test) }

// Owner is the library entry whose path is the longest prefix of the import
// path imp, as a path: the entry itself or a folder above it.
func (t *Table) Owner(imp string) (External, bool) {
	best, found := t.view().Owner(imp)
	if !found {
		return External{}, false
	}
	i := slices.IndexFunc(t.External, func(e External) bool { return e.Path == best.Path })
	return t.External[i], true
}

// Effect is whether imp is a package only an edge or an adapter imports.
func (t *Table) Effect(imp string) bool { return t.view().Effect(imp) }

// PureMay is whether a non-test file of pkg, in a pure row, may import imp,
// a path outside the module: one of its row's standard packages, exactly,
// or a pure library pkg owns. Any import of a package outside a pure row is
// true here; the other rows hold it.
func (t *Table) PureMay(pkg, imp string) bool {
	r := t.RowOf(pkg)
	if r == nil || r.Kind != KindPure {
		return true
	}
	if slices.Contains(r.Std, imp) {
		return true
	}
	e, ok := t.Owner(imp)
	return ok && e.pureFor(pkg)
}

// pureFor says a non-test file of pkg may import the pure library e: pkg
// owns it, or an also row names pkg for more than its test files. A pure
// layer's allow list is the whole package's and leaves its test files out,
// so an also of tests alone adds nothing to it, and an also that names some
// files is held to them by the library's own-row deny, which spares only
// those files.
func (e External) pureFor(pkg string) bool {
	if !e.Pure {
		return false
	}
	return e.Owner == pkg || slices.ContainsFunc(e.Also, func(a Also) bool {
		return a.Owner == pkg && !slices.Equal(a.Files, []string{"tests"})
	})
}

// contextsTable reads the contexts: table.
func (p *parser) contextsTable(doc *ordered.Map) Contexts {
	c := doc.Sub("contexts")
	if c == nil {
		return Contexts{}
	}
	p.keys(c, []string{"why", "names"}, []string{"why", "names"})
	return Contexts{Why: c.Str("why"), Names: ordered.Strings(c.List("names"))}
}

// explorerTable reads the explorer: table.
func (p *parser) explorerTable(doc *ordered.Map) Explorer {
	e := doc.Sub("explorer")
	if e == nil {
		return Explorer{}
	}
	p.keys(e, []string{"why", "modules"}, []string{"why", "modules"})
	out := Explorer{Why: e.Str("why")}
	for _, m := range ordered.Maps(e.List("modules")) {
		p.keys(m, []string{"name", "path", "may"}, []string{"name", "path"})
		out.Modules = append(out.Modules, Module{Name: m.Str("name"), Path: m.Str("path"), May: ordered.Strings(m.List("may"))})
	}
	return out
}

// isHost is whether pkg is a package a host row holds.
func (t *Table) isHost(pkg string) bool {
	r := t.RowOf(pkg)
	return r != nil && r.Kind == KindHost
}

// sourceTable reads the source: table.
func (p *parser) sourceTable(doc *ordered.Map) Source {
	s := doc.Sub("source")
	if s == nil {
		return Source{}
	}
	keys := []string{"scope", "rule_id", "tools", "formats", "refused", "limit", "inits"}
	p.keys(s, keys, []string{"scope", "rule_id", "tools", "formats", "refused", "limit"})
	out := Source{Scope: ordered.Strings(s.List("scope")), RuleID: s.Str("rule_id"), Tools: ordered.Strings(s.List("tools")),
		Formats: ordered.Strings(s.List("formats")), Refused: ordered.Strings(s.List("refused"))}
	if _, err := regexp.Compile(out.RuleID); err != nil {
		p.add(s.KeyLine("rule_id"), "source: rule_id is no regular expression: %v", err)
	}
	if l := s.Sub("limit"); l != nil {
		p.keys(l, []string{"layer", "lines"}, []string{"layer", "lines"})
		out.LimitLayer = l.Str("layer")
		n, ok := l.Val("lines").(int64)
		if !ok || n < 1 {
			p.add(l.KeyLine("lines"), "source: limit lines is not a whole number above 0")
		}
		out.LimitLines = int(n)
	}
	n, ok := s.Val("inits").(int64)
	if !ok || n < 0 {
		p.add(s.KeyLine("inits"), "source: inits is not a whole number, 0 or more")
	}
	out.Inits = int(n)
	return out
}

// externals joins hatch's library rows to this program's tests key, and holds
// what hatch takes and this program does not: an empty path, an also whose why
// or until is no text, and an until that is no task.
func (p *parser) externals(h *hatch.Table, doc *ordered.Map, t *Table) {
	for i, m := range ordered.Maps(doc.List("external")) {
		e := h.External[i]
		p.need(m, "path")
		// the library takes a number for a why; this program takes text
		if e.Owner == "" && m.Str("why") == "" {
			p.add(m.Line, "%s: a library with no owner says why", e.Path)
		}
		ext := External{Path: e.Path, Owner: e.Owner, Why: e.Why, Pure: e.Pure, Within: e.Within, Replaces: e.Replaces}
		for j, a := range ordered.Maps(m.List("also")) {
			al := e.Also[j]
			switch {
			case blankKey(a, "until") || blankKey(a, "why"):
				p.add(a.Line, "%s: also %s has a blank until or why", e.Path, al.Owner)
			case al.Until != "" && !taskID.MatchString(al.Until):
				p.add(a.KeyLine("until"), "%s: until %q is no task (M0a-19, M0b-02)", e.Path, al.Until)
			}
			ext.Also = append(ext.Also, al)
		}
		p.testsOnly(m, &ext)
		t.External = append(t.External, ext)
	}
}

// testsOnly reads the tests key of a library: only, and no other word, for a
// library nothing but a test file imports. The also that names no files is
// then its owner's test files, as files: [tests] says.
func (p *parser) testsOnly(m *ordered.Map, ext *External) {
	v, present := m.Get("tests")
	if !present {
		return
	}
	if s, ok := v.(string); !ok || s != "only" {
		p.add(m.KeyLine("tests"), "%s: tests is only, or the key is left out", m.Str("path"))
		return
	}
	if ext.Owner == "" {
		p.add(m.KeyLine("tests"), "%s: tests: only needs an owner, whose test files import it", m.Str("path"))
		return
	}
	ext.TestsOnly = true
	for i := range ext.Also {
		if len(ext.Also[i].Files) == 0 {
			ext.Also[i].Files = []string{TestsOnly}
		}
	}
}

// WideAlsos is a line for each also that covers its owner's whole folder, so
// that a width no row narrowed is seen when the table is rendered.
func (t *Table) WideAlsos() []string { return t.view().WideAlsos() }

// blankKey is whether the map has the key and its text is empty or only spaces.
func blankKey(m *ordered.Map, key string) bool {
	v, ok := m.Get(key)
	if !ok {
		return false
	}
	s, isText := v.(string)
	return !isText || strings.TrimSpace(s) == ""
}

// Wildcard ends a pattern: folder/... is every package below the folder.
const Wildcard = hatch.Wildcard

// IsPattern is whether name is a pattern, folder/..., and not a package.
func IsPattern(name string) bool { return hatch.IsPattern(name) }

// Folder is the folder a pattern names: internal/cli/cmd for internal/cli/cmd/...
func Folder(pattern string) string { return hatch.Folder(pattern) }

// Under is whether pkg is a package below the folder of pattern, at any depth.
func Under(pattern, pkg string) bool { return hatch.Under(pattern, pkg) }

// AlsoOwner is whether pkg is one of the other owners of the library.
func (e External) AlsoOwner(pkg string) bool { return hatch.External{Also: e.Also}.AlsoOwner(pkg) }

// WithinPattern is whether pkg is a package below one of the patterns the
// library may be imported within.
func (e External) WithinPattern(pkg string) bool {
	return hatch.External{Within: e.Within}.WithinPattern(pkg)
}
