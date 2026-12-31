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
	rb, err := loadOwnTables(ctx, s, files)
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
	if _, found := findBook(tree, root); errors.Is(found, ErrOldForm) {
		dir, err = "", nil
	}
	if err != nil && !errors.Is(err, format.ErrNoBook) {
		return "", nil, fmt.Errorf("find the rulebook's folder: %w", err)
	}
	// a book with rulebook.json is read as a load reads it: its rule files,
	// guides and rulebook.json are not table files by name
	if _, err := tree.Read(root, path.Join(dir, format.RulebookFile)); err == nil {
		files, err := format.StoreFiles(tree, root, dir, contract.MaxDocument)
		if err != nil {
			return "", nil, fmt.Errorf("read the rulebook's files: %w", err)
		}
		return dir, files, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", nil, fmt.Errorf("read %s: %w", path.Join(dir, format.RulebookFile), err)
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

// writtenFiles are the files of the rulebook folder dir that hold one row a
// line, as they are written, each named by its path under dir.
func writtenFiles(tree port.Tree, root model.Root, dir string) ([]model.StoreFile, error) {
	paths, err := format.BookFiles(tree, root, dir)
	if err != nil {
		return nil, fmt.Errorf("list the rulebook's files: %w", err)
	}
	var files []model.StoreFile
	for _, p := range paths {
		if path.Ext(p) != ".jsonl" {
			continue
		}
		data, err := tree.ReadWithin(root, p, format.MaxTableFile, port.SoleName)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", p, err)
		}
		name, _ := format.Below(dir, p)
		files = append(files, model.StoreFile{Name: name, Data: data})
	}
	return files, nil
}

// ValidateTables reads the rulebook's table files through the Tree and has
// the Store check them (ValidateRulebook). A rulebook without the files holds
// empty tables. A rulebook the store refuses (port.ErrRulebookRefused) is one finding that carries
// the store's words, after the folder's name where the files are not at the root; a file that cannot be read, a context that is over, a
// failure of the engine during the load are errors, so no run passes for want of a check.
// The store's words quote rows' ids, so the finding and the errors are said with
// each login and each name of the list at namesFile hidden.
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
		if isNewer(err) {
			err = fmt.Errorf("%w: %w", ErrNotReady, err)
		}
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
		// Without the sites a row of a rule is said in the store's words.
		sites, serr := ruleSites(dir, files)
		if serr != nil {
			sites = nil
		}
		found := refusedTables(dir, files, sites, checks, err)
		for i := range found {
			found[i] = saidWhole(found[i], loginsThen(names.Mask))
		}
		return found, nil
	}
	return savedQueryFindings(p.Assets, files, loginsThen(names.Mask))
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
		findings[i] = saidWhole(findings[i], mask)
	}
	return findings, nil
}
