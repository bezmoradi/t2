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

To lint, install the golangci-lint version `.github/workflows/lint.yml` pins and run it for each platform:

```sh
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
for os in linux darwin windows; do GOOS=$os CGO_ENABLED=0 golangci-lint run ./...; done
```

The pull request check does the same. macOS code that needs cgo isn't linted.

## No comments

No file git tracks may hold a comment or a lint suppression, except Markdown and the few lines `CLAUDE.md` lists. Check with:

```sh
scripts/check-comments.py
```

It needs Python 3.9 or later and git, prints `file:line` for each violation, and also fails on a file type it can't read. The `No comments` pull request check runs the same command. To run it before each commit too, turn on the repository's Git hook once per clone:

```sh
git config core.hooksPath .githooks
```

## Reusing a pull request's verdict

A merge to main doesn't run the Proctor suite again when the pull request's run already passed on the same files. On a push to main, the `Proctor reuse` job (`scripts/reuse-pr-verdict.sh`) reuses that run only when all of these hold:

- the pushed commit is the merge commit of exactly one merged pull request, from a branch of this repository, into main;
- that pull request's latest Proctor run succeeded, and so did its `Proctor verdict` job;
- its report, from the attempt in which the verdict job ran, is a passing authoritative run of that pull request;
- the report's attestation, which the `Proctor run` job signs, names `proctor.yml`, that pull request's `refs/pull/N/merge`, that run and attempt, and the tested commit;
- the tested commit, the test merge GitHub checked out, has the same file tree as the pushed commit.

Then the build and the suite are skipped, and main's `Proctor verdict` job passes and names the reused run. Otherwise the job prints why and the whole suite runs, also when the job itself fails. A pull request whose run made no attestation, such as one merged before this existed, always gets a full run.

The attestation is there because a report is only a file: a run of a replaced workflow could upload any report, but not one signed for this workflow and that commit.

## Release

Only the owner (`bezmoradi`) can release: `.github/workflows/release.yml` refuses a tag pushed by anyone else, one not on main, one that isn't the version `internal/version/version.go` sets, or one on a commit whose Proctor run on main (`.github/workflows/proctor.yml`) didn't pass its `Proctor verdict` job, in full or by [reusing the pull request's verdict](#reusing-a-pull-requests-verdict); it waits for that run when it hasn't finished yet.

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
