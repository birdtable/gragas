package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// buildsAsked is what askBuilds got: an answer or a failure for each tool it
// asked, in the order of the tools, and why the list ends early.
type buildsAsked struct {
	tools []string
	// asked is each request's entries, which a refusal's path points into.
	asked [][]link.Entry
	// packages is each request's packages, which the answer is held to.
	packages [][]plugin.BuildPackage
	answers  []plugin.BuildResponse
	failed   []error
	unasked  error
}

// askBuilds asks each tool's plugin to build the release's files, side by side.
// Every request is made before a plugin is asked, since a request reads the
// book's tree; one that cannot be made ends the list at its tool, so a failure
// of a tool before it is still the one stated.
func askBuilds(ctx context.Context, p port.Ports, root model.Root, book model.Book, served map[string]port.Plugin, shipped map[string][]link.Entry) buildsAsked {
	var a buildsAsked
	var reqs []plugin.BuildRequest
	for _, tool := range canon.SortedKeys(shipped) {
		// a tool whose every entry is left to a project has no preset to build
		if !holdsReleased(shipped[tool]) {
			continue
		}
		m := served[tool].Manifest()
		var inputs []plugin.File
		var err error
		if m.Build != nil {
			inputs, err = presetInputs(p, root, tool, m.Build.Inputs)
		}
		if err != nil {
			a.unasked = err
			break
		}
		req, asked, err := releaseBuild(book, tool, m, inputs, shipped[tool])
		if err != nil {
			a.unasked = err
			break
		}
		a.tools, reqs = append(a.tools, tool), append(reqs, req)
		a.asked, a.packages = append(a.asked, asked), append(a.packages, req.Packages)
	}
	a.answers = make([]plugin.BuildResponse, len(reqs))
	a.failed = make([]error, len(reqs))
	sideBySide(len(reqs), func(i int) {
		a.answers[i], a.failed[i] = served[a.tools[i]].Build(ctx, reqs[i])
	})
	return a
}
