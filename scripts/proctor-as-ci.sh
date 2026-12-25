#!/bin/sh
set -eu
[ $# = 0 ] || {
	echo "usage: scripts/proctor-as-ci.sh" >&2
	echo "  runs the Proctor suite on the commit checked out, the way .github/workflows/proctor.yml does once the owner has approved it" >&2
	exit 2
}
cd "$(dirname -- "$0")/.."
[ -z "$(git status --porcelain)" ] || {
	echo "proctor-as-ci: the checkout has uncommitted changes, and the pipeline tests a commit; commit them first" >&2
	exit 1
}
workflow=.github/workflows/proctor.yml
setting() {
	value=$(sed -n "s/^  $1: \"\(.*\)\"\$/\1/p" "$workflow")
	[ -n "$value" ] || {
		echo "proctor-as-ci: $workflow doesn't set $1" >&2
		exit 1
	}
	printf '%s\n' "$value"
}
series=$(setting PROCTOR_SERIES)
instances=$(setting PROCTOR_INSTANCES)
installed=$(proctor version | head -1)
case " $installed " in
*[!0-9]"$series".*) ;;
*)
	echo "proctor-as-ci: the pipeline uses Proctor $series, and this machine has: $installed" >&2
	exit 1
	;;
esac
work=$(mktemp -d "${TMPDIR:-/tmp}/t2-as-ci.XXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM
work=$(cd "$work" && pwd -P)
program=$work/t2
scripts/build-for-proctor.sh "$program" "$(docker version --format '{{.Server.Arch}}')"
if command -v sha256sum >/dev/null 2>&1; then
	sum=$(sha256sum "$program")
else
	sum=$(shasum -a 256 "$program")
fi
if [ "$(uname -s)" = Linux ]; then
	bind=0.0.0.0
else
	bind=127.0.0.1
fi
commit=$(git rev-parse HEAD)
echo "proctor-as-ci: $commit against origin/main, $instances instances"
report=$(mktemp "${TMPDIR:-/tmp}/t2-proctor-report.XXXXXX")
echo "proctor-as-ci: the report is $report; proctor report show SCENARIO $report shows one scenario's steps"
PROCTOR_NO_UPDATE_CHECK=1 proctor run --authoritative --rehearse --base origin/main --approved-head "$commit" \
	--config proctor/proctor.yaml --no-progress --instances "$instances" \
	--environment-var "T2_PROCTOR_PROGRAM=$program" --environment-var "T2_PROCTOR_PROGRAM_SHA256=${sum%% *}" \
	--environment-var "T2_PROCTOR_SIM_BIND=$bind" --report "$report"
