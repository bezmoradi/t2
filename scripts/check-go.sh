#!/bin/sh
cd "$(dirname -- "$0")/.." || exit 2
govulncheck=v1.11.0
measure=scripts/measure
failed=
export GOWORK=off GOFLAGS=-mod=readonly
work=$(mktemp -d "${TMPDIR:-/tmp}/t2-go.XXXXXX") || exit 2
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

try() {
	label=$1
	shift
	echo "check-go: $label"
	"$@" || failed="$failed
  $label"
}

changes_nothing() {
	suggested=$("$@") || return 1
	[ -z "$suggested" ] || {
		printf '%s\n' "$suggested"
		return 1
	}
}

lists_every_folder() {
	git ls-files -z --cached --others --exclude-standard -- '*.go' >"$work/tracked" || return 1
	for os in linux darwin; do
		GOOS=$os go list -f '{{slice .Dir (len .Module.Dir)}}' ./... || return 1
		GOOS=$os go -C "$measure" list -f "/$measure{{slice .Dir (len .Module.Dir)}}" ./... || return 1
	done >"$work/packages"
	sort -u "$work/packages" >"$work/listed"
	tr '\n\0' '?\n' <"$work/tracked" | sed 's|^|/|; s|/[^/]*$||' | sort -u >"$work/folders"
	[ -s "$work/folders" ] || return 1
	comm -23 "$work/folders" "$work/listed" >"$work/skipped"
	[ -s "$work/skipped" ] || return 0
	echo "these folders hold Go code that go list ./... skips, so no check reads it:"
	sed 's|^/||; s|^$|.|' "$work/skipped"
	return 1
}

finish() {
	[ -z "$failed" ] || {
		echo "check-go: these failed:$failed"
		exit 1
	}
}

case ${1:-} in
modules)
	try "go list ./... finds every folder with Go code" lists_every_folder
	try "gofmt -l . (gofmt -w . corrects it)" changes_nothing gofmt -l .
	for module in . "$measure"; do
		try "$module: go build ./..." go -C "$module" build ./...
		try "$module: go vet ./..." go -C "$module" vet ./...
		try "$module: go mod tidy -diff" go -C "$module" mod tidy -diff
		for os in linux darwin windows; do
			[ "$os" != windows ] || [ "$module" = . ] || continue
			try "$module: go fix -diff ./... for $os" changes_nothing env GOOS=$os CGO_ENABLED=0 go -C "$module" fix -diff ./...
		done
	done
	finish
	;;
cross)
	for module in . "$measure"; do
		for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do
			[ "${target%/*}" != windows ] || [ "$module" = . ] || continue
			try "$module: build for $target" env GOOS="${target%/*}" GOARCH="${target#*/}" CGO_ENABLED=0 go -C "$module" build ./...
			try "$module: vet for $target" env GOOS="${target%/*}" GOARCH="${target#*/}" CGO_ENABLED=0 go -C "$module" vet ./...
		done
	done
	finish
	;;
vulnerabilities)
	GOBIN="$work" go install "golang.org/x/vuln/cmd/govulncheck@$govulncheck" || exit 2
	for module in . "$measure"; do
		for os in linux darwin; do
			try "$module: govulncheck for $os" env GOOS=$os CGO_ENABLED=0 "$work/govulncheck" -C "$module" ./...
		done
	done
	finish
	;;
*)
	echo "usage: scripts/check-go.sh modules|cross|vulnerabilities" >&2
	exit 2
	;;
esac
