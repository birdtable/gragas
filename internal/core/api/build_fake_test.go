package coreapi_test

import (
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// standinBuild is the build a fake declares: the one file standin.conf.
func standinBuild(mark bool, inputs ...string) *plugin.ManifestBuild {
	return &plugin.ManifestBuild{Names: []string{"standin.conf"}, Inputs: inputs, Mark: mark}
}

// buildsText has p serve build as declared, answering standin.conf with text
// and notDone.
func buildsText(p *porttest.StandinPlugin, declared *plugin.ManifestBuild, text string, notDone ...plugin.NotDone) {
	p.Facts.Build = declared
	p.Facts.Provides = append(p.Facts.Provides, plugin.OpBuild)
	p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
		return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "standin.conf", Role: plugin.RoleBuilt, Text: text}}, NotDone: notDone}, nil
	}
}
