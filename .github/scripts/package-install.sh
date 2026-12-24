#!/usr/bin/env bash
# Installs one release of a public rulebook with npm and with pnpm, from each kind of source, and
# holds every installed file to the release: the sum of the installed tree is compared with the
# fingerprint the release's tag states, and each file dropped, added or rewritten is named.
# The sum is taken twice: at the place the package manager installed it, and over a plain copy.
# Environment: SUM, the built treesum program; PNPM, the exact pnpm version; RUNNER_TEMP and
# GITHUB_STEP_SUMMARY, the runner's.
set -euo pipefail
umask 022

book=https://github.com/birdtable/rulebook.git
tag=v3.0.0
name=gragas-rules
work="$RUNNER_TEMP/package-install"
mkdir "$work"
cd "$work"

git clone -q --depth 1 --branch "$tag" "$book" release
want=$(git -C release for-each-ref --format='%(contents)' "refs/tags/$tag" | sed -n 's/^fingerprint: //p')
"$SUM" release > release.sum
have=$(head -n 1 release.sum)
echo "the tag states $want, and its checkout sums to $have"
[ -n "$want" ] && [ "$want" = "$have" ] || { echo "the release is not what its tag states"; exit 1; }
tail -n +2 release.sum > release.list
git clone -q --bare --depth 1 --branch "$tag" "$book" bare.git

npm install --silent --prefix "$work/tool" "pnpm@$PNPM"
pnpm="$work/tool/node_modules/.bin/pnpm"
echo "node $(node --version), npm $(npm --version), pnpm $("$pnpm" --version)"

say() { echo "$1"; echo "$1" >> "$GITHUB_STEP_SUMMARY"; }
say "| manager | source | step | the place | files | with a second name | sum at the place | sum of a copy | lines that differ |"
say "|---|---|---|---|---|---|---|---|---|"
red=0

# The lines of two listings that differ: "<" is the release's own, ">" the installed one's.
differing() { diff "$work/release.list" "$1" | grep '^[<>]' || true; }

# judge <manager> <source> <step> <project>: one row.
judge() {
  local place="$4/node_modules/$name" kind=folder files linked at copied lines n
  if [ ! -d "$place" ]; then
    say "| $1 | $2 | $3 | nothing installed | | | | | |"; red=1; return
  fi
  if [ -L "$place" ]; then kind="link to $(readlink "$place")"; fi
  files=$(find -L "$place" -type f | wc -l | tr -d ' ')
  linked=$(find -L "$place" -type f -links +1 | wc -l | tr -d ' ')
  if "$SUM" "$place" > "$4/place.sum" 2> "$4/place.err"; then
    at=other; if [ "$(head -n 1 "$4/place.sum")" = "$want" ]; then at=same; fi
  else
    at="refused: $(head -n 1 "$4/place.err" | cut -c1-200)"
  fi
  # The copy leaves out a node_modules and a .git at the package's root, and nothing else. Each file is
  # copied by its bytes: pnpm gives two files of the same bytes one inode, and tar would keep that link.
  mkdir "$4/copy"
  tar -C "$place/" --hard-dereference --exclude=./node_modules --exclude=./.git -cf - . | tar -C "$4/copy" -xf -
  if ! "$SUM" "$4/copy" > "$4/copy.sum"; then
    say "| $1 | $2 | $3 | $kind | $files | $linked | $at | the copy has no sum | |"; red=1; return
  fi
  copied=other; if [ "$(head -n 1 "$4/copy.sum")" = "$want" ]; then copied=same; else red=1; fi
  tail -n +2 "$4/copy.sum" > "$4/copy.list"
  lines=$(differing "$4/copy.list")
  n=$(printf '%s' "$lines" | grep -c . || true)
  say "| $1 | $2 | $3 | $kind | $files | $linked | $at | $copied | $n |"
  if [ "$n" -ne 0 ]; then printf '%s\n' "$lines" | head -n 200; fi
  find -L "$place" -maxdepth 1 \( -name node_modules -o -name .git \) -print
  find -L "$place" -type f -printf '%m\n' | sort | uniq -c
}

try() { # try <manager> <short name> <source>
  local first="$work/$1-$2" again="$work/$1-$2-again" ok=1
  mkdir "$first" "$again"
  printf '{"name":"project","version":"0.0.0","private":true}\n' > "$first/package.json"
  echo "== $1 $3"
  if [ "$1" = npm ]; then
    (cd "$first" && npm install --no-audit --no-fund --save-dev "$3") || ok=0
  else
    (cd "$first" && "$pnpm" add --save-dev "$3") || ok=0
  fi
  if [ "$ok" -eq 0 ]; then say "| $1 | $2 | install | the install failed | | | | | |"; red=1; return; fi
  cat "$first/package.json"; echo
  judge "$1" "$2" install "$first"
  # The same from the lock file alone, as a CI job installs it.
  cp "$first/package.json" "$again/"
  if [ "$1" = npm ]; then
    grep -A 8 "node_modules/$name" "$first/package-lock.json" || true
    cp "$first/package-lock.json" "$again/"
    (cd "$again" && npm ci --no-audit --no-fund) || ok=0
  else
    cat "$first/pnpm-lock.yaml"
    cp "$first/pnpm-lock.yaml" "$again/"
    (cd "$again" && "$pnpm" install --frozen-lockfile) || ok=0
  fi
  if [ "$ok" -eq 0 ]; then say "| $1 | $2 | from the lock | the install failed | | | | | |"; red=1; return; fi
  judge "$1" "$2" "from the lock" "$again"
}

for manager in npm pnpm; do
  try "$manager" github "github:birdtable/rulebook#$tag"
  try "$manager" https "git+$book#$tag"
  try "$manager" repository "git+file://$work/bare.git#$tag"
done

# The comparison sees a change: one file rewritten, one dropped and one added are three findings.
cp -R release changed
printf 'x' >> changed/package.json
rm changed/tags.jsonl
printf 'x' > changed/added.txt
"$SUM" changed > changed.sum
tail -n +2 changed.sum > changed.list
seen=$(differing "$work/changed.list")
printf '%s\n' "$seen"
for f in package.json tags.jsonl added.txt; do
  grep -qF "$f" <<<"$seen" || { echo "a change of $f is not seen, so the rows above prove nothing"; red=1; }
done
[ "$(head -n 1 changed.sum)" != "$want" ] || { echo "a changed tree has the release's sum"; red=1; }
exit "$red"
