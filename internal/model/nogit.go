package model

import "errors"

// NoGit is the settings naming no git. SettingsFile is the settings file's path on this machine, "" when not known.
type NoGit struct{ SettingsFile string }

func (NoGit) Error() string { return "the settings name no git" }

// Is holds every NoGit to be the same cause, whichever file it names.
func (NoGit) Is(target error) bool {
	_, ok := target.(NoGit)
	return ok
}

// NameGit is the one sentence that says how to name git to a run whose settings file is at file.
func NameGit(file string) string {
	in := "the settings file"
	if file != "" {
		in += " " + file
	}
	return "set programs.git in " + in + ", or the variable GRAGAS_GIT, to git's absolute path (docs/settings.md)"
}

// NameGitAfter is NameGit for a run that err ended, for the file err names.
func NameGitAfter(err error) string {
	var none NoGit
	errors.As(err, &none)
	return NameGit(none.SettingsFile)
}
