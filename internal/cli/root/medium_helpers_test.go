package root

import "github.com/birdtable/gragas/internal/port"

// worldMedium is the Medium of a platform that makes the world's own, whatever the run.
func worldMedium(w port.Ports) func(string) (port.Medium, error) {
	return func(string) (port.Medium, error) { return w.Medium, nil }
}
