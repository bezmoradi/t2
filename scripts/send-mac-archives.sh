#!/usr/bin/env bash
set -euo pipefail

usage() {
	echo "usage: scripts/send-mac-archives.sh VERSION" >&2
	echo "  builds and checks main's darwin archives of VERSION on this Mac and puts them in a draft release, where the release workflow takes them from" >&2
	exit 2
}

[ $# -eq 1 ] || usage
version=$1
tag=v$version
fail() {
	echo "send-mac-archives: $*" >&2
	exit 1
}
[ "$(uname -s)" = Darwin ] || fail "the darwin programs build with cgo against macOS's frameworks, so this needs a Mac"
cd "$(dirname "$0")/.."

git fetch --quiet origin main
commit=$(git rev-parse FETCH_HEAD)
if [ -n "$(git ls-remote origin "refs/tags/$tag")" ]; then
	git fetch --quiet origin "refs/tags/$tag"
	commit=$(git rev-parse 'FETCH_HEAD^{commit}')
	echo "send-mac-archives: $tag exists, so this builds its commit"
fi

draft=$(gh release list --limit 100 --json tagName,isDraft --jq "[.[] | select(.tagName == \"$tag\") | .isDraft] | if length > 1 then \"several\" elif length == 0 then \"none\" else .[0] end")
[ "$draft" != several ] || fail "there are several releases for $tag; delete the drafts that aren't this one"
[ "$draft" != false ] || fail "$tag is already published"
if [ "$draft" = true ]; then
	finished=$(gh release view "$tag" --json assets --jq '[.assets[].name] | index("SHA256SUMS") != null')
	[ "$finished" = false ] || fail "the release workflow has finished the draft $tag, and new archives wouldn't match its checksums. Publish it, or delete the draft, send the archives and run the whole release run again"
fi

work=$(mktemp -d "${TMPDIR:-/tmp}/t2-mac-archives.XXXXXX")
trap 'git worktree remove --force "$work/tree" 2>/dev/null || true; rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM
git worktree add --quiet --detach "$work/tree" "$commit"
(
	cd "$work/tree"
	GOTOOLCHAIN=go$(sed -n 's/^go //p' go.mod)
	export GOTOOLCHAIN
	scripts/release.sh "$version" "$work/dist" darwin/amd64 darwin/arm64
	sh scripts/check-archives.sh "$version" "$work/dist" darwin/amd64 darwin/arm64
)

if [ "$draft" = none ]; then
	gh release create "$tag" --draft --target "$commit" --title "T2 $version (not ready: the release workflow hasn't finished it)" \
		--notes "Holds only the darwin archives, built from $commit. The release workflow adds the rest. Don't publish it yet."
fi
gh release upload "$tag" --clobber "$work/dist/t2-$version-darwin-amd64.tar.gz" "$work/dist/t2-$version-darwin-arm64.tar.gz" "$work/dist/t2-$version-NOTICES.txt"
echo "send-mac-archives: the draft $tag holds the darwin archives of $commit"
if [ -z "$(git ls-remote origin "refs/tags/$tag")" ]; then
	echo "Next: git tag -a $tag -m \"T2 $version\" $commit && git push origin $tag"
else
	echo "Next: run the failed jobs of $tag's release run again, or the whole run if you deleted a finished draft"
fi
