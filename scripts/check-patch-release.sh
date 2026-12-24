#!/usr/bin/env bash
set -euo pipefail

usage() {
	echo "usage: scripts/check-patch-release.sh OWNER/REPOSITORY TAG" >&2
	echo "  refuses TAG, a patch release, when a pull request merged since the first release of its series, vX.Y.0, is labelled breaking, or isn't labelled; needs gh, GH_TOKEN and the repository's tags" >&2
	echo "  TAG is vMAJOR.MINOR.PATCH or vMAJOR.MINOR.PATCH-PRERELEASE, and none of the three numbers has a leading zero" >&2
	exit 2
}

[ $# -eq 2 ] || usage
repository=$1
tag=$2
number='(0|[1-9][0-9]*)'
[[ $tag =~ ^v($number\.$number)\.$number(-[0-9A-Za-z.-]+)?$ ]] || usage
series=${BASH_REMATCH[1]}
patch=${BASH_REMATCH[4]}
if [ "$patch" -eq 0 ]; then
	echo "$tag starts the series $series, so it may hold breaking changes."
	exit 0
fi

first=v$series.0
if ! git rev-parse -q --verify "refs/tags/$first^{commit}" >/dev/null; then
	echo "::error::$tag is a patch release, but there is no tag $first to compare it with."
	exit 1
fi
if ! git merge-base --is-ancestor "$first^{commit}" "$tag^{commit}"; then
	echo "::error::$tag doesn't come after $first, so what changed between them is unknown. Tag a commit of main that holds $first."
	exit 1
fi

problems=0
refuse() {
	echo "::error title=Not a patch release::$*"
	problems=$((problems + 1))
}

merged=$(git rev-list --reverse --first-parent "$first^{commit}..$tag^{commit}")
for commit in $merged; do
	found=$(gh api "repos/$repository/commits/$commit/pulls" \
		--jq ".[] | select(.merge_commit_sha == \"$commit\") | [.number, .user.login, ([.labels[].name | select(. == \"breaking\" or . == \"not-breaking\")] | sort | join(\"+\"))] | join(\" \")")
	if [ -z "$found" ]; then
		refuse "${commit:0:12} ($(git log -1 --format=%s "$commit")) came from no pull request, so nobody said whether it breaks anything."
		continue
	fi
	read -r number author labels <<<"$found"
	case $labels in
	not-breaking) echo "#$number is labelled not-breaking." ;;
	breaking) refuse "#$number is labelled breaking." ;;
	'')
		if [ "$author" = 'dependabot[bot]' ]; then
			echo "#$number is Dependabot's, which counts as not-breaking."
		else
			refuse "#$number is labelled neither breaking nor not-breaking."
		fi
		;;
	*) refuse "#$number is labelled both breaking and not-breaking." ;;
	esac
done
if [ "$problems" -gt 0 ]; then
	echo "Correct a wrong or missing label and run this job again, or release v${series%.*}.$((${series#*.} + 1)).0 instead of $tag."
	exit 1
fi
echo "Every change since $first is not-breaking, so $tag can be a patch release."
