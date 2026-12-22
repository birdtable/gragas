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

// settingRefused is a value of a setting that cannot be held.
type settingRefused struct{ Msg string }

func (e *settingRefused) Error() string { return e.Msg }

// SettingsInForce is the settings of one call: gragas's own, then rulebook's
// settings rows, then the settings file of the project whose files projectFS
// reads, then flags, a flag not given left out. A name in the project's file
// that no setting has is a finding, which every caller prints, and the rest
// counts. A value that cannot be held, in the file or in a flag, is an error:
// gragas's own value never stands in for it.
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
	own, findings, refused, err := projectSettings(projectFS)
	if err != nil {
		return model.Settings{}, nil, err
	}
	if len(refused) != 0 {
		f := refused[0]
		return model.Settings{}, nil, &settingRefused{Msg: fmt.Sprintf("%s:%d: %s", f.File, f.Line, f.Msg)}
	}
	for _, name := range model.SettingNames() {
		if v, given := flags[name]; given && v < 1 {
			return model.Settings{}, nil, &settingRefused{Msg: fmt.Sprintf("the flag for %s: %d is not a whole number of 1 or more", name, v)}
		}
	}
	return project.ResolveSettings(book, own, flags), findings, nil
}

// projectSettings reads the settings file of the project whose files fsys
// reads; a project with no file sets nothing.
func projectSettings(fsys fs.FS) (values map[string]int, unknown, refused []model.Finding, err error) {
	data, err := fs.ReadFile(fsys, project.SettingsPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil, nil
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read %s: %w", project.SettingsPath, err)
	}
	values, names, bad := project.ReadSettings(data)
	findings := func(from []project.Finding) []model.Finding {
		var out []model.Finding
		for _, f := range from {
			out = append(out, model.Finding{Entity: f.Path, Msg: f.Msg, File: f.Path, Line: f.Line})
		}
		return out
	}
	return values, findings(names), findings(bad), nil
}
