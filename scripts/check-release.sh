#!/bin/sh
set -eu
[ $# = 2 ] || {
	echo "usage: scripts/check-release.sh VERSION DIST" >&2
	echo "  checks a whole release: the four archives, the notices, install.sh and SHA256SUMS in DIST" >&2
	exit 2
}
version=$1
dist=$(cd "$2" && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/t2-release.XXXXXX")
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

(cd "$dist" && check_sums) || fail "a file of the release differs from SHA256SUMS."
[ "$(wc -l <"$dist/SHA256SUMS")" -eq 6 ] || fail "SHA256SUMS doesn't list exactly six files."
install=$dist/install.sh
if grep -q '@[A-Z0-9_]*@' "$install" || ! sh -n "$install" || [ "$(grep -cxF "version='$version'" "$install")" != 1 ]; then
	fail "install.sh still holds a placeholder, doesn't parse, or doesn't carry version $version."
fi

for target in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do
	name=t2-$version-$target
	key=$(printf '%s' "$target" | tr - _)
	sum=$(awk -v name="$name.tar.gz" 'NF == 2 && $2 == name { print $1 }' "$dist/SHA256SUMS")
	if ! printf '%s\n' "$sum" | grep -Ex '[0-9a-f]{64}' >/dev/null || [ "$(grep -cxF "sha256_$key='$sum'" "$install")" != 1 ]; then
		fail "install.sh doesn't carry the SHA256SUMS checksum of $name.tar.gz."
	fi
	tar -xzf "$dist/$name.tar.gz" -C "$work" --no-same-owner
	(cd "$work/$name" && check_sums) || fail "a file in $name.tar.gz differs from its SHA256SUMS."
	[ -x "$work/$name/t2" ] || fail "$name/t2 isn't executable."
	cmp "$work/$name/NOTICES.txt" "$dist/t2-$version-NOTICES.txt" || fail "$name.tar.gz holds other notices than the release."
done
echo "The release of $version is whole: four archives, the notices, install.sh and SHA256SUMS agree."
