#!/bin/sh
# Packs one app into the archive the store downloads: the manifest and what
# goes with it, nothing else. An app is data, not code (docs/apps.md in Regulus):
# the program is the container image, pulled by digest at install time, so the
# package is the same for every architecture and there is nothing to build.
#
# Usage: scripts/package-app.sh apps/<id> [output-directory]
#
# It writes, in the output directory (default: dist):
#   <id>_<version>.tar.gz              the package
#   <id>_<version>.tar.gz.sha256       "<sha256>  <file name>"
#   <id>_<version>_app.yaml            a copy of the manifest, which the app
#   <id>_<version>_catalog.yaml        index is built from, and of catalog.yaml
#   <id>_<version>_settings.yaml       when the app has settings.yaml (Regulus-Apps#17)
#   <id>_<version>_test-record.yaml    when it has test-record.yaml: evidence for
#                                      the index (the summary only), never packed
# The archive holds one directory named after the app id with app.yaml,
# catalog.yaml, settings.yaml when there is one, the icon (x-regulus.icon) and
# the widgets/ directory when there is one. README.md, CHANGELOG.md,
# decisions.md, test-record.yaml and tests are not packed.
#
# Nothing is signed here: the index is signed (publish-index.yml). The manifest
# was already validated by `appctl check`; this script only reads two lines of
# it and refuses paths that leave the directory.
set -eu

src=${1:?usage: scripts/package-app.sh apps/<id> [output-directory]}
out=${2:-dist}
src=${src%/}
[ -f "$src/app.yaml" ] || { echo "no $src/app.yaml" >&2; exit 1; }
[ -f "$src/catalog.yaml" ] || { echo "no $src/catalog.yaml" >&2; exit 1; }

# x-regulus is the last key by convention, but only its own lines are read:
# two-space indented id: and version: after the x-regulus: line.
id=$(sed -n '/^x-regulus:/,$ s/^  id:[[:space:]]*//p' "$src/app.yaml" | head -n 1)
version=$(sed -n '/^x-regulus:/,$ s/^  version:[[:space:]]*//p' "$src/app.yaml" | head -n 1)
icon=$(sed -n '/^x-regulus:/,$ s/^  icon:[[:space:]]*//p' "$src/app.yaml" | head -n 1)
[ -n "$id" ] && [ -n "$version" ] || { echo "$src/app.yaml has no x-regulus id or version" >&2; exit 1; }
[ "$(basename "$src")" = "$id" ] || { echo "the directory $src is not named after the id $id" >&2; exit 1; }

here=$(pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
stage="$work/$id"
mkdir -p "$stage"
cp "$src/app.yaml" "$src/catalog.yaml" "$stage/"
if [ -f "$src/settings.yaml" ]; then cp "$src/settings.yaml" "$stage/"; fi

if [ -n "$icon" ]; then
	case "$icon" in
		/* | .. | ../* | */../* | */..) echo "the manifest names the icon $icon, which leaves the app directory" >&2; exit 1 ;;
	esac
	[ -f "$src/$icon" ] || { echo "the manifest names $icon, which is not in $src" >&2; exit 1; }
	mkdir -p "$stage/$(dirname "$icon")"
	cp "$src/$icon" "$stage/$icon"
fi
if [ -d "$src/widgets" ]; then
	# A link could point out of the directory: only regular files and directories.
	if [ -n "$(find "$src/widgets" ! -type f ! -type d)" ]; then
		echo "$src/widgets holds something that is not a regular file" >&2
		exit 1
	fi
	cp -R "$src/widgets" "$stage/widgets"
fi

mkdir -p "$out"
out=$(cd "$out" && pwd)
archive="$out/${id}_${version}.tar.gz"
# A fixed order and time make the same source give the same archive. It is
# written aside and renamed, so a failed tar leaves no truncated archive.
if ! (cd "$work" && find "$id" | LC_ALL=C sort | tar --no-recursion --mtime='UTC 1970-01-01' --owner=0 --group=0 --numeric-owner -czf - -T -) >"$archive.tmp"; then
	rm -f "$archive.tmp"
	echo "tar failed (this script needs GNU tar)" >&2
	exit 1
fi
mv "$archive.tmp" "$archive"
(cd "$out" && sha256sum "$(basename "$archive")" >"$(basename "$archive").sha256")
cp "$here/$src/app.yaml" "$out/${id}_${version}_app.yaml"
cp "$here/$src/catalog.yaml" "$out/${id}_${version}_catalog.yaml"
if [ -f "$src/settings.yaml" ]; then cp "$here/$src/settings.yaml" "$out/${id}_${version}_settings.yaml"; fi
if [ -f "$src/test-record.yaml" ]; then cp "$here/$src/test-record.yaml" "$out/${id}_${version}_test-record.yaml"; fi
echo "$archive"
