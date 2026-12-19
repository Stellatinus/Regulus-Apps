# Decisions about Pi-hole

Decisions of this app's development. What concerns every app is in [`../../docs/decisions.md`](../../docs/decisions.md). Written on 2026-12-19 and **proposed** until the maintainer agrees (Stellatinus/Regulus#301, Regulus-Apps#47). Principles applied: `ECO-3` (Compose with `x-regulus`, image by digest, no host network, no host paths, `NET_BIND_SERVICE` only), `ECO-4` (the app declares, an administrator approves), `SEC-6` (generated secret, never in manifest), `ENG-1` (nothing here ran).

## The image and digest (2026-12-19)
**Decision:** `pihole/pihole@sha256:66c798d79a95c2691f280329c3611dba1746117c61c9f331907ca35a06a52778`, the multi-architecture index digest of tag `2026.11.0`, fetched from Docker Hub on 2026-12-19. **Platforms:** `linux/amd64`, `linux/arm64`, `linux/arm/v7`, `linux/arm/v6`, `linux/386`, `linux/riscv64`.

## Ports, `NET_BIND_SERVICE`, and generated password (2026-12-19)
**Decision:** bind `53:53/tcp`, `53:53/udp`, and `80:80/tcp` using `cap_add: [NET_BIND_SERVICE]` instead of `network_mode: host`, and generate `web_password` via `x-regulus.secrets` (`FTLCONF_webserver_api_password`). **Why:** `ECO-3` forbids host networking; `NET_BIND_SERVICE` is the only capability Regulus allows for privileged ports; `SEC-6` forbids hardcoded passwords in manifests. `backup` uses `consistency: stop` because `gravity.db` and `pihole-FTL.db` are SQLite databases.

## Open
- **Port 53 conflict with `systemd-resolved`:** to be verified in the `[Test]` issue.
- **Healthcheck:** not added yet; to be verified on a real container.
- **Italian texts** were written by an agent and need a native review.
