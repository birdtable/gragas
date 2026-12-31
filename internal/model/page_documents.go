package model

// PageDocuments is what the explorer page takes from the files of a release,
// apart from the rows of the store: of each document only the fields a view
// draws, as the file holds them. A release without a document has an empty
// list for it. The page's schema is generated from these types.
type PageDocuments struct {
	Changelog []PageRelease    `json:"changelog"`
	Health    []PageHealth     `json:"health"`
	Proof     []PageCell       `json:"proof"`
	RuleMaps  []PageRuleMap    `json:"rule_maps"`
	Presets   []PagePreset     `json:"presets"`
	Checkers  []PageSourceFile `json:"checkers"`
}

// PageRelease is one release of changelog.json. Date and Bump are empty where
// the file states none.
type PageRelease struct {
	// Rulebook is whose it is, on a page of several rulebooks alone.
	Rulebook string      `json:"rulebook,omitempty"`
	Version  string      `json:"version"`
	Date     string      `json:"date"`
	Bump     string      `json:"bump"`
	Entries  []PageEntry `json:"entries"`
}

// PageEntry is one change of a release.
type PageEntry struct {
	Entity         string `json:"entity"`
	Change         string `json:"change"`
	Sentence       string `json:"sentence"`
	ConsumerAction string `json:"consumer_action"`
	Remedy         string `json:"remedy"`
	Diff           string `json:"diff"`
}

// PageHealth is one number of health.json: its value, or the reason it has
// none.
type PageHealth struct {
	// Rulebook is whose it is, on a page of several rulebooks alone.
	Rulebook string   `json:"rulebook,omitempty"`
	Name     string   `json:"name"`
	Value    *float64 `json:"value"`
	Reason   string   `json:"reason"`
}

// PageCell is one cell of proof.json.
type PageCell struct {
	Binding string `json:"binding"`
	Result  string `json:"result"`
}

// PageRuleMap is one file of rulemap/: the rulebook it maps toward, which a
// bundle's rule map names as its rulebook, and the rows.
type PageRuleMap struct {
	// Rulebook is whose it is, on a page of several rulebooks alone.
	Rulebook string       `json:"rulebook,omitempty"`
	Toward   string       `json:"toward"`
	Rows     []PageMapRow `json:"rows"`
}

// PageMapRow is one row of a rule map. Left or Arrived is empty where the row
// has no rule on that side.
type PageMapRow struct {
	Left    string `json:"left"`
	Arrived string `json:"arrived"`
	Mark    string `json:"mark"`
}

// PagePreset is one preset file of a release, under the tool it is for.
type PagePreset struct {
	Tool string `json:"tool"`
	PageSourceFile
}

// PageSourceFile is a file of a release by name, size and hash. The page holds
// none of its text.
type PageSourceFile struct {
	Path string `json:"path"`
	Size int    `json:"size"`
	Hash string `json:"hash"`
}

// PageSeveral is what a page of several rulebooks says of them: their
// releases, in the pin's order, and each rule's rulebooks, a shared rule once
// for each.
type PageSeveral struct {
	Releases []PageBookRelease
	Rules    []PageRuleBook
}

// PageBookRelease is the release of one rulebook of a pin of several.
type PageBookRelease struct {
	Rulebook string `json:"rulebook"`
	Version  string `json:"version"`
}

// PageRuleBook is one rulebook that has the rule ID.
type PageRuleBook struct {
	ID       string
	Rulebook string
}
