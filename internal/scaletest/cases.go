package scaletest

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// cases are the small tables that hold each way a rule applies to a file or is
// exempt there, one rule named for each, and file_rules.sql, which answers it
// the plain way: the rule's scopes, unless an exemption's scope holds the file.
// It is too slow for a view, and is what the view is held to.
//
//go:embed cases
var cases embed.FS

// Cases is the book of the small tables under cases/.
func Cases() (Book, error) {
	b := Book{}
	names := TableFiles()
	for _, t := range append(contract.Tables(), contract.ProjectTables()...) {
		data, err := cases.ReadFile("cases/" + names[t.Name])
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Book{}, fmt.Errorf("scaletest: %w", err)
		}
		b.files = append(b.files, model.StoreFile{Name: names[t.Name], Data: data})
	}
	return b, nil
}

// EveryFileRule answers which rules apply to every file, as the view does and
// as the plain query does.
func EveryFileRule(ctx context.Context, rb port.Rulebook) (view, plain model.StoreRows, err error) {
	query, err := cases.ReadFile("cases/file_rules.sql")
	if err != nil {
		return view, plain, fmt.Errorf("scaletest: %w", err)
	}
	view, errView := rb.Select(ctx, "SELECT path, rule_id, scope_id FROM file_rules ORDER BY ALL")
	plain, errPlain := rb.Select(ctx, string(query))
	return view, plain, errors.Join(errView, errPlain)
}

// EveryPackageRule answers which rules apply to every package.
func EveryPackageRule(ctx context.Context, rb port.Rulebook) (model.StoreRows, error) {
	rows, err := rb.Select(ctx, "SELECT package_id, rule_id, scope_id FROM package_rules ORDER BY ALL")
	if err != nil {
		return model.StoreRows{}, fmt.Errorf("scaletest: the rules of each package: %w", err)
	}
	return rows, nil
}
