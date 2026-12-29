#!/bin/sh
cd "$(dirname -- "$0")/.." || exit 2
[ $# = 0 ] || {
	echo "usage: scripts/verify.sh" >&2
	exit 2
}
work=$(mktemp -d "${TMPDIR:-/tmp}/t2-verify.XXXXXX") || exit 2
trap 'rm -rf "$work"' EXIT
trap 'echo "verify: interrupted"; exit 1' HUP INT TERM
sh scripts/checkout-state.sh >"$work/before" || exit 2
changes=$(git status --porcelain) || exit 2
commit=$(git rev-parse HEAD) || exit 2
passed=0
failed=0
not_run=0
: >"$work/results" || exit 2

no_docker=
docker info >/dev/null 2>&1 || no_docker="Docker isn't running"
uncommitted=
[ -z "$changes" ] || uncommitted="the checkout has uncommitted changes, and this check reads commits"
no_proctor=
for program in proctor proctor-sim; do
	command -v "$program" >/dev/null || no_proctor="$program isn't on PATH"
done

record() {
	printf '%s\n' "$1" | tee -a "$work/results"
}

check() {
	name=$1 missing=$2 command=$3
	if [ -n "$missing" ]; then
		not_run=$((not_run + 1))
		record "NOT RUN  $name: $missing. Repeat: $command"
		return 1
	fi
	began=$(date +%s)
	if sh -c "$command" >"$work/output" 2>&1 </dev/null; then
		passed=$((passed + 1))
		record "PASS     $name ($(($(date +%s) - began))s)"
		return 0
	fi
	took=$(($(date +%s) - began))
	failed=$((failed + 1))
	cat "$work/output"
	record "FAIL     $name (${took}s). Repeat: $command"
	return 1
}

simulator_address() {
	if [ -n "${T2_PROCTOR_SIM_BIND:-}" ]; then
		echo "$T2_PROCTOR_SIM_BIND"
	elif [ "$(uname -s)" = Linux ]; then
		docker network inspect bridge --format '{{(index .IPAM.Config 0).Gateway}}'
	else
		echo 127.0.0.1
	fi
}

heading="verify: checking $commit"
[ -z "$changes" ] || heading="$heading, with uncommitted changes"
echo "$heading"

check "No test files or testdata" "" "sh scripts/lint.sh tests"
check "Files" "" "sh scripts/check-files.sh"
check "Spelling" "" "sh scripts/lint.sh spelling"
check "actionlint" "$no_docker" "sh scripts/lint.sh actionlint"
check "zizmor" "$no_docker" "sh scripts/lint.sh zizmor"
check "Shell" "$no_docker" "sh scripts/lint.sh shell"
check "Python" "$no_docker" "sh scripts/lint.sh python"
check "Markdown" "$no_docker" "sh scripts/lint.sh markdown"
check "Links" "$no_docker" "sh scripts/lint.sh links"
check "Secrets in the whole history" "" "sh scripts/lint.sh secrets"
check "No comments" "" "go run ./scripts/repocheck comments"
check "Required checks" "$no_docker" "sh scripts/lint.sh required"
check "Specification timing" "$no_docker" "sh scripts/lint.sh timing"
check "Go: modules" "" "sh scripts/check-go.sh modules"
check "Go: lint" "" "sh scripts/lint.sh go"
check "Build (ubuntu-24.04)" "" "sh scripts/check-build.sh"
check "Cross-builds" "" "sh scripts/check-go.sh cross"
check "Release archives" "$uncommitted" "sh scripts/check-rehearsal.sh"
check "Vulnerabilities" "" "sh scripts/check-go.sh vulnerabilities"
check "Proctor: validate" "$no_proctor" "PROCTOR_NO_UPDATE_CHECK=1 proctor validate"
no_suite=${no_docker:-$no_proctor}
bind=
[ -n "$no_suite" ] || bind=$(simulator_address) || no_suite="Docker names no address for its containers to reach this machine"
check "Proctor: run" "$no_suite" "T2_PROCTOR_SIM_BIND=${bind:-<address>} PROCTOR_NO_UPDATE_CHECK=1 proctor run --no-progress"

sh scripts/checkout-state.sh >"$work/after" || exit 2
check "The checkout is as it was" "" "diff '$work/before' '$work/after'"

echo
echo "$heading"
echo "verify: $passed passed, $failed failed, $not_run not run"
cat "$work/results"
echo "Only GitHub can run: the Claude review, Linked issue, Workflow guard, Breaking label, Proctor's authoritative build, approval, reuse, verify and verdict, and a release's attestations."
if [ "$failed" -gt 0 ] || [ "$not_run" -gt 0 ]; then
	echo "verify: not everything passed"
	exit 1
fi
echo "verify: everything passed"
