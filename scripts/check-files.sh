#!/bin/sh
export LC_ALL=C
cd "$(dirname -- "$0")/.." || exit 2
largest=524288
work=$(mktemp -d "${TMPDIR:-/tmp}/t2-files.XXXXXX") || exit 2
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

git ls-files -z --cached --others --exclude-standard >"$work/listed" || exit 2
tr '\n\0' '?\n' <"$work/listed" >"$work/names"
[ -s "$work/names" ] || {
	echo "check-files: git lists no files" >&2
	exit 2
}
carriage_return=$(printf '\r')

while IFS= read -r name; do
	case $name in
	-* | *[!A-Za-z0-9._/-]*)
		echo "$name: a path may hold only letters, digits, dots, hyphens, underscores and slashes, and can't start with a hyphen, because a linter can read it as an option"
		continue
		;;
	esac
	[ -f "$name" ] || continue
	case $name in
	CLAUDE.md | */CLAUDE.md | .claude/*)
		echo "$name: instructions for one coding agent only; write them in an AGENTS.md, which every agent reads"
		;;
	esac
	bytes=$(wc -c <"$name")
	[ "$bytes" -le "$largest" ] || echo "$name: $((bytes)) bytes, more than the $largest allowed"
	grep -qI . "$name" || continue
	if grep -q "$carriage_return\$" "$name"; then
		echo "$name: Windows line endings"
	fi
	grep -nE '^(<<<<<<<|>>>>>>>|\|\|\|\|\|\|\|) |^=======$' "$name" >"$work/markers" && while IFS=: read -r line _; do
		echo "$name:$line: a merge conflict marker"
	done <"$work/markers"
done <"$work/names" >"$work/problems"

tr '[:upper:]' '[:lower:]' <"$work/names" | sort | uniq -d | while IFS= read -r name; do
	echo "$name: two paths differ only in upper and lower case"
done >>"$work/problems"

if [ -s "$work/problems" ]; then
	cat "$work/problems"
	exit 1
fi
echo "Files: none has an unusual path, instructs only one coding agent, is too large, has Windows line endings or a merge conflict marker, or differs from another only in case."
