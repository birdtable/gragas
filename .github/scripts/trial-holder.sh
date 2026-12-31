#!/bin/bash
# A trial, on its own branch, never merged: the pty member beside the other two members of release-tests-members,
# set up as gate/ci-release.sh sets up Windows, with trial-holder.ps1 reading the pty member's output.
#   usage: .github/scripts/trial-holder.sh <task-exe>
set -u -o pipefail
task=$1

short="$USERPROFILE\\t"
mkdir -p "$short"
export TMP=$short TEMP=$short

vars=(SNAPSHOT=1 NAMES_NOT_ASKED=1 CALL_LIMIT=4m0s TEST_TIMEOUT=45m HATCH_TIMEOUT=52m)
"$task" --force gate-build "${vars[@]}" || { echo "trial: gate-build failed, no round is run"; exit 1; }
"$task" --force landing-warm "${vars[@]}" || { echo "trial: warm failed, no round is run"; exit 1; }

load_log="$RUNNER_TEMP/load.log"
"$task" --force --output=prefixed --concurrency 2 --parallel trial-test-apart gate-tests "${vars[@]}" > "$load_log" 2>&1 &
load=$!

red=()
for round in 1 2 3 4 5 6 7 8 9 10; do
  # No round starts so late that the job's own limit would cut it.
  [ "$SECONDS" -lt 3300 ] || { echo "trial: no time for round $round"; break; }
  if kill -0 "$load" 2>/dev/null; then beside="beside the other members"; else beside="alone"; fi
  echo "round $round: $(date -u +%H:%M:%S) starts, $beside"
  log="$RUNNER_TEMP/round-$round.log"
  "$task" --force pty "${vars[@]}" 2>&1 | pwsh -NoProfile -File .github/scripts/trial-holder.ps1 | tee "$log"
  code=${PIPESTATUS[0]}
  echo "round $round: $(date -u +%H:%M:%S) ended with $code"
  [ "$code" -eq 0 ] || red+=("$round")
  if [ "$round" -eq 1 ]; then
    # The control: round 1 ran the journeys, and none ended on the trial's own account.
    if ! grep -q 'TestThePtyJourneysHoldAtNarrowWidths' "$log" ||
      grep -q -e 'could not start the pty journey' -e 'another account owns the folder' "$log"; then
      echo "trial: the control of round 1 is not met: the trial is at fault, no other round is run"
      taskkill //T //F //PID "$(cat "/proc/$load/winpid")" > /dev/null 2>&1
      exit 1
    fi
  fi
done

wait "$load"
echo "trial: the other members ended with $?; the end of their output:"
tail -n 60 "$load_log"
echo "trial: refusals seen:"
grep -h 'watcher: .* refusal over' "$RUNNER_TEMP"/round-*.log || echo "trial: none"
[ "${#red[@]}" -eq 0 ] || { echo "trial: red rounds: ${red[*]}"; exit 1; }
echo "trial: every round run was green"
