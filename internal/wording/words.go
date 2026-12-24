package wording

// Words are the message keys the engine shares with the explorer's catalogue,
// explorer/packages/core/messages, each with its default words there. A key
// is added here when the engine first says it.
func Words() map[string]string {
	return map[string]string{
		"mark.blocked":      "blocked",
		"mark.trial":        "trial",
		"mark.unproven":     "unproven",
		"mark.warns":        "warns",
		"standing.advisory": "advisory",
		"standing.enforced": "enforced",
		"standing.marked":   "{standing}, {mark}",
		"standing.planned":  "planned",
		"standing.proposed": "proposed",
		"standing.retired":  "retired",
		"standing.reviewed": "reviewed",
		"status.active":     "active",
		"status.proposed":   "proposed",
		"status.retired":    "retired",
		"status.trial":      "trial",
	}
}
