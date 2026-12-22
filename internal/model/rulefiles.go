package model

// RuleFiles is the reading of a tool that keeps each rule in a file of its
// own, in folders its project config names. The tool's plugin reads one file
// at a time, so what is found names the project's file, and a file it cannot
// read leaves the others read.
//
// What the tool does not read is not counted: a hidden folder and a symbolic
// link are passed over, and a folder that holds an ignore file the tool honors
// is not read.
type RuleFiles struct {
	// Dirs is the key, in the project config, of the list of folders, each
	// relative to the folder of the config.
	Dirs string
	// Utils is the key of the folders of rules the rules may refer to.
	Utils string
	// Ext is the file name endings, each with its dot and in the tool's case.
	Ext []string
	// As is the name a rule file is given to the plugin under.
	As string
	// Unsure is the keys of the project config that change what the tool
	// reads a rule against: with one set, a rule is not said to be held.
	Unsure []string
}
