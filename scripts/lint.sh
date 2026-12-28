#!/bin/sh
cd "$(dirname -- "$0")/.." || exit 2
root=$(pwd)

golangci_lint=v2.15.0
typos=1.52.0
gitleaks=8.30.1
actionlint=docker.io/rhysd/actionlint:1.7.12@sha256:b1934ee5f1c509618f2508e6eb47ee0d3520686341fec936f3b79331f9315667
zizmor=ghcr.io/zizmorcore/zizmor:1.33.1@sha256:ecd3ffe6158de1322e05a044ed43749bee12b1dccb7e1a7859bc6ac4b2a1c516
shellcheck=docker.io/koalaman/shellcheck:v0.12.0@sha256:58f379f5dc85dd049c9795f66706745f7cf9c8638f5149f4a5b87c0d42de4149
ruff=ghcr.io/astral-sh/ruff:0.17.7@sha256:4f73d03f5f22c169f1f2231c6e57f2122e2cd3d7079d2dcd373dd56ee8601e99
markdownlint=docker.io/davidanson/markdownlint-cli2:v0.24.2@sha256:c768e94d8bb161c449bde28f60656929ca1f02c3010a405f65c9cac71563a889
lychee=docker.io/lycheeverse/lychee:0.24.2@sha256:e2d19e57cf6ab037026f20b8e449a1f30d9d7f81eef4194763aab2eab20bd28d
yq=docker.io/mikefarah/yq:4.55.1@sha256:fa87b3ad7c976c0bed64906caf15d7038da29b47d70259a613aa7694de6dc71b

work=$(mktemp -d "${TMPDIR:-/tmp}/t2-lint.XXXXXX") || exit 2
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

die() {
	echo "lint: $*" >&2
	exit 2
}

list_files() {
	git ls-files -z --cached --others --exclude-standard -- "$@" >"$work/listed" || die "git can't list the files"
	[ -s "$work/listed" ] || die "git lists no file for: $*"
}

in_container() {
	docker run --rm --network none -v "$root:/src:ro" -w /src "$@"
}

on_listed_files() {
	xargs -0 docker run --rm --network none -v "$root:/src:ro" -w /src "$@" <"$work/listed"
}

sha256_of() {
	if command -v sha256sum >/dev/null; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}

download_program() {
	program=$1 url=$2 expected=$3
	curl -fsSL --retry 3 -o "$work/archive" "$url" || die "couldn't download $url"
	actual=$(sha256_of "$work/archive")
	[ "$actual" = "$expected" ] || die "$url has the SHA-256 $actual, not the pinned $expected"
	tar -xzf "$work/archive" -C "$work" || die "couldn't unpack $url"
	[ -x "$work/$program" ] || die "$url holds no program $program"
}

machine=$(uname -s)-$(uname -m)

no_tests() {
	list_files
	tr '\0' '\n' <"$work/listed" >"$work/names"
	if grep -E '(_test\.go$|(^|/)testdata/)' "$work/names"; then
		echo "lint: AGENTS.md allows no Go test file and no testdata folder"
		return 1
	fi
	echo "No test files or testdata."
}

spelling() {
	case $machine in
	Linux-x86_64) build=x86_64-unknown-linux-musl sum=6155d4114f9a0f5b8f6d4fda96266c9d5f6add71df80da7f684ee5e72eb14588 ;;
	Linux-aarch64) build=aarch64-unknown-linux-musl sum=63b7d4478d467a61fe47cdb3162f720c6797856e61a04f7e125d1cdc282488b8 ;;
	Darwin-x86_64) build=x86_64-apple-darwin sum=8de057f425909b02c0184892539755d70ecc3244c4b214ae9382cedd691127e0 ;;
	Darwin-arm64) build=aarch64-apple-darwin sum=90724dd2905cb1ce033343c71ed60e52fe898674f882803e3110cd228e09e1c5 ;;
	*) die "typos has no pinned download for $machine" ;;
	esac
	download_program typos "https://github.com/crate-ci/typos/releases/download/v$typos/typos-v$typos-$build.tar.gz" "$sum"
	list_files
	xargs -0 "$work/typos" --isolated --config .typos.toml <"$work/listed"
}

