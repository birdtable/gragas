package project

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/model"
)

// SettingsPath is where a project keeps its own settings, from its root.
const SettingsPath = ".gragas/settings.json"

// maxSettingsLine is the longest settings line read, in bytes: the file is a
// few names and numbers.
const maxSettingsLine = 64 << 10

// maxSetting is the largest value a setting takes.
const maxSetting = 1<<31 - 1

// ResolveSettings is the settings in force: gragas's own value, then the
// rulebook's row, then the project's setting, then the call's flag, each over
// the ones before it, and each with where it came from. A source that does not
// name a setting, or gives it a value below 1, leaves it as it was.
func ResolveSettings(rulebook, project, flags map[string]int) model.Settings {
	one := func(name string, own int) model.Setting {
		s := model.Setting{Value: own, From: model.FromDefault}
		for _, src := range []struct {
			values map[string]int
			from   model.SettingSource
		}{{rulebook, model.FromRulebook}, {project, model.FromProject}, {flags, model.FromFlag}} {
			if v := src.values[name]; v > 0 {
				s = model.Setting{Value: v, From: src.from}
			}
		}
		return s
	}
	return model.Settings{
		SizeGuard:     one(model.SettingSizeGuard, model.DefaultSizeGuard),
		CopyThreshold: one(model.SettingCopyThreshold, model.DefaultCopyThreshold),
	}
}

// ReadSettings reads a project's settings file: one JSON object on one line,
// each member a setting and its value a whole number of 1 or more. It answers
// the settings it holds; unknown, a finding for each name there is no setting
// of, which leaves the rest in force; and refused, a finding for each thing
// that names a setting and cannot be held, which no caller may answer with
// gragas's own value. An empty file sets nothing.
func ReadSettings(data []byte) (values map[string]int, unknown, refused []Finding) {
	at := func(line int, format string, args ...any) Finding {
		return Finding{Path: SettingsPath, Line: line, Msg: fmt.Sprintf(format, args...)}
	}
	rd := jsonl.NewReader(bytes.NewReader(data), jsonl.MaxLine(maxSettingsLine))
	var doc map[string]any
	if err := rd.Next(&doc); errors.Is(err, io.EOF) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, []Finding{at(1, "is not one JSON object on one line")}
	}
	var more map[string]any
	if err := rd.Next(&more); !errors.Is(err, io.EOF) {
		return nil, nil, []Finding{at(2, "holds a second line: the settings are one JSON object on one line")}
	}
	values = map[string]int{}
	var names []string
	for name := range doc {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if !slices.Contains(model.SettingNames(), name) {
			unknown = append(unknown, at(1, "names the setting %q, and there is none of that name: the settings are %s", name, strings.Join(model.SettingNames(), ", ")))
			continue
		}
		v, ok := doc[name].(float64)
		if !ok || v < 1 || v > maxSetting || v != float64(int64(v)) {
			refused = append(refused, at(1, "%s is not a whole number of 1 or more", name))
			continue
		}
		values[name] = int(v)
	}
	return values, unknown, refused
}
