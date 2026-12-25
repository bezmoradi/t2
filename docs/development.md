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

## Every check on your machine

```sh
sh scripts/verify.sh
```

It runs every check a machine can run without GitHub, with the scripts the pipeline calls. It goes on after a failure, and ends with one line for each check: `PASS`, `FAIL` with the command to repeat it, or `NOT RUN` with the reason. It exits 0 only when every check ran and passed.

- It needs Go, Git, `curl` and Python 3.9 or later, a running Docker for the linters and the Proctor suite, and Proctor's programs on `PATH` for that suite ([.claude/rules/proctor.md](../.claude/rules/proctor.md)).
- `Release archives` reads commits, so it is NOT RUN while the checkout has uncommitted changes. It builds the two archives of the system you are on.
- The Python check can't run on a Linux whose memory pages are 16 KB, such as a Raspberry Pi 5: its image fails there with `Unsupported system page size`.

`sh scripts/lint.sh NAME` runs one linter, and `sh scripts/check-go.sh modules`, `cross` or `vulnerabilities` one group of Go checks. Run either without a name to see the names.

## The pipeline

`.github/workflows/ci.yml` runs on every pull request, on every push to main, every Monday and by hand. Its jobs call the same scripts:

| Job | What it checks |
| --- | --- |
| `Static checks` | Files, spelling, workflows, scripts, documents, links, secrets in the whole history, comments, and that every check is required. A step for each, which runs even when an earlier one failed |
| `Go` | Build, `go vet`, `gofmt`, `go mod tidy`, `go fix`, and golangci-lint for linux, darwin and windows |
| `Build (ubuntu-24.04)` | t2 builds, starts, says the version `internal/version/version.go` sets, and leaves the checkout as it was |
| `Cross-builds` | Build and `go vet` for linux and darwin on amd64 and arm64, and for windows on amd64, without cgo |
| `Release archives` | The two linux archives, built and checked as a release does |
| `Vulnerabilities` | govulncheck for linux and darwin |

Every check a pull request reports is required by `.github/rulesets/main.json`, so it can't merge while one fails. After changing that file, apply it right before the merge, once every other check passed, since a required check that nothing reports blocks every pull request:

```sh
gh api -X PUT repos/bezmoradi/t2/rulesets/27724285 --input .github/rulesets/main.json
```

Each job keeps a cache of its own, which only main saves.

A pull request that changes the files that define its own checks needs the label `review-override`, which only the owner adds, after the last push. `Workflow guard` asks for it.

### macOS

No check on a pull request uses a Mac, so the macOS code that needs cgo is neither compiled nor linted there. The Git hook below does both before each push from a Mac. Say in the pull request whether it passed, or that nobody ran it.

## Claude review

Claude reviews a pull request only when the owner asks, with a new comment on it that starts with `@claude review`. The rest of the comment is context for the reviewer, for example:

```text
@claude review This changes how a hold ends. Look hardest at what happens to a recording when t2 quits.
```

- A comment by anyone else, an edited comment and a comment on an issue start nothing.
- The comment blocks the merge at once: `Claude review block` posts a review that requests changes, and dismisses the blocks of earlier requests.
- `Claude review` then reviews the latest commit by the instructions in [.github/claude-review.md](../.github/claude-review.md). It takes the workflow and the instructions from main, so a change to them works only once it is merged. A fork's pull request is refused before its code is checked out.
- `Claude review comment` posts the report as a comment. It opens the merge only when the report's last line is `Verdict: pass` and the reviewed commit is still the latest. After `Verdict: block`, `Verdict: unsure`, a push during the review or a review that failed, the merge stays blocked until the owner asks again and that review passes, or dismisses the block.
- The reviewer builds and runs the pull request's code in Claude Code's sandbox, which the workflow sets up. The job's GitHub token can only read.
- A push after a pass isn't covered and isn't blocked: ask again.
- It isn't a required check and no other job waits for it, so a pull request nobody asked about merges without a review.
- It uses the secret `CLAUDE_CODE_OAUTH_TOKEN`, which only the owner can replace.

## The switched-off zizmor warning

One zizmor warning, `dangerous-triggers`, is switched off for two files, in `.github/zizmor.yml`. It warns about a workflow's trigger, whatever the workflow does with it:

- `claude-code-review.yml` needs `issue_comment`, so that a comment can start a review. That is dangerous when anyone's comment can start a run. Here only the owner's can, a fork's pull request is refused before its code is checked out, and the job that runs a branch's code has a token that can only read.
- `workflow-guard.yml` needs `pull_request_target`, so that a pull request can't edit the guard that judges it. That is dangerous when a workflow runs the pull request's code. The guard runs none: it reads the list of changed files and the labels.

