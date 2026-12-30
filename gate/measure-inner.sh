#!/usr/bin/env bash
# Three whole checks of a new TypeScript project: the first, one with nothing changed and one with a single file
# changed, each with a table of where its time went. It runs in a checkout of birdtable/rulebook, on a GitHub-hosted
# runner alone.
set -euo pipefail
. .github/ci/gragas-tries-lib.sh
guard measure-inner.sh
. .github/ci/gragas-project.sh

work=$(mktemp -d "${RUNNER_TEMP:?}/measure.XXXXXX")
root=$PWD
: >"$work/steps"
: >"$work/got"
build_gragas "$1"
source=$work/build/source
rulebook_source
engine=v$(jq -er .min_engine "$work/rulebook/rulebook.json")
times=$work/times.tsv
stamped "$work/stamped/gragas" "-X github.com/birdtable/gragas/internal/tally.path=$times"
gragas=$work/stamped/gragas
fetch_tools
set_up "$work/speed" ts all
nproc

# The rows add up to the check by construction: each moment of it goes to the timed step that started last among
# those running then, and to "no timed step" where none is. A check that did not end 0 or 1, or a row every check
# has that holds no line, ends the run red.
cat >"$work/table.py" <<'PY'
import sys

path, name, began, ended, code = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4]), int(sys.argv[5])
needed = ["project", "release", "git", "compile", "call", "tool"]
steps = []
for line in open(path, encoding="utf-8", errors="replace"):
    pid, start, took, kind, what = line.rstrip("\n").split("\t", 4)
    what = what.split(" peak=")[0]
    words = what.split()
    if kind == "compile":
        what = words[0]
    elif kind == "call":
        what = " ".join(words[:2])
    elif kind == "tool":
        what = words[0]
    a, b = max(int(start), began), min(int(start) + int(took), ended)
    if b >= a:
        steps.append((a, b, kind, what))

rows, parts = {}, {}
cuts = sorted({began, ended} | {s[0] for s in steps} | {s[1] for s in steps})
for a, b in zip(cuts, cuts[1:]):
    on = [s for s in steps if s[0] <= a and s[1] >= b]
    top = max(on, key=lambda s: (s[0], -s[1])) if on else (0, 0, "no timed step", "")
    rows[top[2]] = rows.get(top[2], 0) + b - a
    parts[(top[2], top[3])] = parts.get((top[2], top[3]), 0) + b - a

count = {}
for s in steps:
    count[s[2]] = count.get(s[2], 0) + 1
out = [f"## {name}: {(ended - began) / 1000:.0f} ms, ended {code}", "", "| row | ms | steps |", "|---|---|---|"]
for kind, us in sorted(rows.items(), key=lambda r: -r[1]):
    out.append(f"| {kind} | {us / 1000:.0f} | {count.get(kind, 0)} |")
out.append(f"| **sum of the rows** | {sum(rows.values()) / 1000:.0f} | |")
out += ["", "| row | what | ms |", "|---|---|---|"]
for (kind, what), us in sorted(parts.items(), key=lambda r: -r[1])[:30]:
    out.append(f"| {kind} | {what} | {us / 1000:.0f} |")
print("\n".join(out) + "\n")

bad = [f"{name}: the row {k} has no time" for k in needed if k not in count]
if code not in (0, 1):
    bad.append(f"{name}: the check ended {code}")
if abs(sum(rows.values()) - (ended - began)) > 1_000_000:
    bad.append(f"{name}: the rows are more than a second off the whole")
for b in bad:
    print("::error::" + b, file=sys.stderr)
sys.exit(1 if bad else 0)
PY

red=0
measure() {
	local began ended code=0
	: >"$times"
	began=$(date +%s%6N)
	gg "$work/speed" check >"$work/$1.out" 2>&1 || code=$?
	ended=$(date +%s%6N)
	echo "--- $1: the check's last lines"
	tail -n 25 "$work/$1.out"
	python3 -I "$work/table.py" "$times" "$1" "$began" "$ended" "$code" >"$work/$1.md" || red=1
	cat "$work/$1.md"
	cat "$work/$1.md" >>"${GITHUB_STEP_SUMMARY:?}"
}
measure first
measure unchanged
printf 'export const answer = 43;\n' >"$work/speed/src/answer.ts"
git -C "$work/speed" add src/answer.ts
measure one-file-changed
exit "$red"
