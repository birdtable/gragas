package plugin

// PlacedFixtureError is a step of a proof read that places a file where a
// fixture stands, above it or below it: the step would read the pair's file
// for its own, a tool's config among them.
type PlacedFixtureError struct{ Path string }

func (e *PlacedFixtureError) Error() string {
	return "a step of the plugin places " + Shown(e.Path) + ", a path of the pair, and a pair cannot stand in for a file the run writes"
}
