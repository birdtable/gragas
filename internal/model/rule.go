package model

// Strength is how firmly a rule binds.
type Strength string

// The three strengths.
const (
	Must   Strength = "must"
	Should Strength = "should"
	May    Strength = "may"
)

// Strengths is the closed set.
func Strengths() []Strength { return []Strength{Must, Should, May} }

// Status is the state of a rule that people type. It has four values and
// nothing else: standing (proposed, enforced, reviewed, planned, advisory,
// retired) is derived from the status, the bindings and their proof, and is
// never a field of any type here (S32).
type Status string

// The four statuses.
const (
	Proposed Status = "proposed"
	Trial    Status = "trial"
	Active   Status = "active"
	Retired  Status = "retired"
)

// Statuses is the closed set.
func Statuses() []Status { return []Status{Proposed, Trial, Active, Retired} }

// Origin is how a rule came to be.
type Origin string

// The three origins.
const (
	Authored Origin = "authored"
	Imported Origin = "imported"
	Migrated Origin = "migrated"
)

// Origins is the closed set.
func Origins() []Origin { return []Origin{Authored, Imported, Migrated} }

// TargetType is what a pair or a binding is about.
type TargetType string

// The twelve target types.
const (
	TargetSource            TargetType = "source"
	TargetConfig            TargetType = "config"
	TargetMigration         TargetType = "migration"
	TargetContainer         TargetType = "container"
	TargetWorkflow          TargetType = "workflow"
	TargetIaC               TargetType = "iac"
	TargetAPISpec           TargetType = "api-spec"
	TargetProse             TargetType = "prose"
	TargetCommit            TargetType = "commit"
	TargetTelemetryRegistry TargetType = "telemetry-registry"
	TargetDependency        TargetType = "dependency"
	TargetPackage           TargetType = "package"
)

// TargetTypes is the closed set.
func TargetTypes() []TargetType {
	return []TargetType{TargetSource, TargetConfig, TargetMigration, TargetContainer, TargetWorkflow, TargetIaC,
		TargetAPISpec, TargetProse, TargetCommit, TargetTelemetryRegistry, TargetDependency, TargetPackage}
}

// Severity is how loudly a tool reports a binding's entry.
type Severity string

// The three severities a tool reports at, and off.
const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
	// SeverityOff is a binding that switches its entry off, with a reason: it
	// holds nothing, so it is never one of Severities, a tool reports nothing
	// at it, and a binding record, which tightens, never takes it.
	SeverityOff Severity = "off"
)

// Severities is the closed set a tool reports at, the strongest first.
func Severities() []Severity { return []Severity{SeverityError, SeverityWarning, SeverityInfo} }

// BindingSeverities is the closed set a rule's binding takes: Severities, then
// off, below every one of them.
func BindingSeverities() []Severity { return append(Severities(), SeverityOff) }

// RunPoint is where in the work a binding runs. It is a field beside the
// rung: the rung says how the rule is held, the run point when.
type RunPoint string

// The seven run points.
const (
	RunEdit    RunPoint = "edit"
	RunCommit  RunPoint = "commit"
	RunPush    RunPoint = "push"
	RunLand    RunPoint = "land"
	RunReview  RunPoint = "review"
	RunRelease RunPoint = "release"
	RunDeploy  RunPoint = "deploy"
)

// RunPoints is the closed set.
func RunPoints() []RunPoint {
	return []RunPoint{RunEdit, RunCommit, RunPush, RunLand, RunReview, RunRelease, RunDeploy}
}

// Backing is what a citation of a source backs.
type Backing string

// The two things a citation backs, as the published rule_sources.backs
// takes them: the rule's statement, or the check that proves it.
const (
	BacksStatement Backing = "statement"
	BacksCheck     Backing = "check"
)

// Backings is the closed set.
func Backings() []Backing { return []Backing{BacksStatement, BacksCheck} }

// format3Backs is format 3's word for each backing, as gragas-rules v1.1.0
// publishes it: a published format is frozen, so the YAML keeps rule where
// the model says statement. It is the one table of the pairs; the format-3
// reader and the writers of format-3 YAML both use it, through
// BackingOfFormat3 and Format3, here because the contexts may not import
// each other. It is a function, not a package variable, so a build that
// never maps a backing (the stand-in) links none of it.
func format3Backs() [2]format3Pair {
	return [2]format3Pair{{BacksStatement, "rule"}, {BacksCheck, "check"}}
}