secrets() {
	case $machine in
	Linux-x86_64) build=linux_x64 sum=551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb ;;
	Linux-aarch64) build=linux_arm64 sum=e4a487ee7ccd7d3a7f7ec08657610aa3606637dab924210b3aee62570fb4b080 ;;
	Darwin-x86_64) build=darwin_x64 sum=dfe101a4db2255fc85120ac7f3d25e4342c3c20cf749f2c20a18081af1952709 ;;
	Darwin-arm64) build=darwin_arm64 sum=b40ab0ae55c505963e365f271a8d3846efbc170aa17f2607f13df610a9aeb6a5 ;;
	*) die "gitleaks has no pinned download for $machine" ;;
	esac
	repository=$(git rev-parse --absolute-git-dir) || die "git can't find this repository"
	shallow=$(git rev-parse --is-shallow-repository) || die "git can't read this repository"
	[ "$shallow" = false ] || die "this clone lacks part of the history, so its secrets can't be looked for; run git fetch --unshallow"
	download_program gitleaks "https://github.com/gitleaks/gitleaks/releases/download/v$gitleaks/gitleaks_${gitleaks}_$build.tar.gz" "$sum"
	history='--full-history --text -m --diff-filter=d HEAD'
	git log -p $history >/dev/null || die "git can't read the history"
	"$work/gitleaks" git --config .gitleaks.toml --log-opts="$history" --ignore-gitleaks-allow --gitleaks-ignore-path "$work/none" --redact --verbose --no-banner --no-color "$repository" >"$work/found" 2>&1
	code=$?
	cat "$work/found"
	[ "$code" = 0 ] || return "$code"
	grep -q ' [1-9][0-9]* commits scanned' "$work/found" || {
		echo "lint: gitleaks scanned no commit"
		return 1
	}
}

go_code() {
	export GOWORK=off GOFLAGS=-mod=readonly
	GOBIN="$work" go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$golangci_lint" || die "couldn't install golangci-lint $golangci_lint"
	failed=
	for module in . scripts/measure; do
		for os in linux darwin windows; do
			[ "$os" != windows ] || [ "$module" = . ] || continue
			echo "golangci-lint: $module, $os, without cgo"
			(cd "$module" && GOOS=$os CGO_ENABLED=0 "$work/golangci-lint" run --config "$root/.golangci.yml" ./...) || failed="$failed $module/$os"
		done
		if [ "$(uname -s)" = Darwin ]; then
			echo "golangci-lint: $module, darwin, with cgo"
			(cd "$module" && CGO_ENABLED=1 "$work/golangci-lint" run --config "$root/.golangci.yml" ./...) || failed="$failed $module/darwin-with-cgo"
		fi
	done
	[ -z "$failed" ] || {
		echo "lint: golangci-lint failed for:$failed"
		return 1
	}
}

required_checks() {
	list_files '.github/workflows/*.yml' '.github/workflows/*.yaml'
	tr '\0' '\n' <"$work/listed" >"$work/names"
	mkdir "$work/workflows" || exit 2
	while IFS= read -r workflow; do
		[ -f "$workflow" ] || continue
		in_container "$yq" -o=json 'explode(.)' "$workflow" >"$work/workflows/${workflow##*/}.json" </dev/null || die "yq can't read $workflow"
	done <"$work/names"
	python3 scripts/check-required.py "$work/workflows" .github/rulesets/main.json
}

spec_timing() {
	mkdir "$work/specs" || exit 2
	list_files 'proctor/specs/*.yaml'
	tr '\0' '\n' <"$work/listed" >"$work/names"
	while IFS= read -r spec; do
		in_container "$yq" -o=json 'explode(.)' "$spec" >"$work/specs/${spec##*/}.json" </dev/null || die "yq can't read $spec"
	done <"$work/names"
	python3 scripts/check-spec-timing.py "$work/specs"
}

case ${1:-} in
tests) no_tests ;;
spelling) spelling ;;
actionlint) in_container "$actionlint" -config-file /dev/null ;;
zizmor) docker run --rm -e GH_TOKEN -v "$root:/src:ro" -w /src "$zizmor" --config .github/zizmor.yml --strict-collection --collect all --no-progress --color never .github ;;
shell)
	list_files '*.sh' '.githooks/*' 'proctor/environments/desk/wedge/parecord'
	on_listed_files "$shellcheck" --norc -S warning
	;;
python)
	list_files '*.py' 'proctor/environments/desk/stuck/*' 'proctor/environments/desk/stuck-pactl/*'
	on_listed_files "$ruff" check --isolated --no-cache --ignore-noqa --select F
	;;
markdown)
	list_files '*.md'
	mkdir "$work/pages" || exit 2
	tar -cf "$work/pages.tar" --null -T "$work/listed" .markdownlint-cli2.yaml || die "couldn't copy the pages"
	tar -xf "$work/pages.tar" -C "$work/pages" || die "couldn't copy the pages"
	xargs -0 docker run --rm --network none -v "$work/pages:/src:ro" -w /src "$markdownlint" <"$work/listed"
	;;
links)
	list_files '*.md'
	tr '\0' '\n' <"$work/listed" | sed 's|^|/src/|' | tr '\n' '\0' >"$work/pages"
	xargs -0 docker run --rm --network none -v "$root:/src:ro" -w / "$lychee" --config /dev/null --offline --include-fragments --no-progress <"$work/pages"
	;;
secrets) secrets ;;
required) required_checks ;;
timing) spec_timing ;;
go) go_code ;;
*)
	echo "usage: scripts/lint.sh tests|spelling|actionlint|zizmor|shell|python|markdown|links|secrets|required|timing|go" >&2
	exit 2
	;;
esac
