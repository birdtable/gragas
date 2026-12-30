package contract

// fieldMeanings says what each field is that the derivation column does not
// describe: the authored ones and those nothing writes, by section and then by
// the field's dotted name. The words follow docs/format, spec section 9 and the
// schemas' descriptions.
func fieldMeanings() map[string]map[string]string {
	return map[string]map[string]string{
		"document-plan": {
			"contract": "the version of the contract the document is written in",
			"plan":     "the plan the document holds: `entity-plan`",
		},
		"document-proposal": {
			"contract": "the version of the contract the document is written in",
			"proposal": "the proposal the document holds: `entity-proposal`",
		},
		"document-sarif": {
			"$schema": "the address of the SARIF schema",
			"runs[].results[].properties.gragas.standing": "the standing of the rule a result is about",
		},
		"entity-binding": {
			"no_pair":       "why the binding has no pair to prove it, in words",
			"pair_path_bad": "the path the bad side of the pair stands at, where it is not `pair_path`",
			"tool":          "the tool that holds the rule", "key": "the tool's setting the binding sets; at rung 6 the review question", "value": "the value it gives that setting",
			"options": "further settings of the entry", "rung": "how strong the enforcement is, 0 to 6", "run_point": "when it runs",
			"severity": "how the tool reports it", "pair": "the number of the example pair that proves it", "pair_path": "where the pair stands in the fixture it is run in",
			"tightens": "the parent's or imported rule this binding tightens", "reason": "why the entry is switched off",
			"remedy": "what to do about a finding", "checker": "the rulebook's checker code the entry comes from", "owner": "the one place the rule gives what the entry bans to", "target_type": "the type of file the binding is for",
		},
		"entity-decision": {
			"slug": "the decision's id", "title": "its title", "date": "when it was made", "who": "who made it", "text": "what was decided and why",
			"rejected": "the options turned down", "supersedes": "the decision this one replaces", "superseded_by": "the decision that replaced it",
			"cites": "what the decision rests on", "cites.rules": "the rules it rests on", "cites.sources": "the sources it rests on", "cites.bindings": "the bindings it rests on",
		},
		"entity-exclusion": {
			"number": "the exclusion's number", "rule": "the parent's or imported rule left out", "overlay": "the rulebook that leaves it out",
			"decision": "the decision that says why", "who": "who excluded it", "when": "when", "lifted": "when the exclusion was lifted",
		},
		"entity-finding": {
			"notice":  "whether the finding is only a notice",
			"refusal": "whether the finding refused the run",
		},
		"entity-plan": {
			"command": "the command that would make the change", "question": "what the plan asks a yes to", "digest": "the digest a yes accepts",
			"changes": "what would change", "changes[].entity": "the changed entity", "changes[].what": "what changes about it",
			"changes[].standing_before": "the rule's standing before", "changes[].standing_after": "the rule's standing after",
			"consumer_actions": "what a project has to do",
			"writes":           "the files the command would write", "writes[].path": "the file's path", "writes[].what": "what happens to it",
			"renderings": "the exported files the change touches", "renderings[].path": "the file's path", "renderings[].what": "which kind of rendering it is",
			"rekeyed": "waivers and baselines carried to a new rule", "rekeyed[].entity": "a waiver or a baseline", "rekeyed[].slug": "its id", "rekeyed[].state": "re-keyed or orphaned",
			"checker_code": "checker code that changes", "checker_code[].name": "its name", "checker_code[].diff": "how it changes",
		},
		"entity-preset": {
			"extends": "the presets this one builds on", "extends[].rulebook": "the rulebook of such a preset", "extends[].version": "its version",
		},
		"entity-proposal": {
			"slug": "the proposal's id", "target": "the rulebook it is for", "opened": "when it was opened", "state": "open, accepted, declined or withdrawn",
			"evidence": "what supports it", "evidence[].kind": "a waiver pattern, an incident or an agent's miss", "evidence[].text": "the evidence",
			"change": "what it proposes", "change.anatomy": "the rule's words", "change.binding": "the binding", "change.pair": "the example pair", "change.sources": "the sources",
			"link": "where it is discussed",
		},
		"entity-release": {
			"date": "when the release was made", "release_note": "what a person says about the release", "withdrawn": "whether the release is withdrawn",
		},
		"entity-rendering-manifest": {
			"release": "the release the files were written from", "target": "where they were written",
			"renderings": "one entry per file", "renderings[].path": "the file's path", "renderings[].language": "its language",
			"renderings[].source_hash": "the digest of what it was made from", "renderings[].rules": "the rules in it",
			"renderings[].rules[].rule": "a rule's id", "renderings[].rules[].standing": "its standing when written",
			"renderings[].omissions": "accepted omissions", "renderings[].omissions[].what": "what was left out",
			"renderings[].omissions[].plan": "the plan that was accepted", "renderings[].omissions[].who": "who accepted", "renderings[].omissions[].when": "when",
		},
		"entity-rule": ruleMeanings(),
		"entity-rulebook": {
			"settings":                       "what the rulebook sets for the projects it judges, over gragas's own values",
			"settings.size_guard_tokens":     "the size guard of an answer, in tokens",
			"settings.copy_threshold_rows":   "the rows of a rulebook from which the store keeps a copy of it",
			"settings.agents_max_file_bytes": "the most bytes of the agent index and of each rule file for agents",
			"settings.review_max_file_bytes": "the most bytes of each file written for a reviewer",
			"name":                           "the rulebook's name", "kind": "what kind of rulebook it is", "version": "its version", "format": "the format version it is written in",
			"language": "the language whose words are authoritative", "owners": "who owns it", "docs_url": "where its pages are published",
			"explorer_url": "where its owner hosts an explorer", "extends": "the parent rulebook an overlay builds on",
			"imports": "rulebooks it takes parts of", "imports[].rulebook": "the imported rulebook", "imports[].version": "the version imported",
			"imports[].parts": "the parts taken", "imports[].content_hash": "the digest of the imported release",
			"governance": "how rules change", "governance.contribution": "how to propose a change", "governance.decision_required": "whether a promotion needs a recorded decision",
			"governance.review_days": "the default days until a rule is reviewed", "governance.trial_releases": "the releases a trial's window takes; the window takes 30 days too",
			"hand_written_presets": "tools whose presets the owners write by hand", "successor": "the rulebook that replaces an archived one",
			"licences": "the licences of its contents", "licences.rules": "of the rules", "licences.presets": "of the presets", "licences.checker_code": "of the checker code",
		},
		"entity-source": {
			"slug": "the source's id", "kind": "what kind of source it is", "title": "its title", "locator": "where to find it", "attribution": "who to credit",
		},
		"entity-structure": {
			"parts": "the parts the rules are grouped in", "parts[].slug": "a part's id", "parts[].name": "its name", "parts[].aliases": "its other ids",
			"parts[].owners": "who owns it", "parts[].concerns": "the concerns within it", "parts[].concerns[].slug": "a concern's id", "parts[].concerns[].name": "its name",
			"kinds": "the kinds of code a rule can apply to", "kinds[].slug": "a kind's id", "kinds[].name": "its name", "kinds[].description": "what it covers",
			"layers": "the layers parts are ordered in", "layers[].slug": "a layer's id", "layers[].name": "its name",
		},
		"entity-term": {
			"slug": "the term's id", "literal": "the word itself", "definition": "what it means", "status": "whether it is retired",
			"translations": "the definition in other languages",
		},
		"entity-translation": {
			"entity": "what is translated", "field": "which of its texts", "language": "the language", "text": "the translated words",
			"authoritative_hash": "the digest of the text it translates", "stale": "whether that text has changed since",
		},
		"entity-upstream-set": {
			"tool": "the tool", "version": "the version of the file's shape", "sets": "the upstream presets", "sets[].preset": "a preset's name",
			"sets[].entries": "the entry keys it held at the pin", "observed": "every entry key the upstream config holds now",
		},
	}
}

