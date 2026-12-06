#!/usr/bin/env bash
# The check to run before every push (evidencebook#925, #1038): every job a
# pull request runs in CI, run here, plus the one check no pull request runs.
#
#   scripts/pre-push.sh [--plan]
#
# 1. scripts/ci-local.sh: every job of every workflow a pull request triggers,
#    from the workflow files, on HEAD merged into origin/main (each workflow's
#    own changes job picks its jobs from that merge, as on GitHub). It names
#    what it cannot run on this machine.
# 2. internal/deal's race pass (capsulectl/scripts/test.sh, queued over
#    PRE_PUSH_SHARDS processes, default the gate's CPU bound), run as
#    PRE_PUSH_DEAL_SHARDS shards one after another (default 4, evidencebook#1079:
#    the whole pass took 13 to 23 minutes on a loaded host, a shard of it well
#    under ten; the shards together run every test once): when the change
#    reaches that package (.github/scripts/race-packages.sh with
#    RACE_PACKAGES_LOCAL=1, evidencebook#973). Pull requests never run it; push
#    to main and the nightly do.
#
# The two run side by side (evidencebook#1198), a race shard on half the CPU
# bound while ci-local runs and on all of it after: ci-local's output streams as it runs, the race shards write to their
# own logs, and their sections print once ci-local ends, in the order above.
# ci-local spends most of its time waiting (its longest job, Goose, waits on
# cadence ticks): one after the other they took 811 s and 648 s. With a CPU
# bound of one they still run one after the other.
#
# --plan prints what it would run and runs nothing. PRE_PUSH_CHANGED=<file>
# reads the changed paths from that file instead of git (for the race
# decision; ci-local reads its own merge), and PRE_PUSH_CI_LOCAL=<command>
# runs that instead of scripts/ci-local.sh (the CI scripts tests use both).
# Each step reports its time; the script exits nonzero if any failed.
set -uo pipefail

# The deal v1 holder suites (Python and Rust) keep about 400 descriptors open, so
# macOS's default soft limit of 256 fails them with "unable to open database file"
# and "Too many open files" (evidencebook#1337, open for the real fix). Raise the
# soft limit for this run when it is lower and the hard limit allows it.
if [ "$(ulimit -n)" != unlimited ] && [ "$(ulimit -n)" -lt 1024 ]; then ulimit -n 1024 2>/dev/null || true; fi

root=$(git rev-parse --show-toplevel)
cd "$root" || exit 2
plan=0
for arg in "$@"; do
  case "$arg" in
    --plan) plan=1 ;;
    *) echo "usage: scripts/pre-push.sh [--plan]" >&2; exit 2 ;;
  esac
done

# ci-local tests committed HEAD, so a run over uncommitted changes would pass
# them untested (asg-local-check refuses a dirty tree too).
if [[ -z "${PRE_PUSH_CI_LOCAL:-}" && "$plan" == 0 && -n "$(git status --porcelain)" ]]; then
  echo "the checkout has uncommitted changes; this check tests HEAD, so commit them first" >&2
  exit 2
fi

changed=$(mktemp)
log=$(mktemp -d)
trap 'rm -rf "$changed" "$log"' EXIT
# Selection errors stop the script: a check that silently skipped a step would
# pass without running what the change needs.
if [[ -n "${PRE_PUSH_CHANGED:-}" ]]; then
  cp "$PRE_PUSH_CHANGED" "$changed" || exit 2
else
  base=$(git merge-base HEAD origin/main) || { echo "no merge base with origin/main; fetch it" >&2; exit 2; }
  git diff --no-renames --name-only "$base" HEAD > "$changed" || { echo "git diff failed" >&2; exit 2; }
fi
deal_shards=${PRE_PUSH_DEAL_SHARDS:-4}
if [[ ! "$deal_shards" =~ ^[1-9][0-9]*$ ]]; then
  echo "PRE_PUSH_DEAL_SHARDS must be a positive number, not $deal_shards" >&2
  exit 2
fi
race=$(RACE_PACKAGES_LOCAL=1 bash .github/scripts/race-packages.sh capsulectl < "$changed") || { echo "race-packages.sh capsulectl failed" >&2; exit 2; }
deal=0
grep -qx ./internal/deal <<<"$race" && deal=1

if ((plan)); then
  printf 'ci-local: %s\n' "${PRE_PUSH_CI_LOCAL:-scripts/ci-local.sh}"
  printf 'internal/deal race: %s\n' "$( ((deal)) && echo yes || echo no)"
  exit 0
fi

results=()
status=0
start_all=$SECONDS
result() { # name, exit status, seconds
  results+=("$(printf '%-24s %-4s %5ss' "$1" "$([[ $2 == 0 ]] && echo ok || echo FAIL)" "$3")")
  (($2 == 0)) || status=1
}

