package coreapi

// The level a recording runs at, by its configs and its fixtures.

import (
	"path"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// notWeighed is what a recording's plan says where the manifest leaves out
// code_configs, so no fixture could be weighed by its name.
const notWeighed = "the plugin does not name the config files its tool runs as code, so the fixtures were not weighed"

// recordFloor is the level a recording of ask runs at: the floor its configs
// ask (configsFloor), and, for a fixture with the name of a config file the
// manifest says the tool runs as code, the floor of a config that loads code.
// by is the first such fixture, "" for none. It only raises the configs' floor.
func recordFloor(names port.FileNames, ask PluginRecordAsk, m plugin.Tool) (floor plugin.Level, level model.Level, by string) {
	floor, level = configsFloor(ask.Config, loadsCode(m))
	for _, f := range ask.Fixtures {
		if namesCodeConfig(names, m.CodeConfigs, f) {
			floor, level = configFloor(path.Base(f), true)
			return floor, level, f
		}
	}
	return floor, level, ""
}

// namesCodeConfig is whether the file at name has one of the names listed: its
// last part alone is compared, by the key a disk that folds names gives it. A
// name with no such key may be read as another one on some system, so where
// names are listed it counts as one of them.
func namesCodeConfig(names port.FileNames, listed []string, name string) bool {
	if len(listed) == 0 {
		return false
	}
	have, err := names.Portable(path.Base(name))
	if err != nil {
		return true
	}
	for _, l := range listed {
		if key, err := names.Portable(l); err != nil || key == have {
			return true
		}
	}
	return false
}

// recordNotes is what the plans of a recording say besides its steps and files.
func recordNotes(ask PluginRecordAsk, m plugin.Tool) []string {
	if m.CodeConfigs == nil && len(ask.Fixtures) > 0 {
		return []string{notWeighed}
	}
	return nil
}
