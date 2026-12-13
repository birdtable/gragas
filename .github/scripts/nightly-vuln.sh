#!/usr/bin/env bash
# The nightly's vulnerability scan, read for a tag: the newest completed run of the nightly workflow on main
# that a schedule or a dispatch started, its head_sha as the commit the scan read, and the conclusion of its
# job "nightly / deps": go-nightly's deps job, which runs govulncheck, called by long-runs.yml's job nightly. It is
# the whole of the read, so that an artifact the nightly publishes in its place changes this script and no other.
# It reads through gh api alone and prints its verdict to the step summary.
#
# Environment: GH_TOKEN (read by gh), REPO (owner/name), SHA (the tag's commit), NIGHTLY (the workflow's file
# name), GITHUB_STEP_SUMMARY, and NOW, the epoch seconds the age is taken against (the clock when unset).
# Red, and exit status 1, on any doubt: the tag fails closed.
set -euo pipefail
: "${REPO:?}" "${SHA:?}" "${NIGHTLY:?}" "${GITHUB_STEP_SUMMARY:?}"
now=${NOW:-$(date -u +%s)}
fail() { echo "::error::$1"; echo "- red: $1" >> "$GITHUB_STEP_SUMMARY"; exit 1; }
# The newest completed run of the nightly on main that a schedule or a dispatch started, never a
# pull request's run: one query each, and the newer by created_at (an ISO time sorts as text).
cands=
for ev in schedule workflow_dispatch; do
  one=$(gh api "repos/$REPO/actions/workflows/$NIGHTLY/runs?event=$ev&branch=main&status=completed&per_page=1" --jq '.workflow_runs[] | "\(.id) \(.created_at) \(.event)"')
  [ -z "$one" ] || cands="$cands$one"$'\n'
done
last=$(printf '%s' "$cands" | sort -k2 | tail -n 1)
[ -n "$last" ] || fail "no scheduled or dispatched run of $NIGHTLY on main has completed, so no vuln was read"
id=${last%% *}
rest=${last#* }
at=${rest%% *}
ev=${rest#* }
began=$(jq -n -r --arg at "$at" '$at | fromdateiso8601')
age=$((now - began))
[ "$age" -le 172800 ] || fail "the last run of $NIGHTLY on main, run $id, event $ev, began $at, more than two days ago"
# The scan read main's graph at the run's own commit: hold that graph to the tag's, by blob.
night=$(gh api "repos/$REPO/actions/runs/$id" --jq .head_sha)
# A dispatch may name another commit in its sha input, which its jobs then read, while the run's
# head_sha stays the branch's head. Its title (the nightly's run-name) names the commit read:
# a dispatch counts only when that is head_sha. A scheduled run has no such input.
if [ "$ev" = workflow_dispatch ]; then
  title=$(gh api "repos/$REPO/actions/runs/$id" --jq .display_title)
  [ "$title" = "long runs at $night" ] || fail "run $id of $NIGHTLY, event $ev, read another commit than its head $night ($title), so its vuln job says nothing of the tag's graph"
fi
# blob PATH REF: the file's blob sha, or absent when the API answers 404; any other error is
# red, so two errors never compare equal. Each is assigned on its own line, so set -e ends
# the step on a red one.
blob() {
  local out
  if out=$(gh api "repos/$REPO/contents/$1?ref=$2" --jq .sha 2>&1); then echo "$out"; return; fi
  case "$out" in
    *"HTTP 404"*) echo absent ;;
    *) fail "reading $1 at $2: $out" >&2 ;;
  esac
}
for f in go.mod go.sum tools/go.mod tools/go.sum; do
  a=$(blob "$f" "$night")
  b=$(blob "$f" "$SHA")
  [ "$a" = "$b" ] || fail "$f at the nightly's commit $night is not the tag's: run $id read another module graph, so the tag fails closed"
done
# A night's run holds a job for each part, leg and fuzz target, more than a page: the jobs are paged through.
vuln=$(gh api "repos/$REPO/actions/runs/$id/jobs?filter=latest&per_page=100" --jq '.jobs[] | select(.name == "nightly / deps") | .conclusion' --paginate | paste -sd, -)
case "$vuln" in
  success) echo "- vuln: passed in run $id of $NIGHTLY, $at, at $night, whose go.mod and go.sum, the root's and tools/'s, are the tag's" >> "$GITHUB_STEP_SUMMARY" ;;
  '') fail "run $id (event $ev) of $NIGHTLY has no job named nightly / deps, so the tag fails closed" ;;
  *) fail "the nightly / deps job of run $id (event $ev) ended $vuln" ;;
esac
