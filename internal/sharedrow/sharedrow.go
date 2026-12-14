// Package sharedrow is the one place that spells what a shared row's owner
// exclusion matches in the lint file: the rule that holds the row, the text
// of its ban up to the owner, and the path of an owner's files. The
// generator that renders the exclusion and the count that leaves it out of
// the debt both call it, so the two cannot spell it differently
// (gate/shared.yaml).
package sharedrow

import "regexp"

// Rule is the rule of the shared registry: a row's ban, and the exclusion
// that lets its owner make the calls it bans.
const Rule = "arch.shared.8"

// Linter is the one linter that reports a banned call, and so the one an
// owner's exclusion names.
const Linter = "forbidigo"

// OwnerText is the start of a row's ban message, up to its owner: the text
// an owner's exclusion matches, and the start of the message every ban of
// the row gives. It names the row, so no other row's ban is spared.
func OwnerText(row string) string { return Rule + ": " + row + " belongs to " }

// OwnerPattern is OwnerText as the pattern an exclusion's text holds.
func OwnerPattern(row string) string { return regexp.QuoteMeta(OwnerText(row)) }

// PackageFiles is the exclusion path that matches the Go files of pkg and
// of no folder below it.
func PackageFiles(pkg string) string { return "(^|/)" + regexp.QuoteMeta(pkg) + `/[^/]+\.go$` }