// format3Pair is one backing and the word format 3 writes for it.
type format3Pair struct {
	backing Backing
	word    string
}

// Format3 is the word format 3 writes for b; a backing the table lacks is
// written as it is, for the schema to name.
func (b Backing) Format3() string {
	for _, p := range format3Backs() {
		if p.backing == b {
			return p.word
		}
	}
	return string(b)
}

// format3ReadOnly is the backs word format 3 takes and gragas never writes:
// threshold, a number in the statement, reads as the statement.
const format3ReadOnly = "threshold"

// Format3Words is every backs word format 3 takes, in its schema's order:
// the table's words, with threshold read only.
func Format3Words() []string {
	t := format3Backs()
	return []string{t[0].word, format3ReadOnly, t[1].word}
}

// BackingOfFormat3 is the backing a format-3 backs word reads as. threshold
// reads as the statement and is never written; a word the table lacks is
// kept as written, for the schema to name.
func BackingOfFormat3(word string) Backing {
	if word == format3ReadOnly {
		return BacksStatement
	}
	for _, p := range format3Backs() {
		if p.word == word {
			return p.backing
		}
	}
	return Backing(word)
}

// Rung is how a binding holds its rule: 0 upstream preset, 1 configured
// built-in, 2 pattern, 3 own plugin or analyzer, 4 fact held by a policy
// tool, 5 test or kit, 6 review. Decides: standing is derived from it.
type Rung int

// MaxRung is the highest rung.
const MaxRung Rung = 6

// Rule is one rule, as gragas holds it once a rulebook is read. It carries no
// anchor: no rule is read from a guide.
type Rule struct {
	// Held says the rule's texts were left out, its example pairs with them.
	// WholeBook.Shown alone sets it, and no file holds it. Decides: what a tool
	// prints is not shown where its config holds a setting of such a rule.
	Held bool `json:"-"`
	// ID is the rule's frozen id. Decides.
	ID RuleID `json:"id"`
	// Aliases are the ids the rule had before it was renumbered. Decides.
	Aliases []RuleID `json:"aliases,omitempty"`
	// Statement is the rule in one sentence. Display only: the hash of its
	// text decides whether a translation is stale.
	Statement string `json:"statement"`
	// Strength is how firmly the rule binds. Decides.
	Strength Strength `json:"strength"`
	// Status is the rule's status. Decides.
	Status Status `json:"status"`
	// Scope is where the rule applies. Decides.
	Scope *RuleScope `json:"scope,omitempty"`
	// Files are the path patterns of the files the rule is about, or
	// "repository" alone for the repository as a whole; none where the rule
	// does not say. Decides: check weighs a must rule that waits for a place
	// by them.
	Files []string `json:"files,omitempty"`
	// Exemptions are the scope exceptions, each with a reason. Decides.
	Exemptions []Exemption `json:"exemptions,omitempty"`
	// Reasoning is why the rule holds. Decides: upgrade asks about a
	// project's words again where it changed.
	Reasoning *Reasoning `json:"reasoning,omitempty"`
	// Pairs are the rule's example pairs, one folder each under pairs/.
	Pairs []Pair `json:"pairs,omitempty"`
	// Owner is who answers for the rule. Decides: the guard refuses a hand
	// edit of it, which only rule edit makes (S59).
	Owner string `json:"owner,omitempty"`
	// ReviewBy is the date an active rule is next confirmed, as YYYY-MM-DD.
	// Decides: an overdue date is a finding.
	ReviewBy string `json:"review_by,omitempty"`
	// ZeroBy is the date a planned rule should have an effective binding, as
	// YYYY-MM-DD. Decides: a planned rule past it is an attention item.
	ZeroBy string `json:"zero_by,omitempty"`
	// Relations are the rule's links to other rules. Decides: the guard
	// refuses a hand edit of them (S59).
	Relations *Relations `json:"relations,omitempty"`
	// Origin is how the rule came to be. Decides: an imported rule is
	// grandfathered.
	Origin Origin `json:"origin"`
	// Sources are what the rule cites. Decides: a rule leaves proposed only
	// with one.
	Sources []Citation `json:"sources,omitempty"`
	// Bindings are the tool entries that hold the rule. Decides.
	Bindings []Binding `json:"bindings,omitempty"`
	// ReplacedBy is the rule that took this one's place. Decides.
	ReplacedBy RuleID `json:"replaced_by,omitempty"`
	// Replaces is the rule of the rulebook an own rule of a project switches
	// off there; in a rulebook it has no effect.
	Replaces *Replaces `json:"replaces,omitempty"`
	// Own says the rule is the project's own, from the folder its pin names.
	Own bool `json:"-"`
	// From is the rulebook the rule was born in, "" for the rulebook's own. An
	// upgrade, a release and check decide by it whether a line of a project still names the rule it
	// was written for; nothing else is allowed or trusted because of it.
	From string `json:"-"`
	// Level is how loud the rulebook's line on its base has the rule, "" as
	// the release has it.
	Level Loudness `json:"-"`
	// Books are the rulebooks of the pin the rule came from, where the pin
	// names two or more; none in a book of one.
	Books []string `json:"-"`
	// Tags is what the rule is about, as the tag rows the store gives it: a
	// context asks a rule's tags, never a layer, part or concern of it. Like
	// Standing it comes from the tables, so no file format writes it.
	Tags []RuleTag `json:"-"`
	// Standing is the rule's standing as the store's rule_standing view gives
	// it, read and never derived here; it is empty in a book not loaded from
	// the tables.
	Standing string `json:"-"`
}

