# ntfy

[ntfy](https://ntfy.sh) is a small server that sends push notifications to a phone or a computer from a plain HTTP request (`curl -d "backup done" ntfy.example/mytopic`). Regulus can use it as a channel for its alerts (Settings, Notifications; Regulus `docs/notifications.md`), and this app runs the server itself, so the notifications do not go through a server you do not run.

**State: draft, `0.1.0-alpha.1`, not released and not tried on a real machine.** The manifest passes `appctl check` and the validator of Regulus (`internal/apps`, run on this file on 2026-12-06); it has never been started in a container. See [decisions.md](decisions.md) for why each line is the way it is and what is open.

## What it asks for

| | |
|---|---|
| Image | `binwiederhier/ntfy`, tag `v2.38.3`, pinned by the digest of its multi-architecture index (read from Docker Hub on 2026-12-06) |
| Port | `2586` (the container listens on 2586, not 80, so it needs no privileged port as a non-root user) |
| Volume | `data` (role `data`): `cache.db` (messages kept for phones that are offline) and `user.db` (users, tokens, access rules) |
| Runs as | its own user, `{{ app.uid }}`; the image itself runs as root |
| Network | the LAN (`network.lan`) |
| Secrets | none: the manifest holds no password, token or topic |

It has no resource (no directory of the machine), no GPU, no capability and no host path.

## Configuration

The upstream project reads `server.yml`, and every option of it is also an `NTFY_*` environment variable, so this app has **no config file**. What is set:

| Variable | Value | Why |
|---|---|---|
| `NTFY_LISTEN_HTTP` | `:2586` | the port of ntfy's own reverse-proxy examples; no privileged port |
| `NTFY_CACHE_FILE` | `/var/lib/ntfy/cache.db` | the message cache, so messages survive a restart |
| `NTFY_AUTH_FILE` | `/var/lib/ntfy/user.db` | turns on users and access rules |
| `NTFY_AUTH_DEFAULT_ACCESS` | `deny-all` | nobody reads or writes a topic without a user |

What the administrator will be able to set from the store form once Regulus draws it (Regulus#746) is in [`settings.yaml`](settings.yaml): the public address (`NTFY_BASE_URL`), a reverse proxy (`NTFY_BEHIND_PROXY`) and sign-up (`NTFY_ENABLE_SIGNUP`). Their defaults are ntfy's own, so an installation that does not read the file behaves the same. The store page is drawn from [`catalog.yaml`](catalog.yaml) (the sheet: description, links, interfaces, what it needs).

What is **not** set yet: the public address (`NTFY_BASE_URL`, needed for attachments, e-mail and the web app's links), attachments, a reverse proxy (`NTFY_BEHIND_PROXY`), and e-mail, Firebase and web push.

## The first user

With `deny-all` the server answers `403` to everyone until a user exists, and the manifest cannot create one: ntfy takes a bcrypt hash, which Regulus cannot generate, and the dashboard has no way to run a command in an app. Until that is designed (the issue "an app that needs a first-run step", linked from [decisions.md](decisions.md)), create the first administrator by hand on the machine that runs the app. Regulus starts the Compose project `regulus-ntfy`, so the container should be called `regulus-ntfy-ntfy-1` (**not verified**: check with `docker ps`):

```bash
docker exec -it regulus-ntfy-ntfy-1 ntfy user add --role=admin admin
```

It asks for the password. Then make a token for the ntfy channel of Regulus:

```bash
docker exec -it regulus-ntfy-ntfy-1 ntfy token add admin
```

## How to try it

On a machine with Docker, once the apps of Regulus are released: **Apps**, **ntfy**, install, wait for *healthy*, create the first user as above, then in **Settings, Notifications** add an ntfy channel whose server is the address of this app (https if it is reachable from outside) and press the test. The checks are in the `[Test]` issue of this app.

Without Regulus, only to look at it: `docker run --rm -p 2586:2586 -e NTFY_LISTEN_HTTP=:2586 binwiederhier/ntfy:v2.38.3 serve`, then `curl localhost:2586/v1/health`.

## Updating

A new version of the app is a new release, even when only the digest changed. The digest is taken from the registry by hand for now; `appctl import` (Regulus-Apps#16, `docs/app-import.md`) is meant to do it. Never move a tag by hand: the manifest pins what was reviewed.
