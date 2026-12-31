package model

// IdentityKind is what a rulebook is to other rulebooks.
type IdentityKind string

// The five kinds of rulebook.
const (
	KindBase      IdentityKind = "base"
	KindCompanion IdentityKind = "companion"
	KindFork      IdentityKind = "fork"
	KindArchived  IdentityKind = "archived"
)

// IdentityKinds is the closed set, in the order of the spec.
func IdentityKinds() []IdentityKind {
	return []IdentityKind{KindBase, KindCompanion, KindFork, KindArchived}
}

// Contribution is how a rulebook takes changes from others.
type Contribution string

// The three contribution modes of a governance.
const (
	ContributionOpen      Contribution = "open"
	ContributionProposals Contribution = "proposals"
	ContributionClosed    Contribution = "closed"
)

// Contributions is the closed set.
func Contributions() []Contribution {
	return []Contribution{ContributionOpen, ContributionProposals, ContributionClosed}
}

// ProofLevel is how isolated a proof run is.
type ProofLevel string

// The two levels third-party checker code can be asked to reach.
const (
	ProofIsolated  ProofLevel = "isolated"
	ProofSandboxed ProofLevel = "sandboxed"
)

// ProofLevels is the closed set.
func ProofLevels() []ProofLevel { return []ProofLevel{ProofIsolated, ProofSandboxed} }

// RulebookIdentity is rulebook.json: who the rulebook is, what it extends and
// imports, who may change it and what it was tested on.
type RulebookIdentity struct {
	// Format is the format version the file is written in.
	Format int `json:"format"`
	// Name is the rulebook's short name. Decides: the index and a project's
	// pin resolve it.
	Name string `json:"name"`
	// Version is the release the file declares, as semantic-version text.
	// Decides: it is the version a release publishes unchanged for the first
	// release.
	Version string `json:"version"`
	// Kind is what the rulebook is. Decides: it picks the overlay contract.
	Kind IdentityKind `json:"kind"`
	// Licences are the licences of the rulebook's kinds of content.
	Licences Licences `json:"licences"`
	// Language is the authoritative language, a language tag. Decides: it is
	// the one language whose text is the law and whose hash a translation
	// carries.
	Language string `json:"language"`
	// DocsURL is the base of the published pages. Display only: it makes
	// links and promises nothing about serving.
	DocsURL string `json:"docs_url,omitempty"`
	// ExplorerURL is the base of an explorer the owner hosts. Display only.
	ExplorerURL string `json:"explorer_url,omitempty"`
	// DocsProfile names the docs profile taken when none is asked for, "" for
	// none.
	DocsProfile string `json:"docs_profile,omitempty"`
	// Base is the rulebook this one is built on, at a release, nil for a
	// rulebook with no base.
	Base *Base `json:"base,omitempty"`
	// Bases are the layers below a release made on a base, each with its name,
	// version and fingerprint alone; a release writes them.
	Bases []Base `json:"bases,omitempty"`
	// Owners are the people who own the rulebook, shown in its views. A review
	// of checker code counts only where one of them made it. Decides: the
	// release refuses checker code no owner but its publisher reviewed.
	Owners []string `json:"owners"`
	// Governance is the rulebook's published rules for changing it.
	Governance Governance `json:"governance"`
	// Tested is the set of versions the last release was proven on.
	Tested *Tested `json:"tested,omitempty"`
	// Budgets are the length limits the prose lint holds statements to.
	Budgets *Budgets `json:"budgets,omitempty"`
	// Settings are what the rulebook sets for the projects it judges, over
	// gragas's own values.
	Settings *AuthoredSettings `json:"settings,omitempty"`
	// HandWrittenPresets are the tools whose presets the owners write by hand.
	// Decides: a read that ranks a value of a listed tool asks no plugin and
	// is not ended for want of one; a listed tool a plugin also serves, or one
	// no active or trial rule binds, is a finding.
	HandWrittenPresets []string `json:"hand_written_presets,omitempty"`
	// PresetsInTree is whether the generated presets lie in the tree; left out,
	// they do.
	// Decides: under false a generated preset that is not in the tree is no
	// finding, one that is there is one, and preset --apply writes none.
	PresetsInTree *bool `json:"presets_in_tree,omitempty"`
	// Private is whether the rulebook's texts are kept out of a project whose
	// pin does not say private; left out, it is public.
	// Decides: a project that is not marked private is told a rule's number and
	// not its text, and a release on a private base that does not say it too is
	// refused.
	Private bool `json:"private,omitempty"`
	// Require are the fields every skip, change and level line of a project
	// that touches a rule of the rulebook must hold; nil asks for none.
	// Decides: check fails on such a line without one.
	Require []string `json:"require,omitempty"`
	// Lock are the rulebook's locked rules, each a rule id or subject:<name>;
	// nil locks none. Decides: a project that takes the rulebook takes them as
	// they are, and check fails on each way round one.
	Lock []string `json:"lock,omitempty"`
	// Allow are the lines that open a locked rule for one project until a day.
	// Decides: check lists an open rule and does not fail on it.
	Allow []Allow `json:"allow,omitempty"`
	// CommittedGenerated are the generated files the repository commits, by
	// name: ids.lock, and rules.json unless the list leaves it out. Empty is
	// both. Decides: gen --check holds these to the sources and no other;
	// gen --apply writes every generated file either way.
	CommittedGenerated []string `json:"committed_generated,omitempty"`
}

