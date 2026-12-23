#!/usr/bin/env bash
set -euo pipefail

usage() {
	echo "usage: scripts/reuse-pr-verdict.sh WORKFLOW_FILE JOB_NAME" >&2
	echo "  decides whether main's push of GITHUB_SHA can reuse the passing JOB_NAME job of the WORKFLOW_FILE run of the pull request it merged, which tested the same file tree" >&2
	echo "  writes reuse=true and run_url, or reuse=false, to GITHUB_OUTPUT" >&2
	exit 2
}

[ $# -eq 2 ] || usage
workflow=$1
job=$2
: "${GITHUB_SHA:?}" "${GITHUB_REPOSITORY:?}" "${GITHUB_OUTPUT:?}" "${RUNNER_TEMP:?}"
work=$(mktemp -d "$RUNNER_TEMP/reuse-pr-verdict.XXXXXX")
trap 'rm -rf "$work"' EXIT

full_run() {
	echo "Running the whole suite: $1"
	echo "reuse=false" >>"$GITHUB_OUTPUT"
	exit 0
}

gh api -X GET "repos/$GITHUB_REPOSITORY/commits/$GITHUB_SHA/pulls" -f per_page=100 >"$work/pulls.json" ||
	full_run "couldn't list the pull requests of $GITHUB_SHA."
pr=$(jq -c --arg sha "$GITHUB_SHA" --arg repo "$GITHUB_REPOSITORY" '[.[]
	| select(.merged_at != null and .merge_commit_sha == $sha and .base.ref == "main"
		and .base.repo.full_name == $repo and .head.repo.full_name == $repo)]
	| if length == 1 then .[0] else empty end' "$work/pulls.json") ||
	full_run "couldn't read the pull requests of $GITHUB_SHA."
[ -n "$pr" ] || full_run "$GITHUB_SHA isn't the merge commit of exactly one pull request from a $GITHUB_REPOSITORY branch into main."
number=$(printf '%s' "$pr" | jq -er '.number | tostring | select(test("^[0-9]+$"))') ||
	full_run "couldn't read the number of the pull request $GITHUB_SHA merged."
head=$(printf '%s' "$pr" | jq -er '.head.sha | select(test("^[0-9a-f]{40}$"))') ||
	full_run "couldn't read the head of pull request $number."

gh api -X GET "repos/$GITHUB_REPOSITORY/actions/workflows/$workflow/runs" -f head_sha="$head" -f per_page=100 >"$work/runs.json" ||
	full_run "couldn't list the $workflow runs of pull request $number's head $head."
run=$(jq -c --arg sha "$head" --arg repo "$GITHUB_REPOSITORY" '[.workflow_runs[]
	| select(.head_sha == $sha and .head_repository.full_name == $repo and .event == "pull_request")]
	| max_by(.run_number) // empty' "$work/runs.json") ||
	full_run "couldn't read the $workflow runs of pull request $number's head $head."
[ -n "$run" ] || full_run "pull request $number's head $head has no $workflow run."
fields=$(printf '%s' "$run" | jq -er '[.id, .run_attempt, .html_url, .status, (.conclusion // "")]
	| select((.[0] | type == "number") and (.[1] | type == "number")) | map(tostring) | join(" ")') ||
	full_run "couldn't read the latest $workflow run of pull request $number's head $head."
read -r id latest url status conclusion <<<"$fields"
[ "$status" = completed ] && [ "$conclusion" = success ] ||
	full_run "pull request $number's latest $workflow run $url is '$status', concluded '${conclusion:-none}', not success."

gh api -X GET "repos/$GITHUB_REPOSITORY/actions/runs/$id/attempts/$latest/jobs" -f per_page=100 >"$work/jobs-$latest.json" ||
	full_run "couldn't list the jobs of attempt $latest of $url."
started=$(jq -er --arg name "$job" '[.jobs[] | select(.name == $name)]
	| if length == 1 and .[0].conclusion == "success" then .[0].started_at | strings else empty end' "$work/jobs-$latest.json") ||
	full_run "the $job job of attempt $latest of $url didn't succeed."
attempt=
for ((n = 1; n <= latest; n++)); do
	if [ "$n" -ne "$latest" ]; then
		gh api -X GET "repos/$GITHUB_REPOSITORY/actions/runs/$id/attempts/$n/jobs" -f per_page=100 >"$work/jobs-$n.json" ||
			full_run "couldn't list the jobs of attempt $n of $url."
	fi
	found=$(jq -r --arg name "$job" --arg started "$started" '[.jobs[] | select(.name == $name and .started_at == $started)] | length' "$work/jobs-$n.json") ||
		full_run "couldn't read the jobs of attempt $n of $url."
	if [ "$found" -ge 1 ]; then
		attempt=$n
		break
	fi
done
[ -n "$attempt" ] || full_run "couldn't find the attempt of $url in which its $job job ran."

mkdir "$work/report"
gh run download "$id" -R "$GITHUB_REPOSITORY" -n "proctor-report-$attempt" -D "$work/report" ||
	full_run "couldn't download proctor-report-$attempt of $url."
report="$work/report/report-$attempt.json"
[ -f "$report" ] && [ ! -L "$report" ] || full_run "proctor-report-$attempt of $url holds no report-$attempt.json."
tested=$(jq -r --arg repo "$GITHUB_REPOSITORY" --arg id "$id" --arg attempt "$attempt" --arg head "$head" '
	if .result == "passed" and .mode == "authoritative"
		and .trust.workflow_identity.repository == $repo
		and .trust.workflow_identity.run_id == $id
		and .trust.workflow_identity.run_attempt == $attempt
		and .provenance.repository == $repo
		and .provenance.pr_head == $head
		and .provenance.tested_commit == .trust.workflow_identity.sha
		and (.provenance.tested_commit | type == "string" and test("^[0-9a-f]{40}$"))
	then .provenance.tested_commit else empty end' "$report") ||
	full_run "the report of $url isn't JSON jq can read."
[ -n "$tested" ] || full_run "the report of $url isn't a passing authoritative run of pull request $number's head $head in attempt $attempt."

gh attestation verify "$report" --repo "$GITHUB_REPOSITORY" \
	--signer-workflow "$GITHUB_REPOSITORY/.github/workflows/$workflow" --format json >"$work/attestation.json" ||
	full_run "the report of attempt $attempt of $url has no attestation from .github/workflows/$workflow that verifies."
signed=$(jq -r --arg server "${GITHUB_SERVER_URL:-https://github.com}" --arg repo "$GITHUB_REPOSITORY" \
	--arg workflow ".github/workflows/$workflow" --arg tested "$tested" --arg number "$number" \
	--arg invocation "${GITHUB_SERVER_URL:-https://github.com}/$GITHUB_REPOSITORY/actions/runs/$id/attempts/$attempt" '
	[.[].verificationResult.signature.certificate
		| select(.sourceRepositoryURI == "\($server)/\($repo)"
			and .sourceRepositoryDigest == $tested
			and .buildSignerDigest == $tested
			and .buildSignerURI == "\($server)/\($repo)/\($workflow)@refs/pull/\($number)/merge"
			and .sourceRepositoryRef == "refs/pull/\($number)/merge"
			and .githubWorkflowTrigger == "pull_request"
			and .runInvocationURI == $invocation)]
	| length' "$work/attestation.json") ||
	full_run "couldn't read the attestation of the report of $url."
[ "$signed" -ge 1 ] ||
	full_run "no attestation of the report of $url was signed by $workflow at $tested, pull request $number's merge, in attempt $attempt."

tested_tree=$(gh api "repos/$GITHUB_REPOSITORY/git/commits/$tested" --jq '.tree.sha') ||
	full_run "couldn't read the tree of $tested, the commit $url tested."
pushed_tree=$(gh api "repos/$GITHUB_REPOSITORY/git/commits/$GITHUB_SHA" --jq '.tree.sha') ||
	full_run "couldn't read the tree of $GITHUB_SHA."
[ -n "$tested_tree" ] && [ "$tested_tree" = "$pushed_tree" ] ||
	full_run "$url tested $tested, tree $tested_tree, but $GITHUB_SHA has tree $pushed_tree."

echo "Reusing the passing $job of $url, attempt $attempt: it tested $tested, whose tree $tested_tree is $GITHUB_SHA's, merged from pull request $number, and its report's attestation was signed by $workflow at that commit."
{
	echo "reuse=true"
	echo "run_url=$url/attempts/$attempt"
} >>"$GITHUB_OUTPUT"