// ruleMeanings are the meanings of the fields of a rule.
func ruleMeanings() map[string]string {
	return map[string]string{
		"id": "the rule's frozen id", "aliases": "its earlier ids", "anchor": "the section of a guide the rule stands in", "statement": "the rule in one sentence", "reasoning": "why the rule holds",
		"reasoning_decision": "the decision the reasoning names", "pros": "what speaks for it", "cons": "what speaks against it",
		"status": "proposed, trial, active or retired", "strength": "must, should or may", "scope": "where the rule applies",
		"scope.parts": "the parts it applies to", "scope.kinds": "the kinds of code it applies to",
		"exemptions": "where it does not apply", "exemptions[].kind": "what kind of exemption", "exemptions[].path": "the paths exempted", "exemptions[].reason": "why",
		"owner": "who answers for the rule", "review_by": "when it is to be reviewed", "zero_by": "when a planned rule is to be enforced",
		"sources": "what it rests on", "origin": "authored, imported or migrated", "relations": "how it relates to other rules",
		"replaced_by": "the rule that replaces it", "translations": "the rule's words in other languages",
		"pairs": "the good and bad examples", "pairs[].number": "the pair's number", "pairs[].target_type": "the type of file it shows",
		"pairs[].good": "the example that follows the rule", "pairs[].bad": "the example that breaks it",
	}
}
