#!/bin/sh
set -eu
[ $# = 2 ] || {
	echo "usage: scripts/build-for-proctor.sh OUT ARCH" >&2
	echo "  builds t2 for the desk container of ARCH (amd64 or arm64) as OUT, honoring GOFLAGS" >&2
	exit 2
}
out=$1
arch=$2
cd "$(dirname -- "$0")/.."
mkdir -p "$(dirname -- "$out")"
flags="${GOFLAGS:-} -mod=readonly"
case " $flags " in
*" -race "*)
	go_version=$(awk '$1 == "go" { print $2; exit }' go.mod)
	out_dir=$(cd "$(dirname -- "$out")" && pwd -P)
	docker run --rm --platform "linux/$arch" --user "$(id -u):$(id -g)" \
		-e HOME=/tmp -e GOPATH=/tmp/go -e GOCACHE=/tmp/go-build \
		-e GOOS=linux -e "GOARCH=$arch" -e CGO_ENABLED=1 -e "GOFLAGS=$flags" \
		-v "$PWD:/src:ro" -v "$out_dir:/out" -w /src "golang:$go_version-bookworm" \
		go build -buildvcs=false -trimpath -o "/out/$(basename -- "$out")" ./cmd/t2
	;;
*)
	env -i PATH="$PATH" HOME="$HOME" GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOFLAGS="$flags" \
		go build -trimpath -o "$out" ./cmd/t2
	;;
esac
chmod 0755 "$out"
