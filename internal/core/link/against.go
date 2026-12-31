package link

import "github.com/birdtable/gragas/internal/model/plugin"

// ValueAgainst is how found stands against preset at key, as rankOf judges it: the
// same for the same text, else r's word, and unknown where it has none.
func ValueAgainst(r Rank, key string, preset, found any) plugin.Word {
	return rankOf(r, key, preset, found)
}
