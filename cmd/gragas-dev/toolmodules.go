package main

import "strings"

// hatchModule is the module file of hatch, the one go tool that keeps go.mod:
// the hooks and the release scripts run it from there.
const hatchModule = "go.mod"

// toolModFile is the module file of the go tool id, from the tools folder. Each
// tool has a module of its own, so a bump of one tool's dependencies moves no
// other tool's build. It is a folder named for the tool, but for hatch's and for
// gitleaks', which the leak check of a push builds from its base.
func toolModFile(id string) string {
	switch id {
	case "hatch":
		return hatchModule
	case "gitleaks":
		return "gitleaks.mod"
	}
	return id + "/go.mod"
}

// toolSumFile is the sum file go keeps beside toolModFile(id): the lines the
// tool's build is held to.
func toolSumFile(id string) string { return strings.TrimSuffix(toolModFile(id), ".mod") + ".sum" }
