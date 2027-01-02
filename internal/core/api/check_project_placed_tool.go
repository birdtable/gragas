package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// tool holds the files placed for tool to what the release and the project's
// own settings make of them now. Each tool is built alone, so what one tool's
// plugin refuses hides nothing of another's. It says whether all of the
// project's own lines for tool were looked at.
func (c *placedCheck) tool(ctx context.Context, tool string) (bool, error) {
	one := toPlace{tested: c.from.tested, unshipped: c.from.unshipped}
	if slices.Contains(c.from.builds, tool) {
		one.builds = []string{tool}
	}
	for _, f := range c.from.files {
		if f.Tool == tool {
			one.files = append(one.files, f)
		}
	}
	own := c.ask.own(c.tree, c.l.Root, c.l.Folder, placeWords{again: presetLine, say: c.say})
	// a link where a line's file would be must not cost the comparison
	own.noLines = true
	built, err := own.built(ctx, one, c.in)
	if r, ok := errors.AsType[*apply.RefusedError](err); ok {
		c.differs(path.Join(c.l.Folder, ".gragas", presetsDir, tool, c.from.owns[tool]), r.Reason, r.Hint)
		c.foundFor(tool)
		return false, nil
	}
	if c.notServed(tool, err) {
		c.foundFor(tool)
		return false, nil
	}
	if _, refused := errors.AsType[*release.Refused](err); refused {
		// a release file changed since its list was held ends check refused,
		// as it ends init and upgrade
		c.unchecked("the files placed for " + tool + " were not held to the project's own settings: " + err.Error())
		pin := c.l.Pin
		return false, &saidRefusal{err: err, word: model.Refused, observed: fmt.Sprintf("release %s of %s: %v", pin.Version, pin.Rulebook, err),
			steps: []string{"ask the maintainer of " + pin.Rulebook + " to mend release " + pin.Version}}
	}
	if err != nil {
		why, cause, way := err.Error(), err.Error(), ""
		if r, ok := errors.AsType[*apply.NotReadyError](err); ok {
			why, cause, way = withLine(r.Reason, r.Hint, c.say), r.Reason, r.Hint
		}
		if c.saidOf(tool, cause, way) {
			return false, notHeld(err)
		}
		c.failedBy(tool, "the files placed for "+tool+" were not held to the project's own settings: ", why, err, nil)
		if n, ok := errors.AsType[*nearerPackageError](err); ok {
			c.nearerPackage(n)
		}
		return false, notHeld(err)
	}
	// the file at the root is one of the tool's placed files from here on
	placed := built.all()
	c.built[tool] = placed
	if built.off[tool] {
		c.off[tool] = true
	}
	c.lines[tool] = built.lines[tool]
	c.ruled[tool] = built.ruled[tool]
	c.reads[tool] = built.reads[tool]
	c.saidOneConfig(built)
	c.unshown(tool)
	c.runShown(tool, built.shown, built.undone[tool])
	c.keepBare(tool, own, one, built.files)
	for _, line := range built.lacking {
		c.leftOut(line)
	}
	// keeps is whether the project keeps a file of its own for the tool: then
	// compare is asked, equal bytes or not, since a line may be in no placed
	// file, or one the plugin could not read.
	configs, all := c.comparedConfigs(tool, placed)
	keeps := len(filesOf(configs)) > 0
	for _, f := range placed {
		c.bytes(f)
		keeps = keeps || f.Own != ""
	}
	if !keeps {
		return all, c.sayNothingOwn(ctx, tool, built.files, all)
	}
	compared, err := c.compare(ctx, tool, built.files, configs)
	return all && compared, err
}

// comparedConfigs is linterConfigs, with a tool whose configs were not all read
// marked as not compared.
func (c *placedCheck) comparedConfigs(tool string, placed []project.PlaceFile) ([]unitConfig, bool) {
	configs, all := c.linterConfigs(tool, placed)
	if !all {
		// answersOf counts this only for a tool that is handed what it prints
		if c.uncompared == nil {
			c.uncompared = map[string]bool{}
		}
		c.uncompared[tool] = true
	}
	return configs, all
}
