package coreapi

import (
	"errors"
	"fmt"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// factFiles is rows as the files of the project's tables, one row a line.
func factFiles(rows project.Rows) ([]model.StoreFile, error) {
	names := contract.ProjectTableFiles()
	var out []model.StoreFile
	add := func(table string, lines []any) error {
		var data []byte
		for _, line := range lines {
			b, err := jsonl.Marshal(line)
			if err != nil {
				return fmt.Errorf("facts: write a row of %s: %w", table, err)
			}
			data = append(data, b...)
		}
		out = append(out, model.StoreFile{Name: names[table], Data: data})
		return nil
	}
	err := errors.Join(
		add("packages", anyRows(rows.Packages)),
		add("files", anyRows(rows.Files)),
		add("file_tags", anyRows(rows.FileTags)),
		add("package_tags", anyRows(rows.PackageTags)),
		add("rule_answers", anyRows(rows.Answers)),
		add("rule_globs", anyRows(rows.Globs)),
		add("glob_files", anyRows(rows.GlobFiles)),
	)
	return out, err
}

func anyRows[T any](rows []T) []any {
	out := make([]any, len(rows))
	for i, r := range rows {
		out[i] = r
	}
	return out
}

// skippedScope is the scope of a package's tags under the lines of take and
// skip of the pin and of the packages' pins.
// The tables hold no aliases, so a line is matched by its rule's id.
func skippedScope(l project.Loaded, rules []model.Rule, day string, imp project.Implications) func([]string) project.Scope {
	skips := project.SkipsByRuleID(l.Pin.Skips, rules)
	return func(tags []string) project.Scope {
		return project.ScopeFrom(tags).Implying(imp).Under(l.Folder, project.TakeOf(l.Pin, rules), skips, day)
	}
}
