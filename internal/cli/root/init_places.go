package root

// init --places: what a project names about itself, given as a file in the
// pin's own shape.

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// maxPlacesFile bounds the places file as typed, spaces and all.
const maxPlacesFile = 1 << 20

// placesAlone says --places is the run's whole answer: no other flag that
// answers the project form.
func placesAlone(cmd *cobra.Command) bool {
	places, other := false, false
	cmd.Flags().Visit(func(f *pflag.Flag) {
		switch f.Name {
		case "places":
			places = true
		case "kind", "apply", "confirm":
		default:
			other = other || cmd.LocalFlags().Lookup(f.Name) != nil
		}
	})
	return places && !other
}

// placesFile reads what --places names, nil where the flag was not given. A path
// that reads as a login is refused before anything is opened, so no error holds it.
func (s *session) placesFile(cmd *cobra.Command, file string) (map[string]any, error) {
	if !cmd.Flags().Changed("places") {
		return nil, nil
	}
	if why := coreapi.AddressTyped([]string{"--places", file}); why != "" {
		return nil, errors.New(why)
	}
	dir, err := s.p.World.Tree.Open(filepath.Dir(file))
	if err != nil {
		return nil, fmt.Errorf("--places: the file could not be opened: %w", err)
	}
	data, err := s.p.World.Tree.ReadWithin(dir, filepath.Base(file), maxPlacesFile, port.AnyName)
	if err != nil {
		return nil, fmt.Errorf("--places: the file could not be read: %w", err)
	}
	named, err := coreapi.ReadPlacesFile(data)
	if err != nil {
		return nil, fmt.Errorf("--places: the file %w", err)
	}
	return named, nil
}

// initPlaces names the places of a pinned project, and nothing else of it.
func (s *session) initPlaces(ctx context.Context, cmd *cobra.Command, f initFlags) int {
	named, err := s.placesFile(cmd, f.places)
	if err != nil {
		return s.usage(err.Error(), helpLine(cmd))
	}
	here, err := s.p.World.Tree.Open("")
	if err != nil {
		return s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + err.Error(), steps: model.StepsOf(err)})
	}
	if err := s.askCompiler(); err != nil {
		return s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)})
	}
	pask := kitSession{s}.projectAsk(string(here))
	pask.Fresh = freshGiven(cmd)
	s.applied = applyGiven(cmd)
	return s.changeRun(ctx, cmd, nil, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, ask.Run)
		if err != nil {
			return nil, nil, err
		}
		return coreapi.PlacesProject(ctx, w, ask, coreapi.PlacesAsk{Start: string(here), PinFile: pinPath, Project: pask, Named: named})
	}, planRun{ask: s.canAsk()})
}
