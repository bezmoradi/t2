#!/bin/sh
cd "$(dirname -- "$0")/.." || exit 2
git status --porcelain --ignored --untracked-files=all || exit 2
git diff --binary HEAD | git hash-object --stdin || exit 2
git ls-files -z --others | xargs -0 git hash-object -- || exit 2
