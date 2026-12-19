# Decisions about Sonarr

Decisions of this app's development. What concerns every app is in [`../../docs/decisions.md`](../../docs/decisions.md). Written on 2026-12-19 and **proposed** until the maintainer agrees (Stellatinus/Regulus#301, Regulus-Apps#45). Principles applied: `ECO-3` (Compose with `x-regulus`, image by digest, no host paths), `ECO-4` (the app declares, an administrator approves), `SEC-6` (no secret in manifest), `ENG-1` (nothing here ran).

## The image and digest (2026-12-19)
**Decision:** `lscr.io/linuxserver/sonarr@sha256:cc6192b35a9e29b784f7ea5f5d0aed048efbecc31289283c502814c51cb56ec7`, the multi-architecture index digest of tag `4.0.20.3014-ls10`, fetched from `ghcr.io/linuxserver/sonarr` on 2026-12-19. **Platforms:** `linux/amd64`, `linux/arm64`.

## Shared media and downloads (`resources` deferral, 2026-12-19)
**Decision:** use `{{ volume.tv }}` and `{{ volume.downloads }}` (`role: data`) as placeholders for `{{ resource.tv }}` and `{{ resource.downloads }}`. **Why:** `regulus app check` currently refuses `x-regulus.resources` (`resource_not_yet`, `Stellatinus/Regulus#739`), and `AGENTS.md` requires keys not yet accepted by Regulus to stay out of `app.yaml` (the `resources` block is kept in a comment). Once `resources` is supported, Sonarr, Radarr, and Jellyfin can share the same host media/downloads directories. `backup` uses `consistency: stop` because Sonarr stores its state in SQLite (`sonarr.db`).

## Open
- **Shared folders (`resources`):** move `tv` and `downloads` to `x-regulus.resources` once Regulus#739 lands.
- **Healthcheck (`curl`):** to be verified on a real container (`[Test]` issue).
- **Italian texts** were written by an agent and need a native review.
