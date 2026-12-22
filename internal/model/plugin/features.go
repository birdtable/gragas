package plugin

// FeatureCacheVars is the feature a manifest needs to hold cache_vars in a
// grant: the engine points each name a grant gives at a folder
// of its own choosing. An engine without it refuses the plugin at open.
const FeatureCacheVars = "cache-vars"

// FeatureOffEntries is the feature a manifest needs to be sent a preset entry
// switched off (PresetEntry.Off, with no severity): the engine sends one to no
// other plugin, and refuses to write that plugin's preset, since a plugin that
// does not know the field would write the entry on.
const FeatureOffEntries = "off-entries"

// FeatureToolBaseline is the feature a manifest needs to hold baseline, how
// the engine counts the tool's own baseline file (spec S60): an engine without
// it refuses the plugin at open, so no engine counts a file by a rule it does
// not read.
const FeatureToolBaseline = "tool-baseline"

// FeaturePresetFiles is the feature a manifest needs to hold preset.more,
// further preset files. This engine writes none of them, so it is none of the
// features it supports: a plugin that needs it is refused at open.
const FeaturePresetFiles = "preset-files"

// CacheVars is the cache_vars of the grant x holds, whichever its form; nil
// for a grant that gives none, or a Program that holds no form.
func (x Program) CacheVars() []string {
	switch {
	case x.Found != nil:
		return x.Found.CacheVars
	case x.At != nil:
		return x.At.CacheVars
	case x.Script != nil:
		return x.Script.CacheVars
	}
	return nil
}
