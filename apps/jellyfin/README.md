# Jellyfin

[Jellyfin](https://jellyfin.org) is a free software media server for streaming movies, TV shows, music, and photos.

**State: draft, `0.1.0-alpha.1`, not released and not tried on a real machine.** See [decisions.md](decisions.md) for choices and open questions.

## What it asks for

| | |
|---|---|
| Image | `jellyfin/jellyfin`, tag `12.4`, pinned by multi-architecture index digest (Docker Hub, 2026-12-19) |
| Port | `8096/tcp` (Web UI and streaming) |
| Runs as | its own user, `{{ app.uid }}:{{ app.gid }}` |
| Volumes | `config` (`configuration`: `/config`), `cache` (`data`: `/cache`) |
| Resources | `media` (`directory`, `read-only`, mounted at `/media`) |
| Network | the LAN (`network.lan`) |
| Secrets | none: the administrator account is created in the first-run web wizard |

## Notes

- Open the web UI on port `8096` immediately after installation to complete the first-run wizard and create the admin user.
- Local DLNA/autodiscovery (which requires host networking) and hardware GPU transcoding (which requires an optional GPU resource not yet supported in `x-regulus`) are not enabled in this draft.
