#!/bin/sh
# The store measurement of ci-store (the Taskfile), run from the root by that target alone: never by a member of a tier.
set -e
[ -x /usr/bin/time ] || { echo "ci-store: /usr/bin/time is not on the runner, so the peak memory cannot be measured" >&2; exit 1; }
d="$(mktemp -d -p "${RUNNER_TEMP:-${TMPDIR:-/tmp}}")"
go build -o "$d/measure" ./internal/host/store/cmd/measure
echo "store-measure: load average $(cut -d' ' -f1-3 /proc/loadavg), $(nproc) cpus"
"$d/measure" gen "$d/rules" 20000
"$d/measure" copy "$d/rules.db" "$d/rules"
echo "store-measure: bench"
"$d/measure" bench "$d/rules" "$d/rules.db"
/usr/bin/time -v -o "$d/files.time" "$d/measure" files "$d/rules" internal/aaa/bbb/x.go > /dev/null
/usr/bin/time -v -o "$d/db.time" "$d/measure" db "$d/rules.db" internal/aaa/bbb/x.go > /dev/null
for form in files db; do
  echo "store-measure: $form $(grep -E 'Maximum resident set size' "$d/$form.time" | tr -s ' \t' ' ') (the bound is 65536 kbytes), $(grep -E 'Elapsed' "$d/$form.time" | sed 's/.*): //')"
done
