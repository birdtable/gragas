package coreapi

// The level each example of a proof is run at, by the name it is placed at.

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// byName is jobs with the cases whose example has the name of a config file
// the tool runs as code (namesCodeConfig, over the manifest's code_configs) in
// a job of their own at the sandboxed level, whatever level the run was asked
// for: a tool may load such a file from the folder it runs in. A job of their
// own also keeps them out of the folders of the other examples, which they
// would be a config of. Every other case stays in its job, in its order. A
// manifest with no code_configs raises none: links weighs such a tool whole.
// gragas's own job loads nothing, so none of its cases is raised.
func (w proveWriting) byName(jobs []proof.Job) []proof.Job {
	var out []proof.Job
	for _, j := range jobs {
		if j.Tool == proof.Program {
			out = append(out, j)
			continue
		}
		listed := w.served[j.Tool].Manifest().CodeConfigs
		rest, held := j, j
		rest.Cases, held.Cases, held.Level = nil, nil, model.Sandboxed
		for _, c := range j.Cases {
			if proof.Places(c) && slices.ContainsFunc(placedPaths(c), func(p string) bool { return namesCodeConfig(w.p.FileNames, listed, p) }) {
				held.Cases = append(held.Cases, c)
				continue
			}
			rest.Cases = append(rest.Cases, c)
		}
		for _, part := range []proof.Job{rest, held} {
			if len(part.Cases) > 0 {
				out = append(out, part)
			}
		}
	}
	return out
}

// placedPaths is every path the example of c is placed at, on either side.
func placedPaths(c proof.Case) []string {
	if !c.Pair.Tree() {
		return []string{c.Binding.PairPath}
	}
	var out []string
	for _, f := range slices.Concat(c.Pair.Good.Files, c.Pair.Bad.Files) {
		out = append(out, c.Binding.PairPath+"/"+f.Path)
	}
	return out
}

// raisedAt is where the example of c is placed when its job is run at a higher
// level than asked, and empty when it is not.
func raisedAt(j proof.Job, c proof.Case, asked model.Level) string {
	if j.Level == asked || j.Level == model.Isolated {
		return ""
	}
	return c.Binding.PairPath
}
