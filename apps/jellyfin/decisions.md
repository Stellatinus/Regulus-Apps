# Decisions about Jellyfin

Decisions of this app's development. What concerns every app is in [`../../docs/decisions.md`](../../docs/decisions.md). Written on 2026-12-19 and **proposed** until the maintainer agrees (Stellatinus/Regulus#301, Regulus-Apps#46). Principles applied: `ECO-3` (Compose with `x-regulus`, image by digest, no host network, no devices, no host paths), `ECO-4` (the app declares, an administrator approves), `SEC-6` (no secret in manifest), `ENG-1` (nothing here ran).

## The image and digest (2026-12-19)
**Decision:** `jellyfin/jellyfin@sha256:fea863d0cd9ec445985d9c75fc6ed64e38a1d2766cf0c250a33d553f4fc1b771`, the multi-architecture index digest of tag `12.4`, fetched from Docker Hub on 2026-12-19. **Platforms:** `linux/amd64`, `linux/arm64`.

## Bridge networking, `resources` deferral, and no GPU device (2026-12-19)
**Decision:** publish only `8096:8096/tcp` on bridge networking (`network.lan`), use `{{ volume.media }}` (`role: data`) as a placeholder for `{{ resource.media }}`, and omit `devices:` (GPU). **Why:** `ECO-3` forbids `network_mode: host` (needed for DLNA/service discovery) and `devices:`. `regulus app check` currently refuses `x-regulus.resources` (`resource_not_yet`, `Stellatinus/Regulus#739`), and `AGENTS.md` requires keys not yet accepted by Regulus to stay out of `app.yaml` (the `resources.media` block is kept in a comment). Optional GPU resources are also an open design question in Regulus `docs/apps.md`. `backup` uses `consistency: stop` because Jellyfin stores its library and user state in SQLite databases under `/config`.

## Open
- **Optional GPU resource:** add when Regulus supports optional GPU resources (`docs/apps.md`).
- **Cache volume role:** `cache` uses `role: data` until Regulus supports a non-backed-up `cache` role (`docs/apps.md`).
- **Healthcheck (`curl`):** to be verified on a real container (`[Test]` issue).
- **Italian texts** were written by an agent and need a native review.
