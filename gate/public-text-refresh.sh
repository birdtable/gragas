#!/bin/sh
# Refresh gate/public-text (patterns.json, check.mjs and the pin) from the birdtable/ci commit public-text.yml
# calls. Each fetch goes to a temp file beside its copy and gh's exit status is read; a copy is replaced only when
# both fetches succeeded and are not empty, and the pin is rewritten only after both copies are in place.
# Usage: public-text-refresh.sh <root>
set -eu
root=$1
dest=$root/gate/public-text
t1=
t2=
t3=
clean() { rm -f "$t1" "$t2" "$t3"; }
trap clean EXIT
sha=$(grep -o 'birdtable/ci/.github/workflows/public-text.yml@[0-9a-f]\{40\}' "$root/.github/workflows/public-text.yml" | head -n 1 | cut -d@ -f2) || sha=
[ -n "$sha" ] || { echo "public-text-patterns: public-text.yml calls no ci commit" >&2; exit 1; }
t1=$(mktemp "$dest/.fetch.XXXXXX")
t2=$(mktemp "$dest/.fetch.XXXXXX")
t3=$(mktemp "$dest/.fetch.XXXXXX")
n=1
for f in patterns.json check.mjs; do
  eval "t=\$t$n"
  if ! gh api "repos/birdtable/ci/contents/public-text/$f?ref=$sha" -H 'Accept: application/vnd.github.raw' > "$t"; then
    echo "public-text-patterns: fetching $f failed: the copies and the pin are unchanged" >&2
    exit 1
  fi
  [ -s "$t" ] || { echo "public-text-patterns: $f came back empty: the copies and the pin are unchanged" >&2; exit 1; }
  n=$((n + 1))
done
{
  echo "# The birdtable/ci commit public-text.yml calls, and the digest of each byte copy of its public-text/ files here."
  echo "# task public-text-patterns writes this file and the copies; nothing is edited by hand."
  echo "sha $sha"
  echo "patterns.json sha256:$(shasum -a 256 "$t1" | cut -d' ' -f1)"
  echo "check.mjs sha256:$(shasum -a 256 "$t2" | cut -d' ' -f1)"
} > "$t3"
mv "$t1" "$dest/patterns.json"
t1=
mv "$t2" "$dest/check.mjs"
t2=
mv "$t3" "$dest/pin"
t3=
