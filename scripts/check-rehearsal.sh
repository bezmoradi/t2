#!/bin/sh
set -eu
cd "$(dirname -- "$0")/.."
work=$(mktemp -d "${TMPDIR:-/tmp}/t2-rehearsal.XXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM
version=$(sed -n 's/^const VERSION = "v\([^"]*\)"$/\1/p' internal/version/version.go)
case $(uname -s) in
Darwin) system=darwin ;;
*) system=linux ;;
esac
scripts/release.sh "$version" "$work/dist" "$system/amd64" "$system/arm64"
sh scripts/check-archives.sh "$version" "$work/dist" "$system/amd64" "$system/arm64"
