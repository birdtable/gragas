package coreapi

import (
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// exemptionRow is the form of a row of gate/exemptions.json, which a project
// with no gate/ folder has no example of: the file is a list under exemptions,
// and each row names its rule, where it holds, why, the artifact whose change
// retires it, an owner and an expiry (gates.exemptions.2, gates.exemptions.4).
// path is what the row spares, a file or a folder of the repository, and ""
// for a rule that a row waives whole.
func exemptionRow(rule, path string) string {
	where := ""
	if path != "" {
		where = `, "path": "` + path + `"`
	}
	return `{"id": "<a name for the row>", "rule": "` + rule + `"` + where +
		`, "reason": "<why>", "exit": "<an issue like owner/repo#12 or a file of this repository that retires it>", "owner": "<who>", "expires": "YYYY-MM-DD"}`
}

// addRow is where a row goes.
const addRow = "add to the exemptions list of " + project.ExemptionsFile

// toolFix is the Fix line of a tool config finding: what the project can edit
// to end it, with the file and the key. Most findings are a key of the tool's
// own file and the line says to set it. Two are not: the os-files finding is
// about Go files, and the change-file finding about files of the changes
// folder, so no key of the tool's config ends either, and the line says to
// edit the Go file or rename the change file, or to add a row to
// gate/exemptions.json in the form a row takes.
func toolFix(kind string, f audit.Finding) string {
	add := addRow + " (create it as {\"exemptions\": [<the row>]} if the project has none) the row "
	switch {
	case f.Unheld() != "":
		return placeAgain
	case f.Absent():
		fix := absentFix(kind, f.File) + ", or " + add + exemptionRow(f.Rule, "")
		if f.OfOneRule() {
			return fix
		}
		return fix + ", and one like it for each other rule the project does not take"
	case leftFiles(f):
		return "add those files to what " + f.File + " includes, or " + addRow + " a row for each of those rules"
	case f.Key == "":
		// several rules off for the same paths: audit folds them into one
		return "take those paths out of what " + f.Tool + " is told to ignore or turn off in " + f.File + ", or " + addRow + " a row for each of those rules, its path the folder left out where one is"
	case kind == audit.KindOSFiles:
		return "reach what differs between systems through go-proc or go-files in each Go file the finding names, or " + add + exemptionRow(f.Rule, "<the file or folder>")
	case kind == kindRuleFiles:
		return "give " + f.Key + " the rulebook's rule in a rule file of a folder ruleDirs of the tool's config names"
	case kind == audit.KindYAMLKeys && f.Key == "unreleasedDir":
		return "rename each change file the finding names to <issue>-<kind> or <Kind>-<timestamp>, or " + add + exemptionRow(f.Rule, "")
	}
	return "set " + f.Key + " in " + f.File + " as the rule says"
}

// unjudgedFix is the edit that mends a setting nobody could judge.
func unjudgedFix(f audit.Finding) string {
	return "write " + f.Key + " in " + f.File + " so that it can be read whole and compared, or " +
		addRow + " the row " + exemptionRow(f.Rule, "")
}

// ruleFinding is f as a finding of the rule, which says whether it fails the
// check (mustOnly).
func ruleFinding(rule string, f model.GateFinding) model.GateFinding {
	f.Rule = model.RuleID(rule)
	return f
}

// kindRuleFiles is toolKind's word for a tool that keeps its rules in files of
// their own, whose fix is in a rule file and not a key of its config.
const kindRuleFiles = "rule-files"

// toolKind is the kind of read of the tool among sources, "" when none is.
func toolKind(sources []audit.Source, tool string) string {
	for _, s := range sources {
		if s.Tool == tool {
			if s.RuleFiles != nil {
				return kindRuleFiles
			}
			return s.Kind
		}
	}
	return ""
}

// gateFinding is a finding of the project check.
func gateFinding(kind model.GateKind, entity, file string, line int, msg, fix string) model.GateFinding {
	return model.GateFinding{Kind: kind, Entity: entity, Msg: msg, Fix: fix, File: file, Line: line}
}

// absentFix is what to add where the config file of a tool is not there.
func absentFix(kind, file string) string {
	switch kind {
	case audit.KindTaskNames:
		return "add " + file + " with each task the finding names"
	case kindRuleFiles:
		return "add " + file + " whose ruleDirs names a folder, and in that folder the rulebook's rule file of each id the finding names"
	}
	return "add " + file + " with the setting of each key the finding names"
}

// nameOwnFiles sends the fix of each finding on a placed file of a tool that
// takes the project's own lines into that file of the project: a placed file is
// never changed by hand. own is, by tool, the name of the project's file.
func nameOwnFiles(found []model.GateFinding, own map[string]string) {
	for i, f := range found {
		// a finding names its file from the repository's root, the project's folder in front
		folder, _ := project.PlacedIn(f.File)
		if name, ok := own[project.PlacedTool(strings.TrimPrefix(f.File, folder+"/"))]; ok && f.Kind == model.GateToolConfig {
			found[i].Fix = strings.ReplaceAll(f.Fix, "in "+f.File, "in "+path.Join(path.Dir(f.File), name))
		}
	}
}