# One shard ($1, i/n) of internal/deal's race pass in $2 processes; the queue prints only failing batches in full, so a failed shard
# prints all of its output.
deal_race() {
  local shard=$1 n=$2 st=0 out
  out="$log/deal-race-${shard%/*}.log"
  (cd capsulectl && CAPSULE_TEST_PASS=race CAPSULE_TEST_SHARD=$shard CAPSULE_TEST_JOBS=$n CAPSULE_TEST_PKGS=./internal/deal \
    CAPSULE_TEST_RACE_TIMEOUT=60m bash scripts/test.sh > "$out" 2>&1) || st=1
  if ((st)); then cat "$out"; else grep -E '^== .* (over [0-9]+ processes|tests reported)' "$out" || true; fi
  return "$st"
}

# The CPU bound (the gate's, else half the CPUs). Side by side, a race shard
# that starts while ci-local runs takes half of it, and one that starts after
# ci-local ended takes all of it; ci-local keeps its job count (a job slot, not
# a CPU: its jobs mostly wait, evidencebook#1198). With a bound of one the two
# run one after the other. PRE_PUSH_SHARDS sets every shard's process count.
cpus=${ASG_GATE_CPUS:-$(($(getconf _NPROCESSORS_ONLN) / 2))}
((cpus >= 1)) || cpus=1
side_by_side=0
((deal && cpus >= 2)) && side_by_side=1

# The race shards, one after another: each shard's section goes to
# $log/race-<i>.out and its "name<TAB>status<TAB>seconds" line to
# $log/race.results. $log/ci-local.done marks ci-local's end.
race_chain() {
  local i start st n
  for ((i = 1; i <= deal_shards; i++)); do
    n=$cpus
    [[ -e "$log/ci-local.done" ]] || n=$((cpus / 2))
    n=${PRE_PUSH_SHARDS:-$n}
    ((n >= 1)) || n=1
    start=$SECONDS st=0
    deal_race "$i/$deal_shards" "$n" > "$log/race-$i.out" 2>&1 || st=$?
    printf '%s\t%s\t%s\n' "internal/deal race $i/$deal_shards" "$st" $((SECONDS - start)) >> "$log/race.results"
  done
}

# ci-local, and side by side the race chain, run in the background, each under
# job control in its own process group, and the script waits for them with
# `wait`, which a signal interrupts (a foreground command would hold the trap
# until it ended). A signal or an early exit then stops both groups (act's jobs,
# the queue's workers and the test binaries too) and reaps them before the logs
# go. ci-local's output still streams as it runs.
ci_pid="" race_pid=""
# shellcheck disable=SC2329 # runs from the EXIT trap
stop_jobs() {
  local pid
  for pid in $ci_pid $race_pid; do kill -TERM -- "-$pid" 2> /dev/null; done
  for pid in $ci_pid $race_pid; do wait "$pid" 2> /dev/null; done
  ci_pid="" race_pid=""
}
trap 'stop_jobs; rm -rf "$changed" "$log"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
set -m
if ((side_by_side)); then
  race_chain &
  race_pid=$!
fi

printf '\n== ci-local ==\n'
start=$SECONDS st=0
# shellcheck disable=SC2086 # PRE_PUSH_CI_LOCAL is a command line
${PRE_PUSH_CI_LOCAL:-bash scripts/ci-local.sh} < /dev/null &
ci_pid=$!
set +m
wait "$ci_pid" || st=$?
ci_pid=""
: > "$log/ci-local.done"
result ci-local "$st" $((SECONDS - start))

if ((deal)); then
  if ((!side_by_side)); then
    set -m
    race_chain &
    race_pid=$!
    set +m
  fi
  wait "$race_pid"
  race_pid=""
  for ((i = 1; i <= deal_shards; i++)); do
    printf '\n== internal/deal race %d/%d ==\n' "$i" "$deal_shards"
    cat "$log/race-$i.out" 2> /dev/null
  done
  # A shard with no line never finished: count it failed.
  for ((i = 1; i <= deal_shards; i++)); do
    line=$(grep -m1 "^internal/deal race $i/$deal_shards"$'\t' "$log/race.results" 2> /dev/null) ||
      line=$(printf 'internal/deal race %d/%d\t1\t0' "$i" "$deal_shards")
    IFS=$'\t' read -r name st secs <<< "$line"
    result "$name" "$st" "$secs"
  done
else
  results+=("$(printf '%-24s %s' "internal/deal race" 'skipped (the change does not reach it)')")
fi

printf '\n== summary ==\n'
printf '%s\n' "${results[@]}"
printf '%-24s %9ss\n' total $((SECONDS - start_all))
exit "$status"
