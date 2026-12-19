# AdGuard Home

[AdGuard Home](https://adguard.com/en/adguard-home/overview.html) is a network-wide software for blocking ads and tracking via DNS.

**State: draft, `0.1.0-alpha.1`, not released and not tried on a real machine.** See [decisions.md](decisions.md) for choices and open questions.

## What it asks for

| | |
|---|---|
| Image | `adguard/adguardhome`, tag `v1.0.2`, pinned by multi-architecture index digest (Docker Hub, 2026-12-19) |
| Ports | `53/tcp`, `53/udp` (DNS), `3000/tcp` (initial setup wizard), `80/tcp` (web UI after setup) |
| Capabilities | `NET_BIND_SERVICE` (required to bind privileged ports 53 and 80) |
| Volumes | `work` (`data`: query logs and stats) and `conf` (`configuration`: `AdGuardHome.yaml`) |
| Network | the LAN (`network.lan`) |
| Secrets | none: the administrator account is created during the first-run web wizard |

## First-run setup

Open the web interface on port `3000` right after installation to complete the setup wizard and create the administrator credentials. If you configure the admin web interface to use port `3000` (or `80`), both ports are published. Note that if the host already runs `systemd-resolved` on port 53, port 53 binding may conflict on the host.
