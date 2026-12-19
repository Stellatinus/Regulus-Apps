# Decisions about Trilium Notes

Decisions of this app's development. What concerns every app is in [`../../docs/decisions.md`](../../docs/decisions.md). Written by an agent on 2026-12-15 and **proposed** until the maintainer agrees (Stellatinus/Regulus#301, Regulus-Apps#5). Principles applied: ECO-3 (Compose with `x-regulus`, image by digest, no host path), ECO-4 (the app declares, an administrator approves), SEC-6 (no secret in the manifest), ENG-1 (nothing here ran).

## The image and who publishes it (2026-12-15)
**Decision:** `triliumnext/trilium`, the image of the TriliumNext project. Its labels say `org.opencontainers.image.source=https://github.com/TriliumNext/Trilium`, licence `AGPL-3.0`, and the same index digest answers on Docker Hub and on `ghcr.io`. **Digest:** `sha256:a023f1a6…7bce`, the multi-architecture index that the tag `v0.108.1` (and `latest`) pointed to on 2026-12-15, read from Docker Hub's registry API. It lists linux amd64, arm64 and arm (v7 and v8 entries). **Not checked:** that the image is the one the project built (no signature or provenance was verified); the image was not run. **Consequence:** an update is a new version of this app, even when only the digest changes.

## What was read from the image and what was not (2026-12-15)
Read from the image's configuration: exposed port `8080/tcp`; entrypoint `docker-entrypoint.sh`, command `sh ./start-docker.sh`; a health check (`su-exec node node /usr/src/app/docker_healthcheck.cjs`); no `USER`, no `VOLUME`. **Not read** (the layers could not be fetched from this network): the entrypoint script, the default data directory and whether it accepts a user other than root.

## Open
- **Data directory and user:** the manifest sets `TRILIUM_DATA_DIR=/data` and `user: {{ app.uid }}:{{ app.gid }}`. Both come from the project's documentation as remembered, **not read in this session**, and the image starts as root and drops to `node` with `su-exec`, so starting it as another user may fail. The `[Test]` issue decides; if it fails, the alternative is to keep root-then-drop and own the volume for uid 1000, which is a question for Regulus (#288).
- **Trademark/licence:** AGPL-3.0 software; Regulus lists and describes it and ships no copy. No logo or screenshot is used (the maintainer points at the ones to show, `docs/app-sheet.md`).
- **`publish`, `limits`, and `backup`:** originally kept in a comment until Regulus#760; now declared in `app.yaml` (`publish: { host: trilium, port: 8080, path: / }`, `limits: { memory: 512MiB, cpus: 1.0 }`, `backup: { consistency: stop }`). Principles applied: `ECO-3`, `ECO-4`.
- **Sync clients over HTTPS** need the reverse proxy manager (Regulus#296).
- **Italian texts** were written by an agent and need a native review.
