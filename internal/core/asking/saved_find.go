package asking

// Find is the name of the shipped query that finds, among the rules that apply
// to the project, those that match some words, which it reads as $words. Its
// row answers each such rule that holds a word, with what the ranking reads and
// what the rule says (link.Ranked); it ranks nothing itself.
const Find = "find"
