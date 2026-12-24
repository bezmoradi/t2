#!/usr/bin/env bash
set -euo pipefail

usage() {
	echo "usage: scripts/require-ci.sh OWNER/REPOSITORY COMMIT" >&2
	echo "  waits for the CI and Proctor runs of main's push of COMMIT, and fails unless both passed, Proctor's verdict job included; needs gh and GH_TOKEN" >&2
	exit 2
}

[ $# -eq 2 ] || usage
repository=$1
commit=$2
[[ $commit =~ ^[0-9a-f]{40}$ ]] || usage
until_it_starts=600
until_it_ends=5400

fail() {
	echo "::error::$*"
	exit 1
}

latest_run() {
	gh api -X GET "repos/$repository/actions/workflows/$1/runs" -f head_sha="$commit" -f event=push -f branch=main -f per_page=100 \
		--jq "[.workflow_runs[] | select(.head_sha == \"$commit\" and .event == \"push\" and .head_branch == \"main\" and .head_repository.full_name == \"$repository\")]
			| max_by(.run_number) // empty | [.id, .status, .conclusion // \"none\", .html_url] | @tsv"
}

require_passed_run() {
	local workflow=$1 name=$2 found id status conclusion url
	while :; do
		found=$(latest_run "$workflow")
		if [ -z "$found" ]; then
			[ "$SECONDS" -lt "$until_it_starts" ] || fail "$name never ran on main's push of $commit. Tag a commit whose push to main ran .github/workflows/$workflow and passed."
			echo "$name hasn't started on main's push of $commit; waiting."
			sleep 30
			continue
		fi
		IFS=$'\t' read -r id status conclusion url <<<"$found"
		[ "$status" != completed ] || break
		[ "$SECONDS" -lt "$until_it_ends" ] || fail "$name's run $url is still $status after $((SECONDS / 60)) minutes. Run this release again once it has passed."
		echo "$name's run $url is $status; waiting."
		sleep 60
	done
	[ "$conclusion" = success ] || fail "$name's run $url for $commit ended as $conclusion, not success, so this commit isn't released."
	echo "$name's run $url passed on $commit."
	passed_run=$id
}

require_passed_run ci.yml CI
require_passed_run proctor.yml Proctor
verdict=$(gh api -X GET "repos/$repository/actions/runs/$passed_run/jobs" -f filter=latest -f per_page=100 \
	--jq '[.jobs[] | select(.name == "verdict")] | if length == 1 then .[0].conclusion // "unfinished" else "missing" end')
[ "$verdict" = success ] || fail "The verdict job of Proctor's run $passed_run is $verdict, not success, so $commit isn't released."
echo "Proctor's verdict job passed on $commit."
