# Changelog of ntfy

One section per released version, newest first. The text under a version is what the release page and the store show. Nothing is released yet: `0.1.0-alpha.1` is the first draft.

## 0.1.0-alpha.1

First draft of the app, not tried on a real Docker yet.

- ntfy 2.38.3, the multi-architecture image `binwiederhier/ntfy` pinned by digest (amd64, arm64, armv6, armv7).
- One data volume for the message cache and the user database, owned by the app's own user.
- Listens on port 2586 and checks `/v1/health` every minute.
- A complete sheet for the store page (`catalog.yaml`) and three options for the store form (`settings.yaml`: public address, reverse proxy, sign-up).
- Nobody can read or publish a topic until a user exists (`auth-default-access: deny-all`): the first user is created by hand, see the README.
