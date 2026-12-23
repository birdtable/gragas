package root

import (
	"fmt"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// loginNotShown is said in place of a panic's text that holds a login.
const loginNotShown = "its message holds an address with a user or a password, so it is not shown"

// panicSaid is a panic's value as it may be said and recorded: as raised,
// unless an address anywhere in it holds a user or a password before its host.
func panicSaid(v any) string {
	text := fmt.Sprint(v)
	if coreapi.HoldsLogin(text) {
		return loginNotShown
	}
	return text
}
