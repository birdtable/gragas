package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TablesEntity is the entity of the finding that says the store refused a
// rulebook's table files.
const TablesEntity = "rulebook tables"

// ValidateRulebook loads the rulebook's files into the store with the
// published tables, every rule over them (contract.TableChecks) and the standing
// definitions, which read the published tables alone (the views that answer
// which rules apply read the project's facts, which a validate does not load), so the store refuses rows that break a key or a rule, and
// closes it. The error is the store's, wrapped, and matches whatever the
// store's refusal matches.
func ValidateRulebook(ctx context.Context, s port.Store, files []model.StoreFile) error {
	rb, err := loadTables(ctx, s, files)
	if err != nil {
		return fmt.Errorf("validate: the rulebook does not load: %w", err)
	}
	if err := rb.Close(); err != nil {
		return fmt.Errorf("validate: close the store: %w", err)
	}
	return nil
}

// tableFiles are the rulebook's table files and the folder that holds them: the
// one with the rulebook table's file, found by its name alone. A repository
// with no such file is read at its root. The files are in name order, and one
// that is absent is left out.
func tableFiles(tree port.Tree, root model.Root) (string, []model.StoreFile, error) {
	names := contract.TableFiles()
	dir, err := format.FindTables(tree, root, names["rulebook"])
	// Under a rulebook in the old form, table books deeper than it are fixtures.
	if at, found := findBook(tree, root); found == nil && !at.tables {
		dir, err = "", nil
	}
	if err != nil && !errors.Is(err, format.ErrNoBook) {
		return "", nil, fmt.Errorf("find the rulebook's folder: %w", err)
	}
	var files []model.StoreFile
	for _, name := range slices.Sorted(maps.Values(names)) {
		data, err := tree.Read(root, path.Join(dir, name))
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return "", nil, fmt.Errorf("read %s: %w", path.Join(dir, name), err)
		default:
			files = append(files, model.StoreFile{Name: name, Data: data})
		}
	}
	return dir, files, nil
}

// ValidateTables reads the rulebook's table files through the Tree and has
// the Store check them (ValidateRulebook). A rulebook without the files holds
// empty tables. A rulebook the store refuses (port.ErrRulebookRefused) is one finding that carries
// the store's words, after the folder's name where the files are not at the root; a file that cannot be read, a context that is over, a
// failure of the engine during the load are errors, so no run passes for want of a check.
// The store's words quote rows' ids, so the finding and the errors are said with
// each name of the list at namesFile hidden.
func ValidateTables(ctx context.Context, p port.Ports, root model.Root, namesFile string) ([]model.Finding, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	names, _, err := readBookNames(p.Owned, namesFile)
	if err != nil {
		return nil, err
	}
	dir, files, err := tableFiles(p.Tree, root)
	if err != nil {
		return nil, maskErr(names, fmt.Errorf("validate: %w", err))
	}
	if err := ValidateRulebook(ctx, p.Store, files); err != nil {
		if !errors.Is(err, port.ErrRulebookRefused) {
			return nil, maskErr(names, err)
		}
		checks, cerr := loadChecks()
		if cerr != nil {
			return nil, maskErr(names, cerr)
		}
		found := refusedTables(dir, files, checks, err)
		for i := range found {
			maskTableFinding(&found[i], names.Mask)
		}
		return found, nil
	}
	return savedQueryFindings(p.Assets, files, names.Mask)
}

// savedQueryFindings are the findings of the rulebook's saved queries. The
// shipped queries are read only for a rulebook that has a file of its own.
func savedQueryFindings(assets port.Assets, files []model.StoreFile, mask func(string) string) ([]model.Finding, error) {
	own := contract.TableFiles()["saved_queries"]
	if !slices.ContainsFunc(files, func(f model.StoreFile) bool { return f.Name == own }) {
		return nil, nil
	}
	_, findings, err := SavedQueries(assets, files)
	if err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	for i := range findings {
		maskTableFinding(&findings[i], mask)
	}
	return findings, nil
}

// maskTableFinding is f with mask over every member that holds text: the file
// is a path of the rulebook's folder, and a fix may quote a row.
func maskTableFinding(f *model.Finding, mask func(string) string) {
	f.Entity, f.File, f.Msg, f.Fix = mask(f.Entity), mask(f.File), mask(f.Msg), mask(f.Fix)
}
