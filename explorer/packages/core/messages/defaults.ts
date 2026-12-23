// Every user-visible word of the explorer, in plain English, as data
// (web.content.1, web.content.12). A host may override a key (index.ts holds the
// check that an override keeps the placeholders). A key whose value is an object
// is a plural: one function picks the form (web.content.3). A {name} is a
// placeholder; a sentence built from parts is one key with parameters, never
// words glued in a component (web.content.9).
//
// The standing, mark, observation and proof words are spec 17, word for word, and
// are the words the terminal prints. test/words.test.ts holds them to spec 17.
import { product } from "./product.ts";

/** The language the words below are written in (web.content.6). */
export const catalogueLanguage = "en";

export const defaultMessages = {
  "status.proposed": "proposed",
  "status.trial": "trial",
  "status.active": "active",
  "status.retired": "retired",

  "standing.proposed": "proposed",
  "standing.enforced": "enforced",
  "standing.reviewed": "reviewed",
  "standing.planned": "planned",
  "standing.advisory": "advisory",
  "standing.retired": "retired",

  "mark.trial": "trial",
  "mark.blocked": "blocked",
  "mark.unproven": "unproven",
  "standing.marked": "{standing}, {mark}",

  "observation.as-set": "as-set",
  "observation.tighter": "tighter",
  "observation.weaker": "weaker",
  "observation.absent": "absent",
  "observation.unmapped": "unmapped",
  "observation.excluded": "excluded",
  "observation.unmapped-excluded":
    "unmapped, was excluded by {overlay} ({decision})",

  "proof.pass": "pass",
  "proof.fail": "fail",
  "proof.not-run": "not run",
  "proof.reviewed": "reviewed",
  "proof.isolated": "isolated",
  "proof.sandboxed": "sandboxed",

  "frame.unreleased": "Unreleased rulebook: not a published release.",
  "frame.missing":
    "{file} was not found. The explorer has nothing to show until it exists.",
  "frame.missing.rows":
    "{file} was not found. The explorer has nothing to show until it exists. `gragas explorer` makes it.",
  "frame.no-rows": "{file} holds no rules.",
  "frame.not-ready":
    "{file} is contract {document}, and this explorer reads {reader}. Use the explorer that matches the release.",
  "frame.not-ready.rows":
    "{file} was written by gragas {document}, and this page is {reader}. Open the page that program writes.",
  "frame.other-release":
    "The report is from release {report}; the rulebook is {bundle}.",
  "frame.other-release.mark": "Not in this report's release.",
  "frame.stale": {
    one: "Showing data from {count} min ago: the last refresh failed.",
    other: "Showing data from {count} min ago: the last refresh failed.",
  },
  "frame.stale.now":
    "Showing data from under a minute ago: the last refresh failed.",
  "frame.retry": "Retry",

  "state.ready": "ready",
  "state.loading": "loading",
  "state.empty": "empty",
  "state.error": "error",
  "state.stale": "stale",
  "state.disconnected": "disconnected",

  "absent.not-in-bundle": "not in the release",
  "absent.none-recorded": "none recorded",
  "absent.no-release": "There is no release yet.",
  "absent.not-on-page": "not on this page yet",
  "absent.not-proven": "no pass recorded",
  "absent.not-run": "not run",
  "absent.contract-gap": "the contract has no field for it yet",
  "absent.structured": "a structured value, shown by the rule view",

  "proof.reason.no-pair": "no pair",
  "proof.reason.tool-missing": "tool missing",
  "proof.reason.limit-hit": "limit hit",
  "proof.reason.sandbox-missing": "sandbox missing",
  "proof.reason.tool-failed": "tool failed",

  "release.unreleased": "unreleased",
  "count.rules": { one: "{count} rule", other: "{count} rules" },
  "count.findings": { one: "{count} finding", other: "{count} findings" },
  "count.shown-of-total": "{shown} of {total}",

  // The words of the parts: what a control says when the page that
  // uses it does not say otherwise.
  "part.retry": "Retry",
  "part.close": "Close",
  "part.dismiss": "Dismiss",
  "part.copy": "Copy",
  "part.copied": "Copied",
  "part.copy.value": "Copy {value}",
  "part.copied.value": "Copied {value}",
  // How two parts of a line are joined: a locale changes the order or the
  // punctuation here, never in a component (web.content.9).
  "part.sentences": "{first}. {next}",
  "part.clauses": "{first}, {next}",
  "part.items": "{first}; {next}",
  "part.labelled": "{label}: {value}",
  "part.ratio": "{part} / {whole}",
  "part.filters": "Filters",
  "part.filters.set": "Filters, {count} set",
  "part.filters.clear": "Clear filters",
  "part.filter.remove": "Remove filter {name}",
  "part.palette.label": "Command palette",
  "part.palette.placeholder": "Type a command or search",
  "part.palette.empty": "No matching command",
  "part.panel.close": "Close panel",
  "part.dash.none": "none, {reason}",
  "part.error.heading": "Something went wrong",
  "part.offline.heading": "Disconnected",
  "part.offline.at": "Last tried {time}.",
  "part.link.new-tab": "(opens in a new tab)",
  "part.banner.info": "Note",
  "part.banner.success": "Done",
  "part.banner.warning": "Warning",
  "part.banner.error": "Error",
  "part.bar.label": "Rules by standing",
  "part.table.empty": "Nothing to show",

  // The words of the standalone shell: the chrome around a view,
  // the names of the eleven views, and the router's default pages.
  "shell.name": `${product} rulebook explorer`,
  "shell.title": `{view} · ${product} explorer`,
  "shell.nav": "Rulebook views",
  "shell.skip": "Skip to content",
  "shell.unreleased": "Unreleased rulebook: not a published release.",
  "shell.footer": "Rulebook {rulebook} · Engine {engine}",
  "shell.loading": "Loading the rulebook",
  "shell.data.failed": "{file} could not be read.",
  "shell.not-found.heading": "Page not found",
  "shell.not-found.body": "Nothing is at {path}. Pick a view from the list.",
  "shell.error.search":
    "This address carries a value the page does not accept.",
  "shell.error.unexpected": "The page could not be drawn.",

  // The words of the element (<gragas-explorer>): its refusals and its link
  // to the full explorer for a view wider than a part page's slot.
  "element.view.here":
    "The here view is not offered in an embedded explorer. Pick another view.",
  "element.view.unknown": "{view} is not one of the explorer's views.",
  "element.view.needs-rule": "The {view} view needs a rule attribute.",
  "element.open-full": "Open in the full explorer",
  "shell.view.rules": "Rules",
  "shell.view.rule": "Rule",
  "shell.view.relations": "Relations",
  "shell.view.rulebooks": "Rulebooks",
  "shell.view.tools": "Tools",
  "shell.view.coverage": "Coverage",
  "shell.view.standing": "Standing",
  "shell.view.health": "Health",
  "shell.view.here": "Here",
  "shell.here.unavailable":
    "The here view is not in this packaging. It shows a project's own report, which only the standalone page carries.",

  // The health view: the seven numbers, how each is derived, the
  // change of the release, and the two sets of an overlay (S29, S54).
  "health.question":
    "How complete and how proven is this rulebook, by the seven numbers the release claims?",
  "health.set.own": "Its own rules",
  "health.set.resolved": "The resolved chain",
  "health.tiles": "The seven numbers",
  "health.label.rules-held": "Rules held",
  "health.label.entries-explained": "Entries explained",
  "health.label.proof-pass-rate": "Proof pass rate",
  "health.label.completeness": "Completeness",
  "health.label.review-currency": "Review currency",
  "health.label.attention-size": "Attention size",
  "health.label.days-to-active-median": "Median days to active",
  "health.derivation.rules-held":
    "Live rules with at least one coverage entry, over live rules.",
  "health.derivation.entries-explained":
    "Coverage entries that map to a rule, over all coverage entries.",
  "health.derivation.proof-pass-rate":
    "Proof results that passed, over those that ran. A result not run, or reviewed by a person, did not run.",
  "health.derivation.completeness":
    "Active rules with a source, a pair and a decision, over active rules.",
  "health.derivation.review-currency":
    "Live rules whose review-by date has not passed, over live rules that have one.",
  "health.derivation.attention-size":
    "Rules with at least one attention item. A rule counts once.",
  "health.derivation.days-to-active-median":
    "Whole days from a rule's proposal to its becoming active, the median.",
  "health.value.percent": "{value}%",
  "health.value.days": { one: "{count} day", other: "{count} days" },
  "health.proof.counts": "{passed} of {ran} that ran; {notRun} not run",
  "health.change.heading": "Change in this release",
  "health.change.line": {
    one: "{count} change in {release}",
    other: "{count} changes in {release}",
  },
  "health.change.previous": "Previous release in the changelog: {version}",
  "health.change.delta": "Change since the previous release",
  "health.change.kind": "{kind} {count}",
  "health.change.none": "No change recorded for {release}.",
  "health.no-rules": "no rules",
  "health.reason.no-live-rule": "no rule is active or trial",
  "health.reason.no-entries": "the rulebook has no entries",
  "health.reason.no-proof": "no proof ran",
  "health.reason.stale-proof": "a proof is out of date",
  "health.reason.no-active-rule": "no rule is active",
  "health.reason.no-review-by": "no live rule has a review-by date",
  "health.reason.no-activation":
    "no rule went from proposed to active in the history",

  "absent.none-in-part": "no live rules or no entries in this part",

  // The coverage view: rules to entries and entries to rules.
  "coverage.question":
    "Rules to entries and entries to rules: what is held, what explains nothing, what is planned?",
  "coverage.ratios": "The two ratios",
  "coverage.no-part": "No part has the short {part} in this rulebook.",
  "coverage.held": "Rules held",
  "coverage.held.of": "{n} of {m} live rules have an entry",
  "coverage.explained": "Entries explained",
  "coverage.explained.of": "{n} of {m} entries trace to a rule",
  "coverage.switch": "Colour by standing",
  "coverage.switch.all": "all standings",
  "coverage.by-part": "By part and layer",
  "coverage.by-tool": "By tool",
  "coverage.part.row": "{name} ({layer})",
  "coverage.rules-held": "held {n} of {m}",
  "coverage.entries-traced": "traced {n} of {m}",
  "coverage.tool.row": "{tool}: traced {n} of {m}",
  "coverage.upstream": "Upstream set: {rulebook} {version}",
  "coverage.upstream.count": {
    one: "{count} rule it supplies",
    other: "{count} rules it supplies",
  },
  "coverage.upstream.open": "Show its entries",
  "coverage.upstream.close": "Hide its entries",
  "coverage.no-rules": "no rules",
  "coverage.handbook":
    "There is nothing to cover yet; read the handbook to write the first rule.",

  // The terms view: each term, its literal, its definition in the
  // chosen language, its translations and the rules that use it.
  "terms.question":
    "What does this word mean in this rulebook, what literal does it carry, and where is it used?",
  "terms.count": { one: "{count} term", other: "{count} terms" },
  "terms.literal": "Literal",
  "terms.definition": "Definition",
  "terms.used-by": "Used by",
  "terms.used-by.none": "No rule's statement or reasoning uses it.",
  "terms.no-terms": "no terms",
  "terms.handbook":
    "The rulebook defines no term yet; read the handbook to add the first.",
  "terms.focused": "linked from a rule",

  // The relations view: the graph one hop
  // around an entity, and the same edges as a list for assistive technology.
  "relations.question":
    "What is connected to this entity: rules, decisions, sources, bindings, tool entries, parts and terms?",
  "relations.around": "Around {kind} {id}",
  "relations.graph": "Graph around {id}",
  "relations.counts": {
    one: "{count} connection shown",
    other: "{count} connections shown",
  },
  "relations.list": "The same connections, as a list",
  "relations.row": "{from} {label} {to}",
  "relations.kind.rule": "rule",
  "relations.kind.decision": "decision",
  "relations.kind.source": "source",
  "relations.kind.binding": "binding",
  "relations.kind.tool-entry": "tool entry",
  "relations.kind.part": "part",
  "relations.kind.term": "term",
  "relations.edge.cites": "cites",
  "relations.edge.covers": "covers",
  "relations.edge.holds": "holds",
  "relations.edge.defined-in": "is defined in",
  "relations.nodes": "Entities in the graph",
  "relations.node.open": "Open {kind} {id}",
  "relations.node.expand": "Show one more hop around {id}",
  "relations.node.collapse": "Hide the extra hop around {id}",
  "relations.node.more": {
    one: "{count} more connection",
    other: "{count} more connections",
  },
  "relations.node.unheld": "named here, not held by this release",
  "relations.missing": "{kind} {id} is not in this release",
  "relations.bad-kind": "{kind} is not an entity the graph can be drawn around",
  "relations.no-entity": "no entity",
  "relations.handbook":
    "The rulebook holds nothing to draw yet; read the handbook to write the first rule.",

  // The rulebooks view: the chain this rulebook
  // belongs to, its imports, its rule maps, its governance and its licences.
  "rulebooks.question":
    "What chain am I looking at: its parent, its imports, its rule maps and how it is governed?",
  "rulebooks.chain": "Chain",
  "rulebooks.chain.role.parent": "Parent",
  "rulebooks.chain.role.this": "This rulebook",
  "rulebooks.chain.role.import": "Import",
  "rulebooks.chain.pin": "pinned at {version}",
  "rulebooks.kind": "Kind",
  "rulebooks.imports": "Imports by part",
  "rulebooks.imports.none": "This rulebook imports no part of another.",
  "rulebooks.imports.parts": "parts: {parts}",
  "rulebooks.imports.parts.all": "every part",
  "rulebooks.imports.hash": "fingerprint: {hash}",
  "rulebooks.maps": "Rule maps",
  "rulebooks.maps.none": "No rulebook maps its rules onto this one.",
  "rulebooks.maps.counts":
    "{kept} kept, {tighter} tighter, {weaker} weaker, {gone} gone, {new} new",
  "rulebooks.maps.moved": "{arrived} arrived here, {left} left",
  "rulebooks.governance": "Governance",
  "rulebooks.governance.contribution": "Contribution",
  "rulebooks.governance.decision": "A decision is required",
  "rulebooks.governance.decision.yes": "yes",
  "rulebooks.governance.decision.no": "no",
  "rulebooks.governance.trial": "Trial releases",
  "rulebooks.governance.review": "Review, in days",
  "rulebooks.licences": "Licences",
  "rulebooks.licence.rules": "Rules",
  "rulebooks.licence.checker-code": "Checker code",
  "rulebooks.licence.presets": "Presets",
  "rulebooks.no-rulebook": "no rulebook",
  "rulebooks.handbook":
    "There is no rulebook to describe yet; read the handbook to start one.",

  // The rule view (gragas#2396): one rule, its panels and the terms it uses.
  "rule.question":
    "What does this rule say, why, how is it held, and how did it get here?",
  "rule.missing": "No rule goes by {id}.",
  "rule.anatomy": "What it says",
  "rule.reasoning": "Reasoning",
  "rule.pairs": "Pairs",
  "rule.pairs.line": "pair {number}, a {target}",
  "rule.bindings": "Bindings",
  "rule.bindings.none": "No tool is bound to this rule.",
  "rule.binding.line": "rung {rung}, runs {point}",
  "rule.binding.remedy": "Remedy",
  "rule.binding.proof": "Proof",
  "rule.decisions": "Decisions",
  "rule.decisions.none": "No decision cites this rule.",
  "rule.decision.line": "{title}, {who}, {date}",
  "rule.sources": "Sources",
  "rule.sources.none": "No source is recorded.",
  "rule.history": "History",
  "rule.history.none": "No step of its history is recorded.",
  "rule.history.step": "step {number}",
  "rule.history.status": "to {status}",
  "rule.history.decision": "decision {decision}",
  "rule.terms": "Terms it uses",
  "rule.terms.none": "Its statement and reasoning use no defined term.",
  "rule.relations": "Related rules",
  "rule.relations.none": "No rule is related to it.",
  "rule.relations.line": "{kind}",
  "rule.retired": "This rule is retired.",
  "rule.retired.replaced": "Replaced by",
  "rule.relations-view": "Everything that touches it",

  // The changelog view: each release's changes with the bump kind,
  // the consumer action and the remedy. Nothing is applied here.
  "changelog.question":
    "What changed in each release, and what does a project do about each change?",
  "changelog.nothing-applied":
    "Nothing is applied here: upgrade in the project applies a change after a yes, and works out which action your project needs from its lock.",
  "changelog.count": {
    one: "{count} release, {changes} changes",
    other: "{count} releases, {changes} changes",
  },
  "changelog.release": "Release {version}",
  "changelog.release.bump": "{bump} release",
  "changelog.release.date": "on {date}",
  "changelog.release.changes": {
    one: "{count} change",
    other: "{count} changes",
  },
  "changelog.filter.change": "Change",
  "changelog.filter.action": "Consumer action",
  "changelog.filter.all": "all",
  "changelog.filter.action.some": "needs an action",
  "changelog.filter.action.none": "none",
  "changelog.filter.clear": "Clear filters",
  "changelog.filter.shown": {
    one: "{count} change shown of {total}",
    other: "{count} changes shown of {total}",
  },
  "changelog.no-match": "no change matches these filters",
  "changelog.no-changes": "no changes",
  "changelog.handbook":
    "The changelog is empty until a release records its first change.",
  "changelog.change": "Change",
  "changelog.entity": "What changed",
  "changelog.sentence": "In a sentence",
  "changelog.action": "Consumer action",
  "changelog.action.none": "none: a project does nothing about this change",
  "changelog.remedy": "Remedy",
  "changelog.diff": "Diff",
  "changelog.diff.link": "Open the diff",
  "changelog.diff.checker-code": "Open the checker code diff",
  "changelog.retired": "retired: its rule view says what replaced it",
  "changelog.kind.rule": "rule",
  "changelog.kind.term": "term",
  "changelog.kind.checker-code": "checker code",
  "changelog.kind.other": "entry",
  "changelog.change.added": "added",
  "changelog.change.changed": "changed",
  "changelog.change.weakened": "weakened",
  "changelog.change.tightened": "tightened",
  "changelog.change.retired": "retired",
  "changelog.change.restored": "restored",
  "changelog.change.replaced": "replaced",
  "changelog.bump.major": "major",
  "changelog.bump.minor": "minor",
  "changelog.bump.patch": "patch",
  "shell.view.changelog": "Changelog",
  "shell.view.terms": "Terms",
  // The attention view: which rules need a person now, and why.
  "attention.question": "Which rules need a person now, and why?",
  "attention.today":
    "Judged against {date}, read from this device's clock when the page opened.",
  "attention.count": {
    one: "{count} rule needs a person, in {items} items",
    other: "{count} rules need a person, in {items} items",
  },
  "attention.all-proposed":
    "Every rule is still proposed, so the whole book is listed, grouped by what is missing.",
  "attention.nothing": "no rule needs a person today",
  "attention.nothing.counted":
    "no rule needs a person today on what was counted",
  "attention.trial.uncounted": "on trial, releases not counted",
  "attention.handbook":
    "Attention is computed on demand from the release's dates, so it is never written as a page.",
  "attention.filter.kind": "Kind",
  "attention.filter.all": "all",
  "attention.filter.clear": "Clear filter",
  "attention.filter.shown": {
    one: "{count} item shown",
    other: "{count} items shown",
  },
  "attention.group.empty": "no rule in this kind",
  "attention.group.count": { one: "{count} rule", other: "{count} rules" },
  "attention.kind.unproven": "Unproven binding",
  "attention.kind.missing": "Missing example pair, source or decision",
  "attention.kind.overdue": "Overdue review-by",
  "attention.kind.past-zero-by": "Planned past zero-by",
  "attention.kind.trial-overrun": "Trial over its allowed releases",
  "attention.kind.blocked": "Blocked binding",
  "attention.kind.override-rate": "High override rate",
  "attention.why.unproven":
    "A binding of this rule has no passing proof: it is missing, failing or not run.",
  "attention.why.missing": "It lacks: {what}.",
  "attention.why.overdue":
    "Its review-by date is past: the owner confirms, changes or retires it.",
  "attention.why.past-zero-by": "It is still planned after its zero-by date.",
  "attention.why.trial-overrun":
    "It has shipped in {shipped} releases as a trial; the allowance is {allowed}.",
  "attention.why.blocked":
    "A binding of this rule is in an unresolved entry conflict.",
  "attention.override-rate.none": "override rate: no batches given",
  "attention.override-rate.why":
    "The explorer reads one release and never carries report batches, so this kind is not computed here; the attention command takes two batches.",
  "attention.missing.pair": "an example pair",
  "attention.missing.source": "a source",
  "attention.missing.decision": "a decision",
  "attention.item.rule": "Rule",
  "attention.item.date": "When",
  "attention.item.owner": "Owner",
  "attention.item.why": "Why",
  "attention.item.date.review-by": "review-by",
  "attention.item.date.zero-by": "zero-by",
  "attention.conflicts": "Open conflicts",
  "attention.conflicts.none": "no open conflict",
  "attention.conflicts.fix": "Fix:",
  "shell.view.attention": "Attention",

  // The words of the rules view.
  "rules.question":
    "Which rules apply to a program like mine, and what holds each?",
  "rules.scope": "The rules of the rulebook, as it states them.",
  "rules.filters": "Filter the rules",
  "rules.search": "Search the rules",
  "rules.search.placeholder": "Search by id, alias or statement",
  "rules.shown": "{shown} of {total} rules match",
  "rules.facet.part": "Part",
  "rules.facet.kind": "Kind",
  "rules.facet.strength": "Strength",
  "rules.facet.standing": "Standing",
  "rules.facet.mark": "Mark",
  "rules.facet.tool": "Tool",
  "rules.facet.owner": "Owner",
  "rules.facet.status": "Status",
  "rules.facet.any": "any",
  "rules.facet.option": "{value} ({count})",
  "rules.table": "Rules of {part}",
  "rules.col.rule": "Rule",
  "rules.col.statement": "Statement",
  "rules.col.strength": "Strength",
  "rules.col.standing": "Standing",
  "rules.col.owner": "Owner",
  "rules.col.layer": "Layer",
  "rules.col.holds": "What holds it",
  "rules.chip.tool": "Tool {tool}",
  "rules.chip.tier": "Tier {rung}",
  "rules.chip.fix": "Fix available",
  "rules.none.tool": "no tool holds this rule",
  "rules.none.owner": "the rulebook names no owner",
  "rules.none.layer": "the structure does not place this rule's part",
  "rules.empty": "No rules match these filters.",
  "rules.no-rules": "no rules",
  "rules.handbook":
    "There is no rule to list yet; read the handbook to write the first.",
  "rules.loading": "Loading the rules",
  "rules.disconnected": "The explorer is offline. Reconnect and try again.",

  // The words of the standing view.
  "standing.heading": "Standing",
  "standing.intro":
    "How many rules sit in each standing, and the marks beside them.",
  "standing.chain": "The whole rulebook",
  "standing.group.label": "Group by",
  "standing.group.part": "Part",
  "standing.group.kind": "Kind",
  "standing.filter.part": "Part",
  "standing.filter.kind": "Kind",
  "standing.marks": "Marks",
  "standing.marks.none": "No rule carries a mark here.",
  "standing.bars": "Bars by {by}",
  "standing.nothing-left": "No rule matches these filters.",
  "standing.empty": "No rules to count",
  "standing.empty.hint": "This rulebook has no rules yet.",
  "standing.stale":
    "The release could not be read again; this is the last good copy, {age} old.",
  "standing.loading": "Loading the standings",
  "standing.error": "The standings could not be drawn.",

  // The words of the tools view.
  "tools.heading": "Tools",
  "tools.intro":
    "Each tool this rulebook configures, its entries and the rules that hold them.",
  "tools.counts.tools": { one: "{count} tool", other: "{count} tools" },
  "tools.counts.entries": { one: "{count} entry", other: "{count} entries" },
  "tools.counts.rules": { one: "{count} rule", other: "{count} rules" },
  "tools.tile.tools": "Tools",
  "tools.tile.entries": "Entries",
  "tools.tile.rules": "Rules",
  "tools.group.label": "Group by",
  "tools.group.tool": "Tool",
  "tools.group.kind": "Kind",
  "tools.filter.tool": "Tool",
  "tools.filter.kind": "Kind",
  "tools.filter.label": "Filter the tools",
  "tools.applied": "{shown} entries of {total}",
  "tools.list.caption": "The tools of this rulebook",
  "tools.entries.caption": "Entries of {group}",
  "tools.col.tool": "Tool",
  "tools.col.version": "Tested version",
  "tools.col.adapter": "Plugin version",
  "tools.col.entries": "Entries",
  "tools.col.rules": "Rules",
  "tools.col.standing": "Standing of its rules",
  "tools.col.entry": "Entry",
  "tools.col.kind": "Kind",
  "tools.col.value": "Value",
  "tools.col.rules-holding": "Held by",
  "tools.col.open": "Details",
  "tools.open": "Open {tool}",
  "tools.panel.title": "{tool}",
  "tools.fold.summary": "{rule}: {count} upstream entries",
  "tools.rung": "rung {rung}",
  "tools.rule-link": "Rule {rule}",
  "tools.empty": "No tools to show",
  "tools.empty.hint": "This rulebook binds no rule to a tool yet.",
  "tools.nothing-left": "No entry matches these filters.",
  "tools.stale":
    "The release could not be read again; this is the last good copy, {age} old.",
  "tools.loading": "Loading the tools",
  "tools.error": "The tools could not be drawn.",

  "here.heading": "Here",
  "here.question": "What does this project's last report say about its rules?",
  "here.counts": "Observations",
  "here.count": "{word}: {count}",
  "here.count.absent": "not in this report",
  "here.observation.edited-copy": "edited copy",
  "here.entries": "Entries",
  "here.entries.none":
    "The report names no entry that differs from the rulebook.",
  "here.rules": "Rules in section {section}",
  "here.rule.as-set": "as-set",
  "here.rule.excluded": "excluded",
  "here.rule.held": "held",
  "here.rule.not-held": "not held",
  "here.rule.not-observed": "not observed",
  "here.rule.from": "from layer {layer}, decision {decision}",
  "here.waivers": "Waivers",
  "here.waiver": "{slug} on {rule}, {age}, expires {expires}",
  "here.waiver.age": { one: "{count} day old", other: "{count} days old" },
  "here.source": "Report",
  "here.source.written": "Written {when}",
  "here.source.rulebook": "Rulebook {rulebook} {version}",
  "here.source.lock": "Lock {lock}",
  "here.source.local": "Read from a file on this machine; nothing was sent.",
  "here.open": "Open another report",
  "here.empty": "There is no report to show",
  "here.empty.hint":
    "no report; run report in a project and point here at the file (.gragas/report.json).",
  "here.empty.open": "Open a report file",
  "here.error": "This file is not a gragas report.",
} as const satisfies Readonly<Record<string, Entry>>;

export type PluralForms = Readonly<
  Partial<Record<Intl.LDMLPluralRule, string>>
> &
  Readonly<{ other: string }>;
export type Entry = string | PluralForms;
