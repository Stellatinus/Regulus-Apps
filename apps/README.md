# The apps

Every directory under `apps/` is an app, and every app is listed here, **drafts included** (a draft is a directory with no tag: it is in no index). `scripts/check-app-list.sh` fails CI when a directory is missing from this table or the table names one that does not exist.

Each app has its own `README.md`, `CHANGELOG.md`, `decisions.md` and `catalog.yaml`, and its own issue label and milestone named after its id (see the rules in the repository's [README](../README.md)).

The apps with a directory are ntfy and Trilium Notes (drafts). The others are planned as issues and have **no directory yet**: Plex, Yamtrack, VERT, and the custom app (an app the user brings: not a directory of this repository, see its issue). Tailscale (preinstalled, managed in Settings > VPN) and restic (an integration of the backup manager) are **not apps**; Nginx Proxy Manager is still an open question (milestone "Suggested integrations", issue #9). See `docs/decisions.md`.

| App | What it is | State | Label |
|---|---|---|---|
| [adguard-home](adguard-home/README.md) | Network-wide ads and trackers blocking DNS server | draft `0.1.0-alpha.1`, not tried on a real Docker | `adguard-home` |
| [jellyfin](jellyfin/README.md) | Free software media server for movies, shows, and music | draft `0.1.0-alpha.1`, not tried on a real Docker | `jellyfin` |
| [ntfy](ntfy/README.md) | Push notifications to a phone with plain HTTP requests; the server | draft `0.1.0-alpha.1`, not tried on a real Docker | `ntfy` |
| [pi-hole](pi-hole/README.md) | Network-wide DNS sinkhole and ad blocker | draft `0.1.0-alpha.1`, not tried on a real Docker | `pi-hole` |
| [radarr](radarr/README.md) | Movie collection manager for Usenet and BitTorrent | draft `0.1.0-alpha.1`, not tried on a real Docker | `radarr` |
| [sonarr](sonarr/README.md) | TV series collection manager for Usenet and BitTorrent | draft `0.1.0-alpha.1`, not tried on a real Docker | `sonarr` |
| [trilium-notes](trilium-notes/README.md) | A hierarchical note-taking app (TriliumNext); the server | draft `0.1.0-alpha.1`, not tried on a real Docker | `trilium-notes` |

To add an app: create `apps/<id>/` with `app.yaml`, `catalog.yaml`, `README.md`, `CHANGELOG.md` and `decisions.md`, add its row here, and create its label and milestone (`scripts/setup-github.sh`).
