#!/bin/sh
# Creates the labels and the milestones this repository's rules ask for, and
# puts the issues that exist in their milestone. Labels and milestones are not
# files, so a pull request cannot add them; the maintainer (or anyone with write
# access and `gh` signed in) runs this once, and again after adding an app.
# It is idempotent: what exists is left as it is.
#
# Usage: scripts/setup-github.sh [OWNER/NAME]      (default: this repository)
set -eu

repo=${1:-$(gh repo view --json nameWithOwner --jq .nameWithOwner)}

label() { # name description color
	gh label create "$1" --repo "$repo" --description "$2" --color "$3" >/dev/null 2>&1 && echo "label $1" || true
}
milestone() { # title description
	if gh api "repos/$repo/milestones?state=all&per_page=100" --jq '.[].title' | grep -Fxq -- "$1"; then
		return 0
	fi
	gh api "repos/$repo/milestones" -f title="$1" -f description="$2" >/dev/null && echo "milestone $1"
}
assign() { # issue milestone-title
	gh issue edit "$1" --repo "$repo" --milestone "$2" >/dev/null && echo "#$1 -> $2"
}

# One label per app id, from the day its directory (or its issue) exists.
label plex "The Plex app" 1d76db
label yamtrack "The Yamtrack app" 1d76db
label vert "The VERT app" 1d76db
label trilium-notes "The Trilium Notes app" 1d76db
label custom-app "Apps the user brings (a Compose file)" 1d76db
label store "The store: categories, filters, suggested apps" 5319e7
label auto-update "Automatic updates of apps" 0e8a16
label design "A design to agree before any code" fbca04
label ntfy "The ntfy app" 1d76db
label test "A check on a real machine, done by the maintainer" c5def5
label store-request "A request to add an app to the Store (from Regulus or by hand)" 0e8a16

# General milestones, and one per app (the rule of Regulus-Plugins#21).
milestone "Core: index, build and workflows" "The tooling of this repository: appctl, the scripts, the workflows, the index."
milestone "Security: signing and trust" "Signing, the repository settings, third-party sources, what an app may ask for."
milestone "Documentation" "Documents that belong to no single app."
milestone "Testing" "Checks on real machines and in CI that belong to no single app."
milestone "Store: categories and suggested apps" "How the store groups, filters and highlights apps."
milestone "Auto-update" "Updating apps automatically: which apps, when, through an automation."
milestone "Suggested integrations" "Nginx Proxy Manager, Tailscale and restic: apps, backends or something in between."
milestone "Plex" "Everything about the Plex app: manifest, tests, documentation."
milestone "Yamtrack" "Everything about the Yamtrack app: manifest, tests, documentation."
milestone "VERT" "Everything about the VERT app: manifest, tests, documentation."
milestone "Trilium Notes" "Everything about the Trilium Notes app: manifest, tests, documentation."
milestone "APP - ntfy" "Everything about the ntfy app: manifest, tests, documentation."
milestone "Custom app" "Apps the user brings: a Compose file turned into an app, with the same guards."

# The issues that existed when this script was written, in their milestones
# (the tools that opened them could not set one). Add a line for a new issue, or
# set its milestone by hand: the first line of every issue names it.
assign 1 "Security: signing and trust"
assign 2 "Plex"
assign 3 "Yamtrack"
assign 4 "VERT"
assign 5 "Trilium Notes"
assign 6 "Custom app"
assign 7 "Auto-update"
assign 8 "Store: categories and suggested apps"
assign 9 "Suggested integrations"
assign 10 "Suggested integrations"
assign 11 "Suggested integrations"
