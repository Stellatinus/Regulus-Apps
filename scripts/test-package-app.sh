#!/bin/sh
# Tests scripts/package-app.sh with apps made on the fly: a minimal one, one with
# an icon and widgets, and the ones that must be refused.
#
# Usage: scripts/test-package-app.sh
# shellcheck disable=SC2015 # ok always succeeds, so `A && ok || bad` is an if-else here
set -eu

here=$(cd "$(dirname "$0")" && pwd)
failures=0
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"

ok() { printf 'ok   %s\n' "$1"; }
bad() {
	printf 'FAIL %s\n' "$1"
	failures=$((failures + 1))
}

manifest() { # id version [extra x-regulus line]
	printf 'name: %s\nservices:\n  %s:\n    image: example.test/%s@sha256:0000000000000000000000000000000000000000000000000000000000000000\nx-regulus:\n  id: %s\n  version: %s\n%s' "$1" "$1" "$1" "$1" "$2" "${3:+  $3
}"
}

mkdir -p apps/mini
manifest mini 1.0.0 >apps/mini/app.yaml
echo "category: tools" >apps/mini/catalog.yaml
echo "docs are not packed" >apps/mini/README.md

mkdir -p apps/full/widgets
manifest full 1.2.3-beta.1 "icon: icon.svg" >apps/full/app.yaml
echo "category: media" >apps/full/catalog.yaml
echo "<svg/>" >apps/full/icon.svg
echo "widget: x" >apps/full/widgets/status.yaml
echo "x" >apps/full/CHANGELOG.md

mkdir -p apps/noicon apps/escape apps/wrongdir apps/nocat apps/link/widgets
manifest noicon 1.0.0 "icon: missing.svg" >apps/noicon/app.yaml
echo "category: tools" >apps/noicon/catalog.yaml
manifest escape 1.0.0 "icon: ../outside.svg" >apps/escape/app.yaml
echo "category: tools" >apps/escape/catalog.yaml
manifest other 1.0.0 >apps/wrongdir/app.yaml
echo "category: tools" >apps/wrongdir/catalog.yaml
manifest nocat 1.0.0 >apps/nocat/app.yaml
manifest link 1.0.0 >apps/link/app.yaml
echo "category: tools" >apps/link/catalog.yaml
ln -s /etc/passwd apps/link/widgets/leak.yaml

"$here/package-app.sh" apps/mini dist >/dev/null 2>&1 && ok "a minimal app is packed" || bad "a minimal app is packed"
a=dist/mini_1.0.0.tar.gz
[ -f "$a" ] && [ -f "$a.sha256" ] && [ -f dist/mini_1.0.0_app.yaml ] && [ -f dist/mini_1.0.0_catalog.yaml ] && ok "archive, checksum and the two manifest copies are written" || bad "archive, checksum and the two manifest copies are written"
(cd dist && sha256sum -c mini_1.0.0.tar.gz.sha256 >/dev/null) && ok "the checksum file is in the form sha256sum -c reads" || bad "the checksum file is valid"
tar -tzf "$a" | sort | tr '\n' ' ' | grep -q '^mini/ mini/app.yaml mini/catalog.yaml $' && ok "the archive holds the manifest and the catalog entry, and nothing else" || bad "the archive layout ($(tar -tzf "$a" | tr '\n' ' '))"

cp "$a" first.tar.gz
"$here/package-app.sh" apps/mini dist2 >/dev/null 2>&1
[ "$(sha256sum <first.tar.gz)" = "$(sha256sum <dist2/mini_1.0.0.tar.gz)" ] && ok "the archive is reproducible" || bad "the archive is reproducible"

"$here/package-app.sh" apps/full dist >/dev/null 2>&1 && ok "an app with an icon and widgets is packed" || bad "an app with an icon and widgets is packed"
tar -tzf dist/full_1.2.3-beta.1.tar.gz | sort | tr '\n' ' ' | grep -q '^full/ full/app.yaml full/catalog.yaml full/icon.svg full/widgets/ full/widgets/status.yaml $' && ok "the icon and the widgets are in the archive; README and CHANGELOG are not" || bad "the full archive layout ($(tar -tzf dist/full_1.2.3-beta.1.tar.gz | tr '\n' ' '))"

mkdir -p apps/conf
manifest conf 1.0.0 >apps/conf/app.yaml
echo "category: tools" >apps/conf/catalog.yaml
echo "format: 1" >apps/conf/settings.yaml
echo "format: 1" >apps/conf/test-record.yaml
"$here/package-app.sh" apps/conf dist >/dev/null 2>&1 && ok "an app with settings and a test record is packed" || bad "an app with settings and a test record is packed"
tar -tzf dist/conf_1.0.0.tar.gz | sort | tr '\n' ' ' | grep -q '^conf/ conf/app.yaml conf/catalog.yaml conf/settings.yaml $' && ok "settings.yaml is in the archive, the test record is not" || bad "the conf archive layout ($(tar -tzf dist/conf_1.0.0.tar.gz | tr '\n' ' '))"
[ -f dist/conf_1.0.0_settings.yaml ] && [ -f dist/conf_1.0.0_test-record.yaml ] && ok "the index copies of settings and test record are written" || bad "the index copies of settings and test record are written"
[ ! -f dist/mini_1.0.0_settings.yaml ] && [ ! -f dist/mini_1.0.0_test-record.yaml ] && ok "an app without them gets no copies" || bad "an app without them gets no copies"

for p in noicon escape wrongdir nocat link; do
	if "$here/package-app.sh" "apps/$p" refused >/dev/null 2>err.txt; then
		bad "$p is refused"
	else
		ok "$p is refused: $(head -n 1 err.txt)"
	fi
	[ -z "$(ls refused 2>/dev/null)" ] || bad "$p left files behind"
done
rm -rf refused

if [ "$failures" -gt 0 ]; then
	echo "$failures failed" >&2
	exit 1
fi
echo "all passed"
