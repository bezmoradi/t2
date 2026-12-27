# Pull requests, workflows and rulesets

The rules of [the root AGENTS.md](../AGENTS.md) apply here too.

## Pull requests

- `.github/workflows/pull-requests.yml` (`Linked issue`) fails a pull request that links no issue: write `Closes #<issue>` in its description. Dependabot's pull requests are exempt.
- The same workflow's `Breaking label` fails a pull request that doesn't carry exactly one of the labels `breaking` and `not-breaking`. `docs/development.md` says what is breaking. Dependabot's count as `not-breaking` when they carry neither. Give the label when you open the pull request: any label starts the Proctor suite again and cancels the run before it.
- `.github/workflows/ci.yml` (`CI`) runs the checks of `scripts/verify.sh` with the same scripts, on every pull request, every push to main, every Monday and by hand. No check's logic or version is in the workflow. A pull request can't merge while one fails.
- `.github/workflows/workflow-guard.yml` (`Workflow guard`) fails a pull request that changes `.github/`, `.githooks/`, `scripts/`, `proctor/`, a linter's configuration, `.gitattributes`, `.gitmodules`, `.lfsconfig` or a `CODEOWNERS` file, the files that define its own checks, until `bezmoradi` adds the `review-override` label after its latest push; a later push needs the label added again. Only the owner adds it: ask for it, and never add it yourself. It runs on `pull_request_target`, so it always runs main's copy, and a change to it takes effect once merged.

- `.github/workflows/claude-code-review.yml` (`Claude Code Review`) reviews a pull request only when the owner asks for it in a new comment, by the instructions in `.github/claude-review.md`. It isn't a required check, but the merge is blocked from that comment until a review of the latest commit passes (`docs/development.md`, Claude review). Never post that comment or dismiss a review yourself.

## Rulesets

- `.github/rulesets/main.json` and `tags.json` are the rulesets applied on GitHub: on main, no deletion or force push, every change through a pull request merged by squash, and every check that a pull request reports passing (`Static checks`, `Go`, `Build (ubuntu-24.04)`, `Cross-builds`, `Release archives`, `Vulnerabilities`, `Linked issue`, `Breaking label`, `Workflow guard`, and `verdict`, which stands for all of `proctor.yml`'s jobs) on a branch that is up to date with main, with no bypass; `v*` tags can be created, moved or deleted only by repository admins. Change them on GitHub and here together. The `Required checks` step fails when a job on pull requests isn't required or a required name has no job.
