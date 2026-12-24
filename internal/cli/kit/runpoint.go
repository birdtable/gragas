package kit

import (
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// RunPointList is the run points, as help and usage say them.
func RunPointList() string {
	points := model.RunPoints()
	words := make([]string, len(points))
	for i, p := range points {
		words[i] = string(p)
	}
	return "the run points are " + strings.Join(words, ", ")
}

// RunPointUsage is what every command's --run-point says of itself.
func RunPointUsage() string {
	return "say where in the work the check runs (" + RunPointList() + ")"
}
