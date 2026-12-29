package kit

import "github.com/birdtable/gragas/internal/model"

// OldFormWay is the advice under a refusal of a rulebook kept as YAML: gragas
// reads a rulebook from its JSON tables.
const OldFormWay = "keep the rulebook as tables"

// OldForm is how every command ends on such a rulebook: refused, with what
// naming the file and the way out.
func OldForm(err error) Ending {
	return Ending{Word: model.Refused, What: err.Error(), Next: OldFormWay, Prose: true}
}
