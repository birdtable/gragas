package coreapi

import "github.com/birdtable/gragas/internal/core/project"

// layerSaid names the package whose line decides the rule of row at the path
// rel, and what the line does; "" where no package's line does.
func layerSaid(sc project.Scope, row project.IndexRow, rel string) string {
	v, by, ok := sc.InForce(ruleOfIndexed(row), rel)
	if !ok || by.Package == "" {
		return ""
	}
	does := " takes " + row.ID
	switch {
	case by.Lift:
		does = " lifts the project's skip of " + row.ID
	case v == project.LeftOut:
		does = " leaves " + row.ID + " out"
	}
	if by.Reason != "" {
		does += ": " + by.Reason
	}
	return "package " + by.Package + does
}
