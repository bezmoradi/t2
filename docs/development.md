# Development

## Build from source

Building needs Go, and on macOS also Apple's Command Line Tools: t2 calls macOS audio and keyboard frameworks through cgo, which needs a C compiler. The Linux build needs no C compiler.

```sh
brew install go
xcode-select --install
```

On macOS without the Command Line Tools the build still succeeds, but t2 stops at startup with a message saying so.

Clone the repository and build, with the same command on macOS and Linux:

```sh
git clone git@github.com:bezmoradi/t2.git
cd t2
go build -o t2 ./cmd/t2/
./t2
```

To build a release locally into `dist`, from a clean checkout on macOS (the darwin builds need cgo; linux builds without it anywhere), run `scripts/release.sh <version>`, with the version `internal/version/version.go` sets, without its `v`. It writes the four archives, `install.sh` and `SHA256SUMS`.

## Release

Only the owner (`bezmoradi`) can release: `.github/workflows/release.yml` refuses a tag pushed by anyone else, one not on main, one that isn't the version `internal/version/version.go` sets, or one on a commit whose push to main didn't pass the Proctor suite (`.github/workflows/proctor.yml`); it waits for that run when it hasn't finished yet.

1. Set `VERSION` in `internal/version/version.go` to the new version, `vX.Y.Z`, and in the same pull request replace the old version in the Proctor suite: `grep -rn 'vOLD' proctor/` lists the lines (`specs/startup.yaml`, `specs/update-check.yaml` and the release sim `environments/sims/github.yaml`), and the suite fails until each says the new one. Merge that to main. Versions up to v1.3.1 read that line on main for their update check, so they announce the new version from the merge on, before its release exists.
2. Tag main and push the tag:

    ```sh
    git fetch origin && git tag -a vX.Y.Z -m "T2 X.Y.Z" origin/main && git push origin vX.Y.Z
    ```

3. Watch the release workflow, which builds, checks and signs the release and drafts it:

    ```sh
    gh run watch "$(gh run list --workflow release.yml --limit 1 --json databaseId --jq '.[0].databaseId')"
    ```

4. Check the draft: `gh release view vX.Y.Z` lists the four archives, the NOTICES file, `install.sh` and `SHA256SUMS`.
5. Publish it: `gh release edit vX.Y.Z --draft=false`, or on the releases page. From then on the one-command install installs it and older versions announce it.
