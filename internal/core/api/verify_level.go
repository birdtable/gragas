package coreapi

// The level each job of a verify is run at.

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// verifyLevels is jobs with each held to the sandboxed level where the run
// reaches the project's own code: a job with a folder linked into it, which a
// tool can write through at any lower level; a job whose config files may load
// code, by the rule check reads a config by (configsFloor); a job with a config
// file the tool runs as code (code_configs); and a job of a tool whose manifest
// does not list those. manifest answers the manifest of a tool's plugin, the
// zero one for none, which holds the job too. gragas's own job loads nothing and
// keeps its level. every is the floor the settings set for every program
// (port.Sandbox.Floor): sandboxed holds each job of a tool. A job held is never lowered again, and jobs itself is left as
// it was.
func verifyLevels(names port.FileNames, every model.Level, jobs []proof.Job, manifest func(tool string) plugin.Tool) []proof.Job {
	out := slices.Clone(jobs)
	for i, j := range out {
		if j.Level == "" {
			out[i].Level = model.Isolated
		}
		if j.Tool == proof.Program {
			continue
		}
		m := manifest(j.Tool)
		files := make([]string, len(j.Config))
		for k, f := range j.Config {
			files[k] = f.Path
		}
		_, floor := configsFloor(files, loadsCode(m))
		if every == model.Sandboxed || j.Resolve != (model.Link{}) || floor == model.Sandboxed || m.CodeConfigs == nil ||
			slices.ContainsFunc(files, func(f string) bool { return namesCodeConfig(names, m.CodeConfigs, f) }) {
			out[i].Level = model.Sandboxed
		}
	}
	return out
}
