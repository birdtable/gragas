package proof

// Judging is how a verdict is judged, as a cell is keyed by it (Job's Engine)
// in place of the engine's build, so a release of gragas that changes nothing
// about a verdict stales no cell. Raise it when a change here or in a package
// judging_test.go lists could change a verdict: every cell is then run again.
const Judging = "judging-13"
