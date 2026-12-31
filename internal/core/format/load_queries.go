package format

// LoadQueries are the SELECTs LoadTables asks of a loaded rulebook, each by a
// short name. The viewer runs the same statements, and formattest seeds a
// fake store by them.
func LoadQueries() map[string]string {
	return map[string]string{
		"rules": rulesQuery, "files": filesQuery, "reasoning": reasoningQuery, "pros": prosQuery, "cons": consQuery,
		"tags": tagsQuery, "relations": relationsQuery, "aliases": aliasesQuery, "sources": sourcesQuery, "standing": standingQuery,
		"pairs": pairsQuery, "bindings": bindingsQuery, "matchers": matchersQuery, "scopes": scopesQuery,
		"exemptions": exemptionsQuery, "terms": termsQuery, "cited": citedQuery, "decisions": decisionsQuery,
		"decisionLists": decisionListsQuery, "rulebook": rulebookQuery, "owners": ownersQuery,
		"base": baseQuery, "publishers": publishersQuery, "bases": basesQuery, "base locks": baseLocksQuery, "base require": baseRequireQuery,
		"base rules": baseRulesQuery, "base allows": baseAllowsQuery,
		"testedTools": testedToolsQuery, "testedPlugins": testedPluginsQuery, "testedAdapters": testedAdaptersQuery,
		"handPresetTool": handPresetToolQuery, "toolParts": toolPartsQuery, "signs": signsQuery,
		"dimensions": dimensionsQuery, "values": valuesQuery, "implies": impliesQuery, "ruleFile": ruleFileQuery, "places": placesQuery,
		"checkers": checkersQuery, "require": requireQuery, "lock": lockQuery, "allow": allowQuery,
	}
}
