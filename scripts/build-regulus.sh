#!/bin/sh
# Builds the `regulus` executable whose validator (`regulus app check`) is the
# one rule of what a manifest may contain (Regulus-Apps#21), and prints the
# commit it was built from. appctl calls it with -regulus.
#
# Usage: scripts/build-regulus.sh DEST        (DEST is the file to write)
#   REGULUS_REPO  where to clone from (default: the Regulus repository on GitHub;
#                 a path works too, for a test or a local checkout)
#   REGULUS_REF   the branch or tag to build (default: main). Building main means
#                 a change of the rules in Regulus shows up here as a failing
#                 check, on purpose: an app Regulus would refuse must not ship.
# Needs git and Go; the Go of the repository's tooling fetches the toolchain
# Regulus asks for. The build forces GOTOOLCHAIN=auto because actions/setup-go
# sets GOTOOLCHAIN=local, and Regulus often needs a newer Go than appctl does.
set -eu

dest=${1:?usage: build-regulus.sh DEST}
repo=${REGULUS_REPO:-https://github.com/Stellatinus/Regulus.git}
ref=${REGULUS_REF:-main}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
git clone --quiet --depth 1 --branch "$ref" "$repo" "$work/regulus"
commit=$(git -C "$work/regulus" rev-parse HEAD)
case $dest in /*) out=$dest ;; *) out=$PWD/$dest ;; esac
(cd "$work/regulus" && GOTOOLCHAIN=auto go build -o "$out" ./cmd/regulus)
echo "regulus built from $repo at $ref ($commit)" >&2
