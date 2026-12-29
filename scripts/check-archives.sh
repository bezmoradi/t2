#!/bin/sh
set -eu
usage() {
	echo "usage: scripts/check-archives.sh VERSION DIST TARGET..." >&2
	echo "  checks the archives scripts/release.sh VERSION DIST TARGET... built; the TARGETs share one system, and hold this machine's unless they are a Mac's and this isn't one" >&2
	exit 2
}
[ $# -ge 3 ] || usage
version=$1
dist=$(cd "$2" && pwd)
cd "$(dirname -- "$0")/.."
shift 2
work=$(mktemp -d "${TMPDIR:-/tmp}/t2-archives.XXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

fail() {
	echo "::error::$*"
	exit 1
}

if command -v sha256sum >/dev/null 2>&1; then
	check_sums() { sha256sum --strict -c SHA256SUMS; }
else
	check_sums() { shasum -a 256 --strict -c SHA256SUMS; }
fi

check_linux_program() {
	case $2 in
	amd64) machine=x86-64 ;;
	arm64) machine=aarch64 ;;
	esac
	kind=$(file -b "$1")
	case $kind in
	"ELF 64-bit"*" $machine,"*"dynamically linked"*) ;;
	*) fail "$name/t2 is $kind, not a $machine program that can load the speech engine." ;;
	esac
	go version -m "$1" >"$work/build-info"
	grep -q 'CGO_ENABLED=0' "$work/build-info" || fail "$name/t2 wasn't built with CGO_ENABLED=0."
}

check_darwin_program() {
	case $2 in
	amd64) machine=x86_64 ;;
	arm64) machine=arm64 ;;
	esac
	go run ./scripts/repocheck macho "$1" >"$work/facts" || fail "$name/t2 isn't a whole Mac program."
	grep -qx "machine $machine" "$work/facts" || fail "$name/t2 isn't an $machine program."
	grep -q '^library .*/AudioToolbox\.framework/' "$work/facts" || fail "$name/t2 doesn't link AudioToolbox, so it was built without cgo."
	grep -qx 'macos 13\.0' "$work/facts" || fail "$name/t2 isn't built for macOS 13.0 and later."
}

notices=$dist/t2-$version-NOTICES.txt
expected="T2 $version, built from commit $(git rev-parse HEAD) with $(go env GOVERSION)"
[ "$(head -n 1 "$notices")" = "$expected" ] || fail "The notices start with \"$(head -n 1 "$notices")\", not \"$expected\", so the archives are from another commit or Go version."

this_machine=$(go env GOHOSTOS)/$(go env GOHOSTARCH)
ran=
for target in "$@"; do
	name=t2-$version-$(printf '%s' "$target" | tr / -)
	tar -xzf "$dist/$name.tar.gz" -C "$work"
	(cd "$work/$name" && check_sums) || fail "a file in $name.tar.gz differs from its SHA256SUMS."
	cmp "$work/$name/NOTICES.txt" "$notices" || fail "$name.tar.gz holds other notices than the ones beside it."
	program=$work/$name/t2
	[ -x "$program" ] || fail "$name/t2 isn't executable."
	case $target in
	linux/amd64 | linux/arm64) check_linux_program "$program" "${target#*/}" ;;
	darwin/amd64 | darwin/arm64) check_darwin_program "$program" "${target#*/}" ;;
	*) usage ;;
	esac
	if [ "$target" = "$this_machine" ]; then
		reported=$("$program" --version)
		[ "$reported" = "T2 (Talk to Text) v$version" ] || fail "The $target t2 reports $reported, not v$version."
		ran=1
	fi
	echo "$name.tar.gz holds a sound $target program."
done
case $this_machine:$* in
linux/*:darwin/*) echo "No Mac program can run on $this_machine: scripts/send-mac-archives.sh ran the one for its Mac before it sent them." ;;
*) [ -n "$ran" ] || fail "none of $* is for this machine, $this_machine, so no program was run." ;;
esac
