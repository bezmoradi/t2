#!/bin/sh
set -eu
[ $# = 2 ] || {
	echo "usage: scripts/build-for-proctor.sh OUT ARCH" >&2
	echo "  builds t2 for the desk container of ARCH (amd64 or arm64) as OUT, with no setting of this machine's Go" >&2
	exit 2
}
out=$1
arch=$2
cd "$(dirname -- "$0")/.."
mkdir -p "$(dirname -- "$out")"
env -i PATH="$PATH" HOME="$HOME" GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOFLAGS=-mod=readonly \
	go build -trimpath -o "$out" ./cmd/t2
chmod 0755 "$out"
