# Decisions about AdGuard Home

Decisions of this app's development. What concerns every app is in [`../../docs/decisions.md`](../../docs/decisions.md). Written on 2026-12-19 and **proposed** until the maintainer agrees (Stellatinus/Regulus#301, Regulus-Apps#48). Principles applied: `ECO-3` (Compose with `x-regulus`, image by digest, no host network, no host paths, `NET_BIND_SERVICE` only), `ECO-4` (the app declares, an administrator approves), `SEC-6` (no secret in the manifest), `ENG-1` (nothing here ran).

## The image and digest (2026-12-19)
**Decision:** `adguard/adguardhome@sha256:bf07bd1fcdc47c4b5878897442d77ff8ed103de9cbe65c6b1d868829bf86d152`, the multi-architecture index digest of tag `v1.0.2`, fetched from Docker Hub on 2026-12-19. **Platforms:** `linux/amd64`, `linux/arm64`, `linux/arm/v7`, `linux/arm/v6`, `linux/386`, `linux/ppc64le`.

## Ports and `NET_BIND_SERVICE` (2026-12-19)
**Decision:** bind `53:53/tcp`, `53:53/udp`, `80:80/tcp`, and `3000:3000/tcp` using `cap_add: [NET_BIND_SERVICE]` instead of `network_mode: host`. **Why:** `ECO-3` forbids host networking; `NET_BIND_SERVICE` is the only capability Regulus allows so the container can bind privileged ports 53 and 80 without `privileged: true`. `publish` points to port `3000` so the **Open** button reaches the first-run setup wizard immediately after install.

## Open
- **Port 53 conflict with `systemd-resolved`:** on Debian/Ubuntu hosts running `systemd-resolved` on `127.0.0.53:53` or `0.0.0.0:53`, binding `53:53` may fail unless resolved is configured; to be verified in the `[Test]` issue.
- **Healthcheck:** not added yet; to be verified on a real container.
- **Italian texts** were written by an agent and need a native review.
