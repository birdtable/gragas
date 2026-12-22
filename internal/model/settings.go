package model

// The settings gragas reads, by the names a rulebook's settings rows and a
// project's settings file give them.
const (
	// SettingSizeGuard is the size guard of an answer, in tokens.
	SettingSizeGuard = "size_guard_tokens"
	// SettingCopyThreshold is the number of rows of a rulebook at which the
	// store starts to keep a copy of it.
	SettingCopyThreshold = "copy_threshold_rows"
)

// gragas's own values, which hold where nothing else sets one.
const (
	DefaultSizeGuard     = 4000
	DefaultCopyThreshold = 5000
)

// SettingNames are every setting there is, in name order.
func SettingNames() []string { return []string{SettingCopyThreshold, SettingSizeGuard} }

// SettingSource is where the value of a setting in force came from.
type SettingSource string

// The sources of a setting, each over the ones before it.
const (
	FromDefault  SettingSource = "default"
	FromRulebook SettingSource = "rulebook"
	FromProject  SettingSource = "project"
	FromFlag     SettingSource = "flag"
)

// Setting is one setting in force.
type Setting struct {
	Value int
	From  SettingSource
}

// Settings are the settings in force for one run.
type Settings struct {
	SizeGuard     Setting
	CopyThreshold Setting
}