// Replaces names the rule another one takes the place of, and why.
type Replaces struct {
	Rule   RuleID `json:"rule"`
	Reason string `json:"reason"`
}

// RuleTag is one tag a rule carries, with the dimension the tag is of.
type RuleTag struct {
	Tag       string
	Dimension string
}

// RuleScope is where a rule applies. A field given must hold and an absent field
// holds.
type RuleScope struct {
	// Parts are part slugs.
	Parts []string `json:"parts,omitempty"`
	// Paths are slash-separated globs from the project's folder, but one with
	// .github from the repository's root, matched case-sensitively against a
	// tracked path.
	Paths []string `json:"paths,omitempty"`
	// Kinds are kind slugs of the structure.
	Kinds []string `json:"kinds,omitempty"`
	// Tags are the tags of every other dimension, each dimension:name, as a
	// rulebook's tables give them: the YAML form writes none.
	Tags []string `json:"-"`
}

// Exemption is a scope exception by path or kind.
type Exemption struct {
	// Paths are slash-separated globs from the project's folder, but one with
	// .github from the repository's root, matched case-sensitively against a
	// tracked path. Decides.
	Paths []string `json:"paths,omitempty"`
	// Kinds are kind slugs of the structure. Decides.
	Kinds []string `json:"kinds,omitempty"`
	// Tags are the tags of every other dimension, each dimension:name.
	Tags []string `json:"-"`
	// Reason says why the exception holds. Display only.
	Reason string `json:"reason"`
}

// Reasoning is the explanation of a rule. All of it is display only.
type Reasoning struct {
	// Definition says what the rule means.
	Definition string `json:"definition,omitempty"`
	// Pros are the reasons for the rule.
	Pros []string `json:"pros,omitempty"`
	// Cons are the costs of the rule.
	Cons []string `json:"cons,omitempty"`
	// Decision is the slug of the decision that settles the rule. Decides: a
	// reference that must resolve.
	Decision string `json:"decision,omitempty"`
}

// Pair is a rule's example pair: a good and a bad example in the folder
// pairs/<rule id>/<number>/.
type Pair struct {
	// Number is the pair's folder number. Decides.
	Number int `json:"number"`
	// Target is what the pair's files are. Decides.
	Target TargetType `json:"target"`
}

// Relations are a rule's links to other rules, by id. Each decides.
type Relations struct {
	// Relates are rules about the same matter.
	Relates []RuleID `json:"relates,omitempty"`
	// Conflicts are rules that cannot both hold.
	Conflicts []RuleID `json:"conflicts,omitempty"`
	// Depends are rules this one needs.
	Depends []RuleID `json:"depends,omitempty"`
	// Covers are rules this one holds as written or stricter.
	Covers []RuleID `json:"covers,omitempty"`
}

// Citation is one use of a source by a rule.
type Citation struct {
	// Ref is the source's slug. Decides: it must resolve.
	Ref string `json:"ref"`
	// Where is the place inside the source. Display only.
	Where string `json:"where,omitempty"`
	// Says is what the source says there, at most forty words. Display only.
	Says string `json:"says,omitempty"`
	// Backs is what the citation backs. Decides.
	Backs Backing `json:"backs"`
}

