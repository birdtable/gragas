package project

// askRefused is a request a ledger command refuses before it plans. Msg says
// what is wrong and Hint the line that mends it.
type askRefused struct {
	Msg, Hint string
	// Field says a field of the request is what is wrong (a usage of the
	// command), not the project or the release.
	Field bool
	// msg and hint are the two with the words each quotes, for Mask.
	msg, hint said
}

func refusedAsk(field bool, hint, msg said) askRefused {
	return askRefused{Msg: msg.String(), Hint: hint.String(), Field: field, msg: msg, hint: hint}
}

func (e *askRefused) Error() string { return e.Msg }

// Mask says the refusal and its hint again with mask over each word they quote,
// before the word is escaped.
func (e *askRefused) Mask(mask func(string) string) {
	e.Msg, e.Hint = e.msg.under(mask), e.hint.under(mask)
}

// pathWord is a path a refusal quotes, masked part by part in the form of
// either system.
type pathWord string

func (w pathWord) masked(mask func(string) string) any {
	return SaidBy("/", string(w), func(part string) string { return SaidBy(`\`, part, mask) })
}

// ownWord is a word of gragas's own, or a list of them, which is never masked.
type ownWord string

func (w ownWord) masked(func(string) string) any { return w }

// ownList is a list of words of gragas's own.
func ownList(words []string) ownWord { return ownWord(listOf(words)) }
