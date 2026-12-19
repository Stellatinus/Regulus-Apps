# Radarr

[Radarr](https://radarr.video) is a movie collection manager for Usenet and BitTorrent users.

**State: draft, `0.1.0-alpha.1`, not released and not tried on a real machine.** See [decisions.md](decisions.md) for choices and open questions.

## What it asks for

| | |
|---|---|
| Image | `lscr.io/linuxserver/radarr`, tag `7.0.3.10918-ls331`, pinned by multi-architecture index digest (2026-12-19) |
| Port | `7878/tcp` (Web UI) |
| User mapping | `PUID={{ app.uid }}`, `PGID={{ app.gid }}` (LinuxServer.io convention) |
| Volumes | `config` (`configuration`: `/config`), `movies` (`data`: `/movies`), `downloads` (`data`: `/downloads`) |
| Network | the LAN (`network.lan`) |
| Secrets | none: authentication is configured in the web UI on first visit |
