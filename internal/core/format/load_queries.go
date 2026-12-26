package format

// LoadQueries are the SELECTs LoadTables asks of a loaded rulebook, each by a
// short name. The viewer runs the same statements, and formattest seeds a
// fake store by them.
func LoadQueries() map[string]string {
	return map[string]string{
		"rules": rulesQuery, "reasoning": reasoningQuery, "pros": prosQuery, "cons": consQuery,
		"tags": tagsQuery, "relations": relationsQuery, "sources": sourcesQuery, "standing": standingQuery,
		"pairs": pairsQuery, "bindings": bindingsQuery, "matchers": matchersQuery, "scopes": scopesQuery,
		"exemptions": exemptionsQuery, "terms": termsQuery, "cited": citedQuery, "decisions": decisionsQuery,
		"decisionLists": decisionListsQuery, "rulebook": rulebookQuery, "owners": ownersQuery,
		"extends": extendsQuery, "imports": importsQuery, "takes": takesQuery,
		"testedTools": testedToolsQuery, "testedPlugins": testedPluginsQuery, "testedAdapters": testedAdaptersQuery,
		"handPresetTool": handPresetToolQuery, "toolParts": toolPartsQuery, "signs": signsQuery, "kindSigns": kindSignsQuery,
		"dimensions": dimensionsQuery, "values": valuesQuery, "implies": impliesQuery, "ruleFile": ruleFileQuery, "places": placesQuery,
		"checkers": checkersQuery,
	}
}
