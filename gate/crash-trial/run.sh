#!/usr/bin/env bash
# A trial branch's own: a planted write path red twice with one seed, then each kill-nothing guard broken once.
set -u
d=gate/crash-trial
bad=0
run() { go test -count=1 -shuffle=on -timeout 25m -run "$1" ./internal/journeys >"$2" 2>&1; }

git apply "$d/write-path.patch" || exit 1
for n in 1 2; do
  started=$SECONDS
  : >/tmp/plant.mark
  if CRASH_SEED=4242 CRASH_POINTS=400 run '^TestACrashAtAnyBoundaryLeavesTheRootBeforeOrAfterThePlanPart[1-2]$' "/tmp/plant$n.log"; then
    echo "run $n: green, and it must be red"; bad=1
  fi
  grep -o -- '--- FAIL: [^ ]*' "/tmp/plant$n.log" | sort > "/tmp/plant$n.names"
  echo "run $n: $(wc -l < "/tmp/plant$n.names") red, $((SECONDS - started)) s"
  marks=$(($(wc -l </tmp/plant.mark)))
  echo "run $n: the plant was reached $marks times"
  if [ "$marks" -eq 0 ]; then bad=1; fi
  head -20 "/tmp/plant$n.names"
  grep -m 4 -A 4 -E 'seed 4242, point' "/tmp/plant$n.log"
done
if [ -s /tmp/plant1.names ] && diff /tmp/plant1.names /tmp/plant2.names; then echo "both runs are red at the same boundaries"; else bad=1; fi
git apply -R "$d/write-path.patch" || exit 1

# The three guard tests pass unbroken, each seen by name, so no name below matches nothing.
for t in TestTheCrashSettingsDrawOnlyWhenASeedOrACountIsSet TestTheCrashPartsTakeEveryPointOnce TestWithNoSettingNoCrashTestDraws; do
  if go test -v -count=1 -timeout 25m -run "^$t\$" ./internal/journeys >/tmp/unbroken.log 2>&1 && grep -q -- "^--- PASS: $t " /tmp/unbroken.log; then
    echo "unbroken: $t passes"
  else
    echo "unbroken: $t did not pass"; tail -30 /tmp/unbroken.log; bad=1
  fi
done

# A break counts only when its test ran and failed: a patch that does not compile is not a red guard.
guard() {
  git apply "$d/$1.patch" || exit 1
  if ! run "^$2\$" /tmp/guard.log && grep -q -- "^--- FAIL: $2 " /tmp/guard.log; then
    echo "break $1: $2 is red"; grep -m 3 -E '_test\.go:[0-9]+' /tmp/guard.log
  else
    echo "break $1: no --- FAIL of $2"; tail -30 /tmp/guard.log; bad=1
  fi
  git apply -R "$d/$1.patch" || exit 1
}
guard settings TestTheCrashSettingsDrawOnlyWhenASeedOrACountIsSet
guard parts TestTheCrashPartsTakeEveryPointOnce
guard fixed TestWithNoSettingNoCrashTestDraws
guard night-count TestWithNoSettingNoCrashTestDraws
guard roll-stop TestWithNoSettingNoCrashTestDraws
guard small-plan TestWithNoSettingNoCrashTestDraws
exit "$bad"
