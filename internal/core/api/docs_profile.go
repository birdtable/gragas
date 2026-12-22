package coreapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/publish"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const profilesDir = "profiles"

// LoadDocsProfile answers the docs profile called name: the project's
// profiles/<name>.json, else the rulebook's, else the one shipped with the
// engine. A root that is "" is not looked in. rb is the store the caller has
// open: the columns a profile names are the columns it holds. A name no place
// knows, and a profile that is refused, are findings.
func LoadDocsProfile(ctx context.Context, p port.Ports, rb port.Rulebook, name string, project, rulebook model.Root) (model.DocsProfile, []publish.Finding, error) {
	none := model.DocsProfile{Name: name}
	file := path.Join(profilesDir, name+".json")
	data, err := []byte(nil), error(fs.ErrNotExist)
	if publish.DocsName(name) {
		data, err = readDocsProfile(p, file, project, rulebook)
	}
	if errors.Is(err, fs.ErrNotExist) {
		known, err := docsProfiles(p, project, rulebook)
		if err != nil {
			return none, nil, err
		}
		return none, []publish.Finding{{Msg: fmt.Sprintf("no docs profile is called %q; the known ones are %s",
			name, strings.Join(known, ", "))}}, nil
	}
	if err != nil {
		return none, nil, fmt.Errorf("read %s: %w", file, err)
	}
	has, err := publishedColumns(ctx, rb)
	if err != nil {
		return none, nil, err
	}
	if line, ok := notJSON(data); ok {
		return none, []publish.Finding{{File: file, Line: line, Msg: "a profile is JSON, and this is not"}}, nil
	}
	profile, bad := publish.ReadDocsProfile(file, name, data, has)
	return profile, bad, nil
}

// notJSON answers the line where data stops being JSON.
func notJSON(data []byte) (int, bool) {
	var v any
	err := json.Unmarshal(data, &v)
	if err == nil {
		return 0, false
	}
	at := len(data)
	if syntax, ok := errors.AsType[*json.SyntaxError](err); ok {
		at = min(at, int(syntax.Offset))
	}
	return 1 + bytes.Count(data[:at], []byte("\n")), true
}

// readDocsProfile reads file from the first root that holds it, else from the
// assets. A file no place holds matches fs.ErrNotExist.
func readDocsProfile(p port.Ports, file string, roots ...model.Root) ([]byte, error) {
	for _, root := range roots {
		if root == "" {
			continue
		}
		data, err := p.Tree.Read(root, file)
		if err == nil {
			return data, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("from a root: %w", err)
		}
	}
	data, err := p.Assets.Read(file)
	if err != nil {
		return nil, fmt.Errorf("from the assets: %w", err)
	}
	return data, nil
}

// docsProfiles are the names of the profiles the three places hold, sorted.
func docsProfiles(p port.Ports, roots ...model.Root) ([]string, error) {
	files, err := p.Assets.List(profilesDir)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", profilesDir, err)
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		entries, err := p.Tree.List(root, profilesDir, model.Every)
		if err != nil {
			return nil, fmt.Errorf("list %s: %w", profilesDir, err)
		}
		for _, e := range entries {
			files = append(files, e.Path)
		}
	}
	var names []string
	for _, f := range files {
		name, ok := strings.CutSuffix(path.Base(f), ".json")
		if ok && path.Dir(f) == profilesDir && publish.DocsName(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// publishedColumns answers whether "table.column" is in a published table or
// view of the store rb.
func publishedColumns(ctx context.Context, rb port.Rulebook) (func(string) bool, error) {
	published := map[string]bool{}
	for _, t := range contract.Tables() {
		published[t.Name] = true
	}
	for _, v := range link.StandingDefinitions() {
		published[v.Name] = true
	}
	rows, err := rb.Select(ctx, "SELECT table_name, column_name FROM information_schema.columns")
	if err != nil {
		return nil, fmt.Errorf("read the store's columns: %w", err)
	}
	columns := map[string]bool{}
	for _, row := range rows.Rows {
		table, ok := row[0].(string)
		column, named := row[1].(string)
		if ok && named && published[table] {
			columns[table+"."+column] = true
		}
	}
	return func(c string) bool { return columns[c] }, nil
}

// ShippedDocsProfiles are the names of the profiles the build ships, held to
// the assets by a test.
func ShippedDocsProfiles() []string { return []string{"docusaurus", "markdown"} }