// Binding holds a rule in one entry of one tool.
type Binding struct {
	// Tool is the tool's slug. Decides: an adapter is found by it.
	Tool string `json:"tool"`
	// Target is what the entry is about. Decides.
	Target TargetType `json:"target"`
	// Key is the tool's entry, or at rung 6 the review question. Decides.
	Key string `json:"key"`
	// Value is the entry's value, or at rung 6 when the question applies.
	// Decides.
	Value any `json:"value,omitempty"`
	// Options are the entry's options. Decides.
	Options map[string]any `json:"options,omitempty"`
	// Severity is how loudly the tool reports the entry, or off. Decides.
	Severity Severity `json:"severity"`
	// Reason is why the entry is switched off: required at severity off and
	// refused at any other, prose a reader acts on. Display only.
	Reason string `json:"reason,omitempty"`
	// Misses is what of the rule the entry does not check, prose a reader
	// weighs the binding by; refused at severity off. Decides: any miss is half.
	Misses string `json:"misses,omitempty"`
	// NoTool is why no tool can judge the rule, on a binding at the review
	// rung alone, and on no rule a tool's check holds.
	NoTool string `json:"no_tool,omitempty"`
	// Fills says which of the entry's values a project's places fill, kept as
	// written. Decides.
	Fills any `json:"fills,omitempty"`
	// ShownBy is what shows that a project has what a binding waiting for a
	// place is about: with none of it seen, the project has nothing to name.
	// Decides.
	ShownBy []ShownMark `json:"shown_by,omitempty"`
	// Rung is how the binding holds the rule. Decides.
	Rung Rung `json:"rung"`
	// RunPoint is where in the work the binding runs. Decides.
	RunPoint RunPoint `json:"run_point"`
	// Remedy names the tool's fixer, which gragas never runs. Display only.
	Remedy string `json:"remedy,omitempty"`
	// Pair is the number of the pair that proves the binding. Decides.
	Pair int `json:"pair,omitempty"`
	// PairPath is the path the pair stands at in the fixture it is run in.
	// Decides.
	PairPath string `json:"pair_path,omitempty"`
	// Tightens is the parent's or imported rule this binding tightens, in an
	// child rulebook or an importer. Decides.
	Tightens RuleID `json:"tightens,omitempty"`
	// Checker is the name of the rulebook's checker-code declaration,
	// checkers/<name>/, the binding's entry comes from, when the entry is the
	// rulebook's own plugin or analyzer; "" for a tool's own entry.
	// Decides: which declared checker code the binding needs.
	Checker string `json:"checker,omitempty"`
	// Place is the n of the binding's row in a rulebook kept as tables, where
	// it is not the binding's position in the rule's list; 0 where it is.
	// Display only.
	Place int `json:"-"`
	// MembersAdd is the options of this entry under whose object a member of a
	// new name only adds to what the tool refuses, as the manifest of the
	// installed plugin says (members_add). No rulebook writes it: link.Told
	// sets it, and without it the options of the entry join only where equal.
	MembersAdd []string `json:"-"`
	// Owner says the rule itself gives what the entry bans to one place, which
	// a project may name; nil where it gives it to none. Decides.
	Owner *BindingOwner `json:"owner,omitempty"`
	// Taken says the entry's check is a base's, whose proof a release took with
	// it: the rulebook's own tested set asks nothing of the entry. No rulebook
	// writes it: the load of a rulebook on a base sets it. Decides.
	Taken bool `json:"-"`
}

// BindingOwner is the one place a ban does not hold, as the rulebook says it.
type BindingOwner struct {
	// What says what the place is, prose a reader acts on. Display only.
	What string `json:"what"`
	// Place is file or folder, "" read as file. Decides.
	Place string `json:"place,omitempty"`
	// Per is repository, "" read as that: one place in the repository. Decides.
	Per string `json:"per,omitempty"`
}

// The values of a BindingOwner's Place and Per.
const (
	PlaceFile     = "file"
	PlaceFolder   = "folder"
	PerRepository = "repository"
)

// Filled is o with its place and per written out.
func (o BindingOwner) Filled() BindingOwner {
	if o.Place == "" {
		o.Place = PlaceFile
	}
	if o.Per == "" {
		o.Per = PerRepository
	}
	return o
}

// A ShownMark is one sign of a binding's shown_by: a path pattern or the name of a
// dependency, never both.
type ShownMark struct {
	Path       string `json:"path,omitempty"`
	Dependency string `json:"dependency,omitempty"`
}
