#!/bin/sh
cd "$(dirname -- "$0")/.." || exit 2
work=$(mktemp -d "${TMPDIR:-/tmp}/t2-build.XXXXXX") || exit 2
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

sh scripts/checkout-state.sh >"$work/before" || exit 2
go build -o "$work/t2" ./cmd/t2 || exit 1
wanted="T2 (Talk to Text) $(sed -n 's/^const VERSION = "\(v[^"]*\)"$/\1/p' internal/version/version.go)"
reported=$("$work/t2" --version) || {
	echo "check-build: t2 --version failed"
	exit 1
}
if [ "$reported" != "$wanted" ]; then
	echo "check-build: t2 --version says \"$reported\", but internal/version/version.go makes it \"$wanted\""
	exit 1
fi
sh scripts/checkout-state.sh >"$work/after" || exit 2
if ! diff "$work/before" "$work/after"; then
	echo "check-build: the build changed the checkout"
	exit 1
fi
echo "Built $reported, and the checkout is as it was."
