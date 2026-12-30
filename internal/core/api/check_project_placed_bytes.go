package coreapi

import (
	"bytes"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// named says whether the file at at is in a finding already: the lock's digest
// does not hold it, so it was edited, and it is named once.
func (c *placedCheck) named(at string) bool {
	return slices.ContainsFunc(c.out.Findings, func(f model.GateFinding) bool {
		return f.Kind == model.GateInstalledFileDiffers && f.File == at
	})
}

// bytes holds one placed file to f, what is placed there now. Line ends alone
// are no difference, as for the placing.
func (c *placedCheck) bytes(f project.PlaceFile) {
	at := path.Join(c.l.Folder, f.Path())
	if c.named(at) {
		return
	}
	makes, whose := "release "+c.l.Pin.Version, "release "+c.l.Pin.Version+"'s"
	if f.Own != "" {
		makes, whose = "the build", whose+" with "+f.Own+" built in"
	}
	fix, held := placeAgain, c.holds(f.Path())
	if !held {
		fix = takeRelease
	}
	have, there, why, err := readPlaced(c.tree, c.l.Root, at)
	switch {
	case err != nil:
		c.unjudgedTool(f.Tool, "a placed file was not checked: "+err.Error())
	case why != "":
		c.differs(at, "the placed file "+at+" "+why, takeRelease)
	case !there:
		c.differs(at, "the placed file "+at+" is not there, and release "+c.l.Pin.Version+" places it", placeAgain)
	case bytes.Equal(project.OneLineEnd(have), project.OneLineEnd(f.Data)):
		if c.asBuilt != nil {
			c.asBuilt[at] = true
		}
	case held:
		// it is as the lock holds it, or it would be named already: gragas
		// placed it, and would now write another
		c.outOfDate(at, "the placed file "+at+" is out of date: "+makes+" writes another: "+
			firstDifferenceAt(project.OneLineEnd(have), project.OneLineEnd(f.Data), makes+" has", c.say), placeAgain)
	default:
		c.differs(at, "the placed file "+at+" is not "+whose+": "+
			firstDifferenceAt(project.OneLineEnd(have), project.OneLineEnd(f.Data), makes+" has", c.say), fix)
	}
}