// NoGeneratedPresets is true where the rulebook says no generated preset lies in
// its tree.
func (id RulebookIdentity) NoGeneratedPresets() bool {
	return id.PresetsInTree != nil && !*id.PresetsInTree
}

// Licences are the SPDX expressions of the three kinds of content.
type Licences struct {
	// Rules is the licence of the rules and their text. Display only.
	Rules string `json:"rules"`
	// CheckerCode is the licence of hand-written checker code. Display only.
	CheckerCode string `json:"checker_code,omitempty"`
	// Presets is the licence of the generated presets. Display only.
	Presets string `json:"presets,omitempty"`
}

// Base is a release of the rulebook another is built on. The lines that keep,
// leave out or change its rules are read from rulebook.json itself.
type Base struct {
	// Name is the base's short name. Decides.
	Name string `json:"name"`
	// Version is the release, as semantic-version text. Decides.
	Version string `json:"version"`
	// Source is where releases come from. Decides.
	Source string `json:"source,omitempty"`
	// Fingerprint is the content hash of the release, "" until a person writes
	// it. Decides: what is fetched and does not hash to it is refused.
	Fingerprint Digest `json:"fingerprint,omitempty"`
	// Publishers are the publishers of the base's checker code said yes to.
	// Decides.
	Publishers []string `json:"publishers,omitempty"`
	// Lock are the rules this layer of a release made on a base locks, each by
	// its id, and Allow the lines that open one. Decides.
	Lock  []string `json:"lock,omitempty"`
	Allow []Allow  `json:"allow,omitempty"`
	// Require are the fields this layer asks of a line of a project, and
	// RequireRules the rules of its release, which are those it asks them of.
	// Decides.
	Require      []string `json:"require,omitempty"`
	RequireRules []string `json:"require_rules,omitempty"`
}

// LockedBy are the locks the rulebook brings, under name, the one a project
// gives it: its own, and those of each layer below it, under the layer's name.
func (id RulebookIdentity) LockedBy(name string) []BookLock {
	var out []BookLock
	if len(id.Lock) > 0 {
		out = append(out, BookLock{Rulebook: name, Lock: id.Lock, Allow: id.Allow})
	}
	for _, b := range id.Bases {
		if len(b.Lock) > 0 {
			out = append(out, BookLock{Rulebook: b.Name, Of: name, Lock: b.Lock, Allow: b.Allow})
		}
	}
	return out
}

