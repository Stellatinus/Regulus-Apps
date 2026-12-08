# Decisions about ntfy

Decisions of this app's development. What concerns every app is in [`../../docs/decisions.md`](../../docs/decisions.md). Each entry says what was decided, why, and what follows. Written by an agent on 2026-12-06 and **proposed** until the maintainer agrees; the choice of the first app (ntfy first) is the maintainer's.

## It is written by hand first, to be compared with the import (2026-12-06)
**Decision:** the manifest was written by hand from the upstream Docker instructions (`docs/install.md` at `v2.38.3`) and not generated. **Why:** Regulus-Apps#16 asks for `appctl import` to be tried on ntfy "and compared with the hand-written manifest"; the comparison needs the hand-written one first, and the importer is designed in [`../../docs/app-import.md`](../../docs/app-import.md) before it is written. **Consequence:** when the importer exists, its output for ntfy is diffed against this file and every difference is either a bug of the importer or a decision recorded here.

## Configuration through `NTFY_*` variables, no config file (2026-12-06)
**Decision:** the four options that are set are environment variables; there is no `server.yml`. **Why:** ntfy reads every option of `server.yml` from an `NTFY_*` variable (documented in its `config.md`), and an app has no way to render a file yet (the settings and config-file question is Regulus-Apps#17). A file mounted from the host is refused (no host path). **Consequence:** nothing to render or to keep after a hand edit. **Not verified:** that the variables behave as documented in this image, because it was not run.

## Port 2586 inside and outside (2026-12-06)
**Decision:** `NTFY_LISTEN_HTTP=:2586` and `ports: ["2586:2586"]`, not 80. **Why:** the image runs as root and listens on 80 by default; the app runs as its own user, and a non-root process binding a port below 1024 works only where the runtime lowers `ip_unprivileged_port_start` (recent Docker does, other setups do not), while `NET_BIND_SERVICE` would add a capability for nothing. 2586 is the port ntfy's own documentation uses behind a reverse proxy. **Consequence:** the published port is fixed; conflicts and assignment are Regulus#745. A user who wants port 80 uses the reverse proxy manager, not this app.

## The server starts closed: `deny-all` (2026-12-06, proposed)
**Decision:** `NTFY_AUTH_FILE` is set and `NTFY_AUTH_DEFAULT_ACCESS` is `deny-all`. **Why:** the upstream default is read-write for everybody; on a LAN that lets any device publish to and read any topic, and the topic of a Regulus ntfy channel is a secret that only means something when the server checks who asks (Regulus `docs/notifications.md`, "The relay and ntfy"). **Cost, stated plainly:** a fresh install answers 403 to everybody and the first user must be created with `docker exec` (README, "The first user"), which the dashboard cannot do. **Rejected:** `read-write` (open by default); a user in `NTFY_AUTH_USERS` (needs a bcrypt hash that Regulus cannot generate, and a hash in the file is a secret in a file); a token in `NTFY_AUTH_TOKENS` (a format Regulus' `generate` cannot make). **Open:** the maintainer may prefer an open default for a first alpha; it is one line. The real fix is a first-run step an app can declare (a command run once after install, with a generated or typed secret), which is a question for Regulus.

## Image: the index digest of the tag `v2.38.3` (2026-12-06)
**Decision:** `binwiederhier/ntfy@sha256:874299b2…6ea51`, the digest of the multi-architecture manifest list that the tag `v2.38.3` (and `latest`) pointed to on 2026-12-06, read from Docker Hub's registry API. The four per-architecture manifests it lists are amd64, arm64, armv6 and armv7. **Why:** the digest of the list lets each machine pull its own architecture, and the index has one package for all of them (`../../docs/decisions.md`). **Not checked:** that the image is the one the project built (no signature or provenance of the image was verified), and the image was not run. **Consequence:** an update is a new release (a new version of this app) even when only the digest changes.

## What the manifest leaves out, and why (2026-12-06)
- **`publish`, `limits`, `backup`:** the three are in the design (`docs/apps.md` in Regulus) but the validator in Regulus (`internal/apps`) refuses an app that has any of them today (see the issue about it, linked from [`../../docs/decisions.md`](../../docs/decisions.md)). `AGENTS.md`: keys Regulus has not accepted stay out of `app.yaml`. They are in a comment of the file with the values meant: reverse proxy at host `ntfy`, 256 MiB and one CPU, and `backup: stop` (both databases are SQLite, so the safe way is to stop the app).
- **`NTFY_BASE_URL`, attachments, behind-proxy:** need a setting the administrator types (Regulus-Apps#17). Without a base URL ntfy still works for plain messages; attachments and some links of the web app do not.
- **`requires`:** Regulus adds the container runtime to every app, so it is not written.
- **A health check on port 2586:** copied from upstream (`wget` on `/v1/health`, `"healthy": true`), with the port changed. The image is Alpine-based, so `wget` is there; **not run**.
- **`TZ` and `permissions` (the importer's draft has the first and not the second, 2026-12-08):** upstream's example sets `TZ=UTC` as optional and the manifest does not, so the container keeps its own time zone; a fixed `UTC` or the machine's zone is a choice for the review (settings are Regulus-Apps#17). `permissions: [network.lan]` is written because the app publishes a port for phones on the local network; the importer writes none and asks, since a permission is a grant (`docs/app-import.md`, "ntfy, compared").
- **`regulus` range:** is in `catalog.yaml`, not in the manifest, because Regulus refuses the key (`../../docs/decisions.md`).

## Open
- A first-run step (the first user), and whether the dashboard should show the app's own address.
- The Regulus versions it works with (`catalog.yaml`): a guess until the first release with the apps exists.
- Everything runtime: the container never started; see the `[Test]` issue of this app.
