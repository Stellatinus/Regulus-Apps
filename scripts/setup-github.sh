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
label nginx-proxy-manager "The Nginx Proxy Manager app" 1d76db
label octoprint "The OctoPrint app" 1d76db
label klipper-stack "The Klipper stack app" 1d76db
label test "A check on a real machine, done by the maintainer" c5def5
label store-request "A request to add an app to the Store (from Regulus or by hand)" 0e8a16

# General milestones, and one per app (the rule of Regulus-Plugins#21). The titles
# are the ones the maintainer gave them on GitHub ("M1 - ...", "APP - ..."): a
# script that said another title would make a second milestone of each.
milestone "M1 - Core: index, build and workflows" "The tooling of this repository: appctl, the scripts, the workflows, the index."
milestone "M2 - Security: signing and trust" "Signing, the repository settings, third-party sources, what an app may ask for."
milestone "M3 - Store: categories and suggested apps" "How the store groups, filters and highlights apps."
milestone "M4 - Suggested integrations" "Nginx Proxy Manager, Tailscale and restic: apps, backends or something in between."
milestone "M5 - Auto-update" "Updating apps automatically: which apps, when, through an automation."
milestone "M6 - Custom app" "Apps the user brings: a Compose file turned into an app, with the same guards."
milestone "M7 - Documentation" "Documents that belong to no single app."
milestone "M8 - Testing" "Checks on real machines and in CI that belong to no single app."
milestone "APP - Plex Media Server" "Everything about the Plex app: manifest, tests, documentation."
milestone "APP - Yamtrack" "Everything about the Yamtrack app: manifest, tests, documentation."
milestone "APP - VERT" "Everything about the VERT app: manifest, tests, documentation."
milestone "APP - Trilium Notes" "Everything about the Trilium Notes app: manifest, tests, documentation."
milestone "APP - ntfy" "Everything about the ntfy app: manifest, tests, documentation."
milestone "APP - OctoPrint" "Everything about the OctoPrint app: manifest, tests, documentation."
milestone "APP - Klipper stack" "Everything about the Klipper stack app: manifest, tests, documentation."
milestone "APP - Nginx Proxy Manager" "Everything about the Nginx Proxy Manager app: manifest, tests, documentation."

# The issues that exist, in their milestones (the tools that opened them could not
# set one). Add a line for a new issue, or set its milestone by hand: the first
# line of an issue names it. An issue that already has the milestone is left as it is.
assign 1 "M2 - Security: signing and trust"
assign 2 "APP - Plex Media Server"
assign 3 "APP - Yamtrack"
assign 4 "APP - VERT"
assign 5 "APP - Trilium Notes"
assign 6 "M6 - Custom app"
assign 7 "M5 - Auto-update"
assign 8 "M3 - Store: categories and suggested apps"
assign 9 "M4 - Suggested integrations"
assign 10 "M4 - Suggested integrations"
assign 11 "M4 - Suggested integrations"
assign 14 "APP - OctoPrint"
assign 15 "APP - Klipper stack"
assign 17 "M2 - Security: signing and trust"
assign 18 "M5 - Auto-update"
assign 19 "M1 - Core: index, build and workflows"
assign 20 "M1 - Core: index, build and workflows"
assign 21 "M1 - Core: index, build and workflows"
assign 22 "APP - ntfy"
assign 25 "M6 - Custom app"
assign 32 "M1 - Core: index, build and workflows"
assign 33 "M3 - Store: categories and suggested apps"
assign 34 "APP - Nginx Proxy Manager"
assign 35 "M1 - Core: index, build and workflows"
assign 36 "M1 - Core: index, build and workflows"
assign 37 "M1 - Core: index, build and workflows"
assign 38 "M8 - Testing"
assign 40 "APP - ntfy"
