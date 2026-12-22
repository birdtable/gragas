package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// SettingsInForce is the settings of one call: gragas's own, then rulebook's
// settings rows, then the settings file of the project whose files projectFS
// reads, then flags, a flag not given left out. A project file it cannot hold
// in full is findings, and what it can hold still counts.
func SettingsInForce(ctx context.Context, rulebook port.Rulebook, projectFS fs.FS, flags map[string]int) (model.Settings, []model.Finding, error) {
	rows, err := rulebook.Select(ctx, "SELECT name, value FROM settings")
	if err != nil {
		return model.Settings{}, nil, fmt.Errorf("read the rulebook's settings: %w", err)
	}
	book := map[string]int{}
	for _, row := range rows.Rows {
		name, named := row[0].(string)
		value, numbered := row[1].(int64)
		if !named || !numbered {
			return model.Settings{}, nil, fmt.Errorf("read the rulebook's settings: a row holds %T and %T, not a name and a number", row[0], row[1])
		}
		book[name] = int(value)
	}
	own, findings, err := projectSettings(projectFS)
	if err != nil {
		return model.Settings{}, nil, err
	}
	return project.ResolveSettings(book, own, flags), findings, nil
}

// projectSettings reads the settings file of the project whose files fsys
// reads; a project with no file sets nothing.
func projectSettings(fsys fs.FS) (map[string]int, []model.Finding, error) {
	data, err := fs.ReadFile(fsys, project.SettingsPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", project.SettingsPath, err)
	}
	values, refused := project.ReadSettings(data)
	var findings []model.Finding
	for _, f := range refused {
		findings = append(findings, model.Finding{Entity: f.Path, Msg: f.Msg, File: f.Path, Line: f.Line})
	}
	return values, findings, nil
}
