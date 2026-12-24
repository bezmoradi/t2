#!/bin/sh
cd "$(dirname -- "$0")/.." || exit 2
govulncheck=v1.9.0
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
	try "go build ./..." go build ./...
	try "go vet ./..." go vet ./...
	try "gofmt -l . (gofmt -w . corrects it)" changes_nothing gofmt -l .
	try "go mod tidy -diff (go mod tidy corrects it)" go mod tidy -diff
	for os in linux darwin windows; do
		try "go fix -diff ./... for $os (GOOS=$os CGO_ENABLED=0 go fix ./... corrects it)" changes_nothing env GOOS=$os CGO_ENABLED=0 go fix -diff ./...
	done
	finish
	;;
cross)
	for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do
		try "build for $target" env GOOS="${target%/*}" GOARCH="${target#*/}" CGO_ENABLED=0 go build ./...
		try "vet for $target" env GOOS="${target%/*}" GOARCH="${target#*/}" CGO_ENABLED=0 go vet ./...
	done
	finish
	;;
vulnerabilities)
	GOBIN="$work" go install "golang.org/x/vuln/cmd/govulncheck@$govulncheck" || exit 2
	for os in linux darwin; do
		try "govulncheck for $os" env GOOS=$os CGO_ENABLED=0 "$work/govulncheck" ./...
	done
	finish
	;;
*)
	echo "usage: scripts/check-go.sh modules|cross|vulnerabilities" >&2
	exit 2
	;;
esac
