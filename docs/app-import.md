# Importing an app from an upstream Compose file

**Status: built (`appctl import`, #19) and tested (#20), 2026-12-08; the design is Regulus-Apps#16. Changed 2026-12-09: #26 (a Markdown page, more hosts) and #27 (six more keys, permissions), below.** The tests run without network, with a fake registry. The real registry client was run **by hand**, read-only and anonymously, against **Docker Hub and `ghcr.io` only** (`REGISTRY_LIVE=1 go test -run TestRegistryLive`, and one real import of Uptime Kuma's Compose file at `1.23.16` that ended with the validator of Regulus accepting the manifest); **`quay.io` and `lscr.io` were not reached** (the network of the session did not allow them) and are covered by the fake and the endpoint table only. Nothing has run in CI yet, and no app made by it has been started. The rule behind it is the maintainer's: everything about *how an app is described* belongs to this repository, and an app such as ntfy is added by **pointing at the project's own Compose file**, not by writing the manifest from memory. The only app so far, [ntfy](../apps/ntfy/README.md), was written **by hand first** so the importer has something to be compared with ("ntfy, compared", below).

An import **never publishes anything**. It writes a draft that a person reviews in a pull request, and a list of **questions**: what the tool could not know. A guess that looks like an answer is worse than a question.

## What goes in

`appctl import [-id ID] [-o DIR] [-registry-timeout D] [-json] [-regulus BIN] [-block N] <url>`

- `<url>` is an **https** address of one Compose file **at a tag or a commit**, never a branch name (`https://raw.githubusercontent.com/<owner>/<repo>/<tag>/…`), **or of a Markdown page** that holds the file in a fenced block (below). The file is read and parsed; it is **never run**, and nothing it names is fetched except the registry's answer about an image (below).
- A file larger than 256 KiB (the limit of the manifest), a redirect to another host, more than one YAML document, and any `include:`, `extends:` or `env_file:` (a file we would have to fetch and trust) are refused. Aliases and anchors are expanded with a limit.
- `-id` is the app id; without it the Compose `name:` or the last part of the repository's name is proposed and asked (Q1). `-o DIR` is the apps directory (default `apps`): the draft goes to `DIR/<id>/`. `-registry-timeout` bounds each question to a registry (default 30 s). `-regulus BIN` also runs the validator of Regulus on the draft (see "The rules are not copied twice"). `-block N` picks the fenced block of a page (below).
- **Which address is a tag or a commit.** An address does not say what its ref is on every host, and asking the host needs a token, so the importer decides from the address alone and the rule is narrow. **GitHub:** only `raw.githubusercontent.com/<owner>/<repo>/<ref>/<path>` and `github.com/<owner>/<repo>/raw/<ref>/<path>` are understood (the ref may be written `refs/tags/<tag>`). **GitLab:** `gitlab.com/<group>/<repo>/-/raw/<ref>/<path>` (nested groups allowed), told apart the same way as GitHub's. **Codeberg:** `codeberg.org/<owner>/<repo>/raw/tag/<tag>/<path>` or `raw/commit/<commit>/<path>`; Forgejo **says in the address** what the ref is, so nothing is guessed there, and `raw/branch/` is refused. Any other host is refused. For the hosts that must be guessed: a ref of 40 or 64 hexadecimal digits is a commit; a ref that starts with a digit or with `v` and a digit and holds only letters, digits and `. _ + -` is a tag; every other ref (`main`, `latest`, `refs/heads/…`, an abbreviated commit) is refused as a branch name. A branch named like a version (`1.x`) passes as a tag on those hosts; that is the price of not asking the host, and the review sees the ref in the first line of the draft. The code comment of `tools/appctl/import_source.go` says the same.
- **A page, not a file (#26).** When the path ends in `.md`, `.markdown` or `.mdx` the importer reads the page and looks for **fenced blocks** (``` or `~~~`, up to three spaces of indent) whose language is empty, `yaml`, `yml`, `compose` or `docker-compose` and whose content has a top-level `services:` line. If exactly one block fits it is the file; if several fit the import **stops and lists them** (number and lines) and a person chooses with **`-block N`**; if none fits it stops. An unclosed fence ends the search. The block is parsed by the same code as a file, with the same limits, and the report says **which block and which lines** of the page were read, with the SHA-256 of the **whole page** so the page at that tag can be fetched and compared. `-block` on a file is an error.
## What comes out

1. **`apps/<id>/app.yaml`**, a draft: the services mapped as the table says, `x-regulus` with the `id`, a version `0.1.0-alpha.1`, a title that is the id and a description that is a `TODO` sentence, in English and in Italian (the importer has no repository description to read and never invents Italian, Q2), the volumes the mapping made, the secrets it recognised. **Not written** if anything is refused (exit 1).
2. **`apps/<id>/catalog.yaml`**: `upstream` from the repository's address, a `regulus` range left as `TODO` and a category left as `TODO`, so `appctl check` fails until a person chooses.
3. **A report** on standard output (Markdown, and the same as `-json`):

```
# Import of <id> from <url> (<ref>), <date>
## Images        every image: the tag read, the digest of its index, the platforms it lists, when it was read
## Mapped        what became what, one line each
## Dropped       what was left out because Regulus chooses it (container_name, version), one line each
## Refused       what stops the import (a draft is not written)
## Questions     numbered Q1…, each with where, the question, the options, and the default the draft took
## Written and checked   the files written and what `appctl check` (and the validator, with `-regulus`) say about them
```

The JSON has `source` (url, ref, the SHA-256 of the file, the time it was read), `images`, `mapped`, `dropped`, `refused` and `questions` (`id`, `service`, `key`, `text`, `options`, `default`). The pull request that adds the app pastes the report, which also satisfies `AGENTS.md` ("say in the pull request which tag the digest was taken from and when").

**Exit codes:** 0 a draft was written (questions may remain), 1 something was refused, 2 usage. The draft carries a `# imported from <url> at <ref>` comment on its first line, to be removed in the review.

## The mapping, one table

Every Compose element has **one** row. A key that is not in the table is a question or a refusal, never silently dropped.

| In the upstream file | In the draft | Question or refusal |
|---|---|---|
| `image: name:tag` (or no tag) | `name@sha256:<digest of the index>`; the tag and the time are in the report | **Q: which tag.** No tag, `latest`, a floating tag (`2`, `stable`) are asked: the highest SemVer tag is proposed. A digest already in the file is kept and checked |
| `build:` | — | **refused**: an app uses a published image |
| `command`, `entrypoint`, `working_dir`, `init`, `stop_signal`, `stop_grace_period`, `read_only`, `tmpfs`, `labels`, `hostname`, `extra_hosts`, `dns`, `ulimits`, `logging`, `platform`, `pull_policy` | kept as written | none (the keys Regulus accepts for a service) |
| `restart`, `healthcheck` | kept; **a missing `restart` becomes `unless-stopped`** | none |
| `user: "1000:1000"` or a placeholder | `"{{ app.uid }}:{{ app.gid }}"` | **Q: the image runs as root by default and the file asks for a user**; if the file names a fixed user other than a placeholder, asked (a fixed uid may own files in the image) |
| `ports: ["80:80"]` (short or long) | kept | **Q: host port.** The upstream host port is kept and asked: it may be taken, or below 1024 (Regulus#745). A `127.0.0.1:` bind address is kept and reported |
| named volume (`data:/var/lib/x`) | `"{{ volume.data }}:/var/lib/x"` and `x-regulus.volumes.data` | **Q: role** (`configuration`, `data`, `cache`); the default is `data`, because losing data is worse than backing up a cache |
| bind mount (`./x:/y`, `/srv/x:/y`) | `"{{ volume.<name> }}:/y"` with a volume made for it | **Q: is this a directory of the app's own, or of the machine?** The first is a volume. A directory of the machine (a media library) is a **resource**, which Regulus does not accept yet (Regulus#739): the import says so and writes a volume with a note |
| bind mount of `docker.sock`, `/var/run`, `/run`, `/proc`, `/sys`, `/dev` | — | **refused** |
| `environment` (map or list) → a **fixed value** | kept, written as a map | none |
| `environment` with `${VAR}` or `${VAR:-default}` | the default (or empty) as a fixed value, and a draft entry in `settings.yaml` | **Q: setting candidate.** It is listed as a *possible setting* and written to a draft `settings.yaml` (`format: 1`, `target.env`, `level: basic`, `TODO` label and help, `type: secret` for secret-like names) |
| `environment` with a name that looks like a secret (`PASSWORD`, `SECRET`, `TOKEN`, `API_KEY`, `PRIVATE_KEY`, `CREDENTIAL`) and a value | `"{{ secret.<name> }}"` and `x-regulus.secrets.<name>: { generate: 32 }` | **Q: generated or typed?** The default is generated; a typed secret (`prompt`) is not accepted by Regulus yet (Regulus#760, the issue about one set of rules). **The value in the file is never copied**, not even to the report |
| `depends_on`, `networks` (a name only), `profiles`, `expose` | kept | none; `depends_on` on a service that is not in the file is refused |
| `networks` with `driver`, `external`, `ipam` | — | **refused**: networks between apps are made by Regulus (Regulus#744) |
| `tty`, `stdin_open` | kept as written when `true` or `false` | a value that is not a boolean is **refused** |
| `mem_limit`, `mem_reservation`, `cpus`, `pids_limit` | kept as written when the value has the shape Compose reads (a size such as `512m` or bytes, a positive number of cpus, a positive count or `-1`) | **Q: limits**, once per service: *as upstream, remove, other* (a limit that suits the author's machine may not suit the administrator's); a value of another shape is **refused** |
| `deploy.resources.limits` | not written (the key `limits` is refused by Regulus today, Regulus#760); the numbers are in a comment | **Q: limits** |
| `cap_add: [NET_BIND_SERVICE]` | kept | none; any other capability is **refused** |
| `cap_drop`, `security_opt: [no-new-privileges]` | kept | none |
| `container_name`, `version` (top level) | dropped, and reported | none: Regulus chooses names |
| `privileged`, `devices`, `network_mode: host\|service:…`, `pid`, `ipc`, `uts`, `userns_mode`, `cgroup`, `cgroup_parent`, `sysctls`, `runtime`, `group_add`, `volumes_from`, `configs`, Compose `secrets` | — | **refused** |
| `x-…` keys of the upstream file | dropped, and reported | none |
| any other key | — | **refused**, naming it (a new Compose key must never let something through by being new) |

**Services.** Every service of the file is mapped and every image gets its own digest, so a database sidecar is covered. A service with `profiles` is kept and asked (Q: is it part of the app).

**Title, description, icon, category.** The draft's title is the id, its description is `TODO: one sentence about <id>` in English and in Italian, there is no icon, and the category is `TODO`: the importer reads no description of the repository (the host's API is not used) and the Italian text is **never invented**; a person writes both (Q2).

### What the code does where the table is silent

Written down while building #19; each is a refinement of a row, not a new row, and each is reported.

- **Tags.** A tag of three numbers (`1.34.3`, `v2.38.3`, `17.2.1-alpine`) is a version and is kept without a question and without listing the tags. No tag, `latest`, a word (`stable`) or fewer than three numbers (`2`, `14`, `14.19`, `14-alpine`) is asked, and the proposal is the **highest version with at least two numbers among the tags that start with the file's numbers and end with its suffix**: `postgres:14` proposes `14.x`, never a new major, and `postgres:14-alpine` proposes a `14.x-alpine`. With no tag or `latest`, the highest of all the tags without a suffix. If nothing fits, the file's own tag is read and asked. At the same version the tag without a `v` wins.
- **Secrets.** The names are the ones the validator of Regulus refuses with a value (`PASSWORD`, `PASSWD`, `SECRET`, `TOKEN`, `API_KEY`, `PRIVATE_KEY`, `CREDENTIAL`, in any case): the design's list had no `PASSWD`, which the validator has. A value that is a variable (`${VAULTWARDEN_ADMIN_TOKEN}`) is a secret too, and its default, if any, is never copied. **Two variables with the same value become one secret** (the password Gitea and PostgreSQL must share), found by comparing a hash kept in memory. A secret name that ends in `_FILE` is refused. **Not detected:** a secret that is not in `environment` (in a `command`, a label, a healthcheck).
- **Variables.** `${V}`, `${V:-d}` and `${V-d}` are read, in every key that is kept: the default (or nothing) is written and the variable is asked as a possible setting; `$$` stays `$$`. Any other form (`${V:?error}`, `${V:+x}`) is refused. A bare `KEY` in a list (taken from the machine) is not written and is asked.
- **Networks.** `external: false` alone on a top-level network is Compose's default: it is dropped, reported, and the network stays as a name (Gitea's file has it, and the validator refuses the key, not its value). Any other key of a network is refused.
- **The machine's time zone.** A bind mount of `/etc/localtime` or `/etc/timezone` is dropped and asked (set `TZ`, or leave UTC); a single file cannot be mounted (Regulus#739).
- **Mounts.** Only `ro` and `rw` are accepted as options (`rslave`, `z` and the rest are refused); the long syntax is read for `type`, `source`, `target` and `read_only` only; a volume with no name is refused. A volume made for a bind mount is named after the last part of its source, or the one before it when that is the service's own name (`/var/cache/ntfy` of `ntfy` is `cache`); a name that is taken gets `-2`.
- **`network_mode: none`** is kept (the validator accepts it) and **`privileged: false`** is dropped and reported; every other `network_mode` and `privileged: true` are refused.
- **Keys the validator accepts**: the six that had no row (`tty`, `stdin_open`, `mem_limit`, `cpus`, `mem_reservation`, `pids_limit`) have one since #27 (table above).
- **Permissions (changed by #27).** When a port is published **on every address** of the machine (no bind address, `0.0.0.0`, or any address but loopback) the draft **writes `permissions: [network.lan]`** and asks one question to confirm it (default `network.lan`, the other option `none`). A port bound only to `127.0.0.1`, `::1` or `localhost`, and a container port with no host port, asks for nothing. **Why the default changed:** a published port is reachable from the LAN by definition, so a manifest that omits the permission says something untrue; the hand-written ntfy has it; and the permission is only a **request**, which the administrator approves at install, so writing it decides nothing for them. A person who reads the question can still remove it.
- **An app that exists.** With `-id` of a directory that has an `app.yaml`, nothing is written and the report holds a line diff of the draft against it. A refused import never calls the registry.

### The images

For each image the importer asks the **registry** (Docker Hub, `ghcr.io`, `lscr.io`, `quay.io`; others are a refusal, not a guess) for the manifest of the tag with `Accept` for an OCI index and a Docker manifest list, and takes the **digest of the index** from `Docker-Content-Digest`. It prefers the index because every machine then pulls its own architecture; for an image with a single manifest it takes that. The report lists the platforms. **Not checked:** that the image is the one the project built (no signature or provenance of an image is verified), that the digest still exists tomorrow, that the image runs.

A new version of an app is a new release even when only the digest changed (`README.md`); the importer is also how that digest is found again, with `-id` of an app that exists and the new tag, and it prints a diff against the manifest in the repository instead of writing.

## The rules are not copied twice

The importer must not carry a copy of what a manifest may contain. After writing a draft it **runs the same check CI runs**. That is `appctl check -regulus BIN`: the manifest rules are the validator of Regulus (`regulus app check`, Regulus-Apps#21), so the importer runs it on the draft and does not carry them. The mapping above is only what turns *a Compose file* into *a manifest*; what a manifest may contain stays in one place.

## What is derived, and where it goes

The import derives from the upstream file: the **images**, the **published ports**, the **volumes** with their roles, the **secrets**, the **requirements** (every app requires the container runtime) and the **possible settings**. The first four are in the manifest, and the index already lists the images and the permissions. For `catalog.yaml`, the importer derives `upstream`, `sheet.links.home` and `sheet.links.source` from the repository address, and `requirements.architectures` from the platforms of the image index; it drafts `sheet` (no screenshots), `internet` and `access` with `TODO` texts in both languages and never invents text or addresses (#36). When the upstream file has `${VAR:-default}`, `${VAR}`, or bare `environment` variable candidates, the importer also writes a draft **`settings.yaml`** (`format: 1`, one setting per variable with `target.env`, `level: basic`, `default` when present, `required: true` when absent, `type: secret` with `secret: typed` and no default for secret-like names, and `TODO` labels and help so `appctl check` fails until a person writes both languages; #35). Apps with no candidates get no `settings.yaml`.

## ntfy, compared

The upstream example is "docker-compose with non-root user and healthchecks enabled" in `docs/install.md` of ntfy at `v2.38.3` (the fenced block at lines 399 to 422, kept in `tools/appctl/testdata/import/ntfy/upstream.yml` with its address, commit and the date it was read). The test `TestImportNtfyComparedWithTheHandWrittenManifest` imports it with a fake registry and compares the draft with the hand-written [`apps/ntfy/app.yaml`](../apps/ntfy/app.yaml) key by key (the digest aside, because the fake registry's is not real). **Every difference is below or the test fails**, and each is a decision in [`apps/ntfy/decisions.md`](../apps/ntfy/decisions.md) or a limit of the importer. This table is what the code does today, not what the design guessed: the first version of this section expected a question about a missing `server.yml`, which the importer cannot ask (it does not look inside the image), and did not expect `permissions`.

| Element | Upstream | Importer (the draft) | Hand-written | Why they differ |
|---|---|---|---|---|
| image | `binwiederhier/ntfy` (no tag) | asks which tag, proposes the highest version, `v2.38.3`, pins its index digest | `…@sha256:874299b2…` | **same result**: the real Docker Hub answers `874299b2…` for `v2.38.3` (read by hand on 2026-12-08, `TestRegistryLive`); the test uses a fake digest |
| `container_name: ntfy` | yes | dropped, reported | absent | same |
| `command: [serve]` | yes | kept | kept | same |
| `environment: [TZ=UTC]` | optional | `TZ: UTC` as a fixed value | **absent**: no `TZ` | the hand-written one leaves the time zone to the container; the importer copies what the file says. A question for the review: fixed, or the machine's |
| `user: UID:GID` | placeholder | `"{{ app.uid }}:{{ app.gid }}"`, with a question | same | same |
| `/var/cache/ntfy:/var/cache/ntfy` | bind mount | `{{ volume.cache }}` at `/var/cache/ntfy`, two questions (own or machine, role), `data` proposed | **one volume `data` at `/var/lib/ntfy`** | the hand-written one moves the cache and the user database to one place and tells ntfy through `NTFY_CACHE_FILE` and `NTFY_AUTH_FILE`; the importer cannot know the program's options |
| `/etc/ntfy:/etc/ntfy` | bind mount of a config directory | `{{ volume.etc }}` at `/etc/ntfy`, the same two questions | **absent** | the hand-written one uses `NTFY_*` variables and no file; the importer sees only a mounted directory and does not know the image has no `server.yml` there. Which of the two is right is the review's, and #17's |
| `x-regulus.volumes` | none | `cache` and `etc`, both `data` | `data` | follows the two rows above |
| `ports: [80:80]` | host 80 | kept, question **host port** (below 1024) | `2586:2586` and `NTFY_LISTEN_HTTP=:2586` | a non-root user and a privileged port; the importer does not know that ntfy can listen elsewhere |
| `NTFY_*` variables | not in the file | not present | `NTFY_LISTEN_HTTP`, `NTFY_CACHE_FILE`, `NTFY_AUTH_FILE`, `NTFY_AUTH_DEFAULT_ACCESS` | decisions of `apps/ntfy/decisions.md` (port, one data directory, the closed default); an importer cannot invent them. They are why a **review** of every draft stays |
| health check | `wget … localhost:80/v1/health` | kept | the same with port 2586 | follows the port |
| `restart: unless-stopped`, `init: true` | yes | kept | kept | same |
| `permissions` | not in the file | `[network.lan]` (a port is published on every address), with a question to confirm | `[network.lan]` | **same result since #27**; before it the importer wrote none |
| title, `description` | the repository's | the id and a `TODO` sentence in `en` and `it` | real text in both | the importer reads no description and never invents Italian (Q2) |
| `publish`, `limits`, `backup` | not in the file | not present (a comment for limits, if the file has them) | declared in `x-regulus` | the importer cannot guess the reverse proxy host, resource limits or SQLite backup consistency; Regulus#760 added support for all three |
| `catalog.yaml` | the repository's page | `regulus: TODO`, `category: TODO`, `suggested: false`, `upstream: https://github.com/binwiederhier/ntfy` | `>=0.7.0-beta.4`, `tools`, `suggested: true`, `upstream: https://ntfy.sh` | a person chooses the range, the category and whether it is suggested; the importer knows only the repository's address, not the project's own page |

What the table says about the importer: it gets the **shape** right (an image, a command, a user, a port, a health check, the volumes it can see) and cannot decide **what the program needs to be safe and useful** (the closed default, the one data volume, the port, the time zone). Those are the questions, and a person's review. That is the intended division, and the reason an import is a draft.

## What the tests of #20 found

- **Not one of the three upstream "files" is a file** (resolved by #26: the importer now reads the page and its fenced block; the tests wrap each fixture in a page and import it through `-block`'s default). ntfy's example is a fenced block of `docs/install.md`, Gitea's is a diff in a documentation page (Basics plus a PostgreSQL diff; the fixture is the diff applied by a script, with the page's `@version@` replaced by `1.22.6`), and Vaultwarden's is a block of a wiki page. The importer reads **a Compose file at an address**; the tests hand it the block under the page's address. For a real import a person would copy the block to a file at a tag in a repository they control, or the importer would have to read a fenced block of a Markdown page (open, below). `testdata/import/*/upstream.yml` say which is which.
- **A wiki cannot be imported at a commit.** `raw.githubusercontent.com` serves a wiki only at its HEAD, with no commit in the path (both forms tried, 404), so the importer has no address it accepts for Vaultwarden's example; the test uses an address that mirrors the wiki repository at its commit and says so in the fixture.
- **Gitea's file made two rules necessary**: `external: false` on a network (the design refused every `external`) and the machine's time-zone files. Both are in "What the code does where the table is silent".
- **Netdata's real example is refused whole** for what it should be (`pid` and `network_mode: host`, `SYS_ADMIN`, `SYS_PTRACE`, `apparmor:unconfined`, the Docker socket, `/proc`, `/sys`, `/run`, the option `rslave`), and no file is written. A synthetic file, labelled as such, covers `privileged`, `build`, `devices`, `env_file`, `extends` and an unknown key, which no real file in the tests has all together.
- **What stayed unverified:** that the drafts are right (they are drafts), that any of the images runs, that `quay.io` and `lscr.io` answer as the code expects, and the whole of what `docs/verified-systems.md` and #81 list.

## What is decided, and what is open

Decided (and in [`decisions.md`](decisions.md)): the importer is in `appctl` here and not in Regulus; it only reads and never runs; the digest is the index's; a question is better than a default that hides a choice; a key it does not know is refused; a secret's value is never copied. **Decided on 2026-12-09 (proposed, Regulus-Apps#26 and #27):** the importer **reads a fenced block of a Markdown page** at a tag (every example the tests used is one); GitHub, GitLab and Codeberg are read (the other hosts are refused: no guessing where a ref cannot be told); a branch named like a version stays accepted as a tag on GitHub and GitLab; the six keys have rows; a LAN-published port writes `network.lan`. **Still open:** a **wiki** cannot be addressed at a commit (GitHub serves it at its HEAD only), so a wiki example is imported by putting the block in a file or page at a tag; which registries are allowed beyond the four; whether the import should also read a project's own `.env.example`; how a Compose file with several `profiles` is split; whether the importer should **draft `settings.yaml`** from the `${VAR:-default}` candidates and a draft **sheet** for `catalog.yaml` ([phase-2.md](phase-2.md)); and whether `-id` of an existing app should open the pull request that updates its digest (it must not: a person reviews it).

Implementation: #19 (the command), #20 (tests on ntfy, two more upstream files and a file that must be refused), #21 (one set of rules). Related: Regulus-Apps#17 (settings), Regulus#760, Regulus#761 (a first-run step, the ntfy's first user).
