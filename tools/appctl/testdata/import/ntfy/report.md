# Import of ntfy from https://raw.githubusercontent.com/binwiederhier/ntfy/v2.38.3/docs/install.md (v2.38.3), 2026-12-08

The page: tag v2.38.3, SHA-256 1c7a5ff07f76ad80b3c88df441e7bb6b2d1fc6a6beedfa24f976f0cbc594ead8, read at 2026-12-08T10:00:00Z. The Compose file is block 1, lines 6-35 of the page.

## Images

| Service | In the file | Tag read | Digest of the index | Platforms | Read at |
|---|---|---|---|---|---|
| ntfy | `binwiederhier/ntfy` | v2.38.3 | `sha256:03c6bc4476b9d5c12bca548a863307872bd97970d2f11686fc7007e989ac9069` | linux/amd64, linux/arm64 | 2026-12-08T10:00:00Z |

## Mapped

- `ntfy` `command`: kept as written
- `ntfy` `environment.TZ`: kept as a fixed value
- `ntfy` `user`: became {{ app.uid }}:{{ app.gid }}
- `ntfy` `volumes`: bind mount /var/cache/ntfy at /var/cache/ntfy became {{ volume.cache }}
- `ntfy` `volumes`: bind mount /etc/ntfy at /etc/ntfy became {{ volume.etc }}
- `ntfy` `ports`: kept: 80:80
- `ntfy` `healthcheck`: kept as written
- `ntfy` `restart`: kept as written
- `ntfy` `init`: kept as written
- `ntfy` `image`: binwiederhier/ntfy became binwiederhier/ntfy@sha256:03c6bc4476b9d5c12bca548a863307872bd97970d2f11686fc7007e989ac9069 (the index of the tag v2.38.3)

## Dropped

- `ntfy` `container_name`: ntfy: Regulus chooses the names of the containers

## Refused

none

## Questions

**Q1** (id) The app id: no -id was given, so the repository's name ntfy was proposed. It is the directory, the Compose project name and the id in the index.
Options: ntfy; another (use -id). Default taken: ntfy.

**Q2** (ntfy user) The image runs as root by default and the file asks for a user (a placeholder, UID:GID). Regulus gives the app its own user and owns the volumes with it. Check that the program works as a non-root user.
Options: the app's own user; keep as written. Default taken: the app's own user.

**Q3** (ntfy volumes) Is /var/cache/ntfy a directory of the app's own, or of the machine (a media library, say)? The first is a volume. A directory of the machine is a resource, which Regulus does not accept yet (Regulus#739); the draft writes a volume either way.
Options: the app's own (volume); of the machine (resource, not accepted yet). Default taken: the app's own (volume).

**Q4** (ntfy x-regulus.volumes.cache) Role of the volume cache (from /var/cache/ntfy): configuration and data are backed up, a cache is not. The default is data: losing data is worse than backing up a cache.
Options: configuration; data; cache. Default taken: data.

**Q5** (ntfy volumes) Is /etc/ntfy a directory of the app's own, or of the machine (a media library, say)? The first is a volume. A directory of the machine is a resource, which Regulus does not accept yet (Regulus#739); the draft writes a volume either way.
Options: the app's own (volume); of the machine (resource, not accepted yet). Default taken: the app's own (volume).

**Q6** (ntfy x-regulus.volumes.etc) Role of the volume etc (from /etc/ntfy): configuration and data are backed up, a cache is not. The default is data: losing data is worse than backing up a cache.
Options: configuration; data; cache. Default taken: data.

**Q7** (ntfy ports) Host port of 80:80: the upstream host port 80 is kept; it may be taken by another app, or the machine's service (Regulus#745). It is below 1024: a non-root user cannot bind it unless the runtime allows it (Regulus#745).
Options: keep 80; another port. Default taken: keep 80.

**Q8** (ntfy image) Which tag? The file names no tag, so it means latest, which moves. The highest version found at the registry, v2.38.3, was pinned.
Options: v2.38.3. Default taken: v2.38.3.

**Q9** (x-regulus.description) Title and description: the draft has the id as the title and a TODO as the description, in English and in Italian. A person who speaks Italian must write the Italian text; the importer never invents it.
Default taken: TODO.

**Q10** (x-regulus.permissions) The draft asks for the permission network.lan, because a port is published on every address of the machine. It is a request: the administrator approves it at install. Remove it if the port is only meant for the machine itself.
Options: network.lan; none. Default taken: network.lan.

## Written and checked

- wrote apps/ntfy/app.yaml
- wrote apps/ntfy/catalog.yaml
- check: apps/ntfy: catalog.yaml: regulus: "TODO" needs an operator: >=, >, <=, < or =
- check: apps/ntfy: README.md is missing
- check: apps/ntfy: CHANGELOG.md is missing
- check: apps/ntfy: decisions.md is missing
- check: the manifest rules were NOT checked (no -regulus): they are the validator of Regulus, `regulus app check`