// AskedBy is LockedBy for require.
func (id RulebookIdentity) AskedBy(name string) []BookAsks {
	var out []BookAsks
	if len(id.Require) > 0 {
		out = append(out, BookAsks{Rulebook: name, Require: id.Require})
	}
	for _, b := range id.Bases {
		if len(b.Require) > 0 {
			out = append(out, BookAsks{Rulebook: b.Name, Of: name, Require: b.Require, Rules: b.RequireRules})
		}
	}
	return out
}

// Governance is what a rulebook publishes about changing it.
type Governance struct {
	// Contribution is how the rulebook takes changes. Decides.
	Contribution Contribution `json:"contribution"`
	// CheckerPublishers are the owners who may publish checker code. Decides.
	CheckerPublishers []string `json:"checker_publishers,omitempty"`
	// CheckerSecondReviewer says checker code needs a second reviewer.
	CheckerSecondReviewer bool `json:"checker_second_reviewer,omitempty"`
	// CheckerProof is the proof level third-party checker code must reach.
	// Decides.
	CheckerProof ProofLevel `json:"checker_proof,omitempty"`
	// DecisionRequired says a promotion needs a recorded decision. Decides.
	DecisionRequired bool `json:"decision_required"`
	// TrialReleases is the releases a trial's window takes; the window takes
	// 30 days too. Decides.
	TrialReleases int `json:"trial_releases"`
	// ReviewDays is the default cadence of a rule's review-by date, in days.
	// Decides.
	ReviewDays int `json:"review_days"`
}

// Tested is the versions a release was proven on.
type Tested struct {
	// Tools are the tools and their versions.
	Tools []Version `json:"tools,omitempty"`
	// Plugins are the plugins and their versions.
	Plugins []Version `json:"plugins,omitempty"`
	// Kits are the kits and their versions.
	Kits []Version `json:"kits,omitempty"`
	// Adapters are the adapters and their versions.
	Adapters []Version `json:"adapters,omitempty"`
	// MinEngine is the oldest engine that reads the release, as
	// semantic-version text. Decides.
	MinEngine string `json:"min_engine"`
}

// NamesTools says t names a tool version. A set that names none, one of
// min_engine alone among them, asks for no proof and holds no found version,
// as no set at all.
func (t *Tested) NamesTools() bool { return t != nil && len(t.Tools) > 0 }

// Version is one named thing at one version.
type Version struct {
	// Name is the tool, plugin, kit or adapter, as a slug.
	Name string `json:"name"`
	// Version is its version, as the thing itself writes it.
	Version string `json:"version"`
}

// AuthoredSettings are the settings rulebook.json sets.
type AuthoredSettings struct {
	// AgentsMaxFileBytes is the most bytes of the agent index and of each rule
	// file for agents; 0 is gragas's own. Decides.
	AgentsMaxFileBytes int `json:"agents_max_file_bytes,omitempty"`
}

// Budgets are the length limits of the prose lint.
type Budgets struct {
	// StatementWords is the most words a rule's statement has. Decides.
	StatementWords int `json:"statement_words,omitempty"`
	// ReasoningWords is the most words a rule's reasoning has. Decides.
	ReasoningWords int `json:"reasoning_words,omitempty"`
}

// Allow opens one locked rule for one project, the one whose pin holds the
// name Project, until the day Until. The name is what that project wrote of
// itself: the line is a record and no proof of who asks.
type Allow struct {
	Rule    string `json:"rule"`
	Project string `json:"project"`
	Reason  string `json:"reason"`
	Until   string `json:"until"`
	// Owner, ApprovedBy and ReviewBy are held where require asks for them.
	Owner      string `json:"owner,omitempty"`
	ApprovedBy string `json:"approved_by,omitempty"`
	ReviewBy   string `json:"review_by,omitempty"`
}