The warning stays on for every other file.

## Git hooks

Turn them on once in each clone:

```sh
git config core.hooksPath .githooks
```

- `pre-commit` runs `scripts/check-comments.py` on the files as they are staged.
- `pre-push` does nothing except on a Mac. There it takes each pushed commit into a temporary worktree and, with cgo, builds, vets and lints it, then builds and checks both darwin archives. A failure stops the push.

## Versions

Dependabot moves the actions, the Go modules and the test image's base every three months, seven days after a release at the earliest; when a security fix is urgent, update by hand. It can't see the versions in `scripts/lint.sh` and `scripts/check-go.sh`, nor `go` in `go.mod`: move those by hand before each release.

## Breaking changes

Every pull request carries exactly one of the labels `breaking` and `not-breaking`; Dependabot's count as `not-breaking` when they carry neither. A change is breaking when, after updating, a user must change something that worked:

- a command-line flag or an environment variable that is removed, renamed or means something else;
- the hotkey or how a dictation starts, stops or is pasted;
- the place of the settings, the saved recording or the speech files, when t2 doesn't move them itself;
- a system or a tool that is no longer supported, or a new one that must be installed.

A release that only raises the patch number refuses to start when a pull request merged since the first release of its series is `breaking`, or carries neither label: v1.5.2 is compared with v1.5.0, so a tag that was refused in between hides nothing.

## No comments

No file git tracks may hold a comment or a lint suppression, except Markdown and the few lines `CLAUDE.md` lists. Check with:

```sh
scripts/check-comments.py
```

It needs Python 3.9 or later and git, prints `file:line` for each violation, and also fails on a file type it can't read. The `No comments` step of the pipeline and the [`pre-commit` hook](#git-hooks) run the same command.

## Reusing a pull request's verdict

A merge to main doesn't run the Proctor suite again when the pull request's run already passed on the same files. On a push to main, the `reuse` job (`scripts/reuse-pr-verdict.sh`) reuses that run only when all of these hold:

- the pushed commit is the merge commit of exactly one merged pull request, from a branch of this repository, into main;
- that pull request's latest Proctor run succeeded, and so did its `verdict` job;
- its report, from the attempt in which the verdict job ran, is a passing authoritative run of that pull request;
- the report's attestation, which the `verify` job signs, names `proctor.yml`, that pull request's `refs/pull/N/merge`, that run and attempt, and the tested commit;
- the tested commit, the test merge GitHub checked out, has the same file tree as the pushed commit.

Then the build and the suite are skipped, and main's `verdict` job passes and names the reused run. Otherwise the job prints why and the whole suite runs, also when the job itself fails. A pull request whose run made no attestation, such as one merged before this existed, always gets a full run.

The attestation is there because a report is only a file: a run of a replaced workflow could upload any report, but not one signed for this workflow and that commit.

## Release

Only the owner (`bezmoradi`) can release: `.github/workflows/release.yml` refuses a tag pushed by anyone else, one not on main, one that isn't the version `internal/version/version.go` sets, or one on a commit whose CI run (`.github/workflows/ci.yml`) or Proctor run (`.github/workflows/proctor.yml`) on main didn't pass, the latter in full or by [reusing the pull request's verdict](#reusing-a-pull-requests-verdict); it waits for those runs when they haven't finished yet. It also refuses a patch release with a [breaking change](#breaking-changes).

1. Move the versions [Dependabot can't see](#versions) in a pull request of their own.
2. Set `VERSION` in `internal/version/version.go` to the new version, `vX.Y.Z` with no leading zero in a number, and in the same pull request replace the old version in the Proctor suite: `grep -rn 'vOLD' proctor/` lists the lines (`specs/startup.yaml`, `specs/update-check.yaml` and the release sim `environments/sims/github.yaml`), and the suite fails until each says the new one. Merge that to main. Versions up to v1.3.1 read that line on main for their update check, so they announce the new version from the merge on, before its release exists.
3. Tag main and push the tag:

    ```sh
    git fetch origin && git tag -a vX.Y.Z -m "T2 X.Y.Z" origin/main && git push origin vX.Y.Z
    ```

4. Watch the release workflow, which builds, checks and signs the release and drafts it:

    ```sh
    gh run watch "$(gh run list --workflow release.yml --limit 1 --json databaseId --jq '.[0].databaseId')"
    ```

5. Check the draft: `gh release view vX.Y.Z` lists the four archives, the NOTICES file, `install.sh` and `SHA256SUMS`.
6. Publish it: `gh release edit vX.Y.Z --draft=false`, or on the releases page. From then on the one-command install installs it and older versions announce it.
