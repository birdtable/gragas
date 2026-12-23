package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// settingRefused is a value of a setting that cannot be held.
type settingRefused struct{ Msg string }

func (e *settingRefused) Error() string { return e.Msg }

// SettingsInForce is the settings of one call: gragas's own, then what
// rulebook's own row sets, then the settings file of the project whose files projectFS
// reads, then flags, a flag not given left out. A name in the project's file
// that no setting has is a finding, which every caller prints, and the rest
// counts. A value that cannot be held, in the file or in a flag, is an error:
// gragas's own value never stands in for it. What it says has logins hidden
// and no name of a list, which it is not handed: its callers are tests.
func SettingsInForce(ctx context.Context, rulebook port.Rulebook, projectFS fs.FS, flags map[string]int) (model.Settings, []model.Finding, error) {
	return settingsInForce(ctx, rulebook, projectFS, flags, memberSay(nil))
}

// settingsInForce is SettingsInForce with mask over each word a finding of the
// project's file quotes, before the word is escaped.
func settingsInForce(ctx context.Context, rulebook port.Rulebook, projectFS fs.FS, flags map[string]int, mask func(string) string) (model.Settings, []model.Finding, error) {
	book, err := rulebookSettings(ctx, rulebook)
	if err != nil {
		return model.Settings{}, nil, err
	}
	own, findings, refused, err := projectSettings(projectFS, mask)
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

// rulebookSettings are the settings rulebook's row sets; one it leaves out, and
// a rulebook with no row, set nothing.
func rulebookSettings(ctx context.Context, rulebook port.Rulebook) (map[string]int, error) {
	names := model.SettingNames()
	rows, err := rulebook.Select(ctx, "SELECT "+strings.Join(names, ", ")+" FROM rulebook")
	if err != nil {
		return nil, fmt.Errorf("read the rulebook's settings: %w", err)
	}
	out := map[string]int{}
	for _, row := range rows.Rows {
		for i, value := range row {
			if value == nil {
				continue
			}
			n, numbered := value.(int64)
			if !numbered {
				return nil, fmt.Errorf("read the rulebook's settings: %s holds %T, not a number", names[i], value)
			}
			out[names[i]] = int(n)
		}
	}
	return out, nil
}

// projectSettings reads the settings file of the project whose files fsys
// reads; a project with no file sets nothing.
func projectSettings(fsys fs.FS, mask func(string) string) (values map[string]int, unknown, refused []model.Finding, err error) {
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
			f.Mask(mask)
			out = append(out, model.Finding{Entity: f.Path, Msg: f.Msg, File: f.Path, Line: f.Line})
		}
		return out
	}
	return values, findings(names), findings(bad), nil
}
