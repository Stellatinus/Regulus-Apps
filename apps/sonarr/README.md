# Sonarr

[Sonarr](https://sonarr.tv) is a TV series collection manager for Usenet and BitTorrent users.

**State: draft, `0.1.0-alpha.1`, not released and not tried on a real machine.** See [decisions.md](decisions.md) for choices and open questions.

## What it asks for

| | |
|---|---|
| Image | `lscr.io/linuxserver/sonarr`, tag `4.0.20.3014-ls10`, pinned by multi-architecture index digest (2026-12-19) |
| Port | `8989/tcp` (Web UI) |
| User mapping | `PUID={{ app.uid }}`, `PGID={{ app.gid }}` (LinuxServer.io convention) |
| Volumes | `config` (`configuration`: `/config`), `tv` (`data`: `/tv`), `downloads` (`data`: `/downloads`) |
| Network | the LAN (`network.lan`) |
| Secrets | none: authentication is configured in the web UI on first visit |
