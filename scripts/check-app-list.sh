#!/bin/sh
# Checks that apps/README.md, the list of apps, names every app
# directory exactly as `| [<id>](<id>/README.md) |` and names nothing else.
# Run it from the root of the repository.
set -eu

list=apps/README.md
[ -f "$list" ] || { echo "$list is missing" >&2; exit 1; }
status=0

for d in apps/*/; do
	[ -d "$d" ] || continue
	id=$(basename "$d")
	if ! grep -q "^| \[$id\]($id/README.md) |" "$list"; then
		echo "$list does not list the app $id" >&2
		status=1
	fi
done

grep -o '^| \[[a-z0-9-]*\]([a-z0-9-]*/README.md) |' "$list" | sed 's/^| \[\([a-z0-9-]*\)\].*/\1/' | while read -r id; do
	[ -d "apps/$id" ] || { echo "$list lists $id but apps/$id does not exist" >&2; exit 1; }
done || status=1

exit $status
