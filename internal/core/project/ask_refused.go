package project

// askRefused is a request a ledger command refuses before it plans. Msg says
// what is wrong and Hint what mends it.
type askRefused struct {
	Msg, Hint string
	// Advice is whether Hint is words to act on. Left out, Hint is a line to
	// type, which is given whole or not at all.
	Advice bool
	// Field says a field of the request is what is wrong (a usage of the
	// command), not the project or the release.
	Field bool
	// msg and hint are the two with the words each quotes, for Mask, and help
	// is the line that stands in for a hint that is not given.
	msg, hint said
	help      string
}

// wayOn is what mends a refused request: a line to type, or advice.
type wayOn struct {
	said
	advice bool
}

// toType is the way on that is a line to type.
func toType(format string, args ...any) wayOn { return wayOn{said: said{format, args}} }

// advise is the way on that is words to act on.
func advise(format string, args ...any) wayOn { return wayOn{said{format, args}, true} }

func refusedAsk(command string, field bool, hint wayOn, msg said) askRefused {
	return askRefused{Msg: msg.String(), Hint: hint.String(), Advice: hint.advice, Field: field, msg: msg, hint: hint.said, help: command + " --help"}
}

func (e *askRefused) Error() string { return e.Msg }

// Mask says the refusal and its hint again with mask over each word they quote,
// before the word is escaped. A line to type that would lose a word gives way to
// the command's help, since a person would type the mask.
func (e *askRefused) Mask(mask func(string) string) {
	e.Msg, e.Hint = e.msg.under(mask), e.hint.under(mask)
	if !e.Advice && e.Hint != e.hint.String() {
		e.Hint = e.help
	}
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
