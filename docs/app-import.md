# Importing an app from an upstream Compose file

**Status: design (Regulus-Apps#16), 2026-12-06. Nothing of it is built.** The command is #19, its tests are #20. The rule behind it is the maintainer's: everything about *how an app is described* belongs to this repository, and an app such as ntfy is added by **pointing at the project's own Compose file**, not by writing the manifest from memory. The only app so far, [ntfy](../apps/ntfy/README.md), was written **by hand first** so the importer has something to be compared with ("ntfy, compared", below).

An import **never publishes anything**. It writes a draft that a person reviews in a pull request, and a list of **questions**: what the tool could not know. A guess that looks like an answer is worse than a question.

## What goes in

`appctl import [-id ID] [-o DIR] [-json] <url>`

- `<url>` is an **https** address of one Compose file **at a tag or a commit**, never a branch name (`https://raw.githubusercontent.com/<owner>/<repo>/<tag>/…`). The file is read and parsed; it is **never run**, and nothing it names is fetched except the registry's answer about an image (below).
- A file larger than 256 KiB (the limit of the manifest), a redirect to another host, more than one YAML document, and any `include:`, `extends:` or `env_file:` (a file we would have to fetch and trust) are refused. Aliases and anchors are expanded with a limit.
- `-id` is the app id; without it the Compose `name:` or the last part of the repository's name is proposed and asked (Q1).

## What comes out

1. **`apps/<id>/app.yaml`**, a draft: the services mapped as the table says, `x-regulus` with the `id`, a version `0.1.0-alpha.1`, the English title and description from the file's comments or the repository (to be confirmed, Q2), the volumes the mapping made, the secrets it recognised. **Not written** if anything is refused (exit 1).
2. **`apps/<id>/catalog.yaml`**: `upstream` from the repository's address, a `regulus` range left as `TODO` and a category left as `TODO`, so `appctl check` fails until a person chooses.
3. **A report** on standard output (Markdown, and the same as `-json`):

```
# Import of <id> from <url> (<ref>), <date>
## Images        every image: the tag read, the digest of its index, the platforms it lists, when it was read
## Mapped        what became what, one line each
## Dropped       what was left out because Regulus chooses it (container_name, version), one line each
## Refused       what stops the import (a draft is not written)
## Questions     numbered Q1…, each with where, the question, the options, and the default the draft took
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
| `environment` with `${VAR}` or `${VAR:-default}` | the default (or empty) as a fixed value | **Q: setting candidate.** It is listed as a *possible setting* with its default; the schema that publishes settings is Regulus-Apps#17, so nothing is published from it yet |
| `environment` with a name that looks like a secret (`PASSWORD`, `SECRET`, `TOKEN`, `API_KEY`, `PRIVATE_KEY`, `CREDENTIAL`) and a value | `"{{ secret.<name> }}"` and `x-regulus.secrets.<name>: { generate: 32 }` | **Q: generated or typed?** The default is generated; a typed secret (`prompt`) is not accepted by Regulus yet (Regulus#760, the issue about one set of rules). **The value in the file is never copied**, not even to the report |
| `depends_on`, `networks` (a name only), `profiles`, `expose` | kept | none; `depends_on` on a service that is not in the file is refused |
| `networks` with `driver`, `external`, `ipam` | — | **refused**: networks between apps are made by Regulus (Regulus#744) |
| `deploy.resources.limits` | not written (the key `limits` is refused by Regulus today, Regulus#760); the numbers are in a comment | **Q: limits** |
| `cap_add: [NET_BIND_SERVICE]` | kept | none; any other capability is **refused** |
| `cap_drop`, `security_opt: [no-new-privileges]` | kept | none |
| `container_name`, `version` (top level) | dropped, and reported | none: Regulus chooses names |
| `privileged`, `devices`, `network_mode: host\|service:…`, `pid`, `ipc`, `uts`, `userns_mode`, `cgroup`, `cgroup_parent`, `sysctls`, `runtime`, `group_add`, `volumes_from`, `configs`, Compose `secrets` | — | **refused** |
| `x-…` keys of the upstream file | dropped, and reported | none |
| any other key | — | **refused**, naming it (a new Compose key must never let something through by being new) |

**Services.** Every service of the file is mapped and every image gets its own digest, so a database sidecar is covered. A service with `profiles` is kept and asked (Q: is it part of the app).

**Title, description, icon, category.** The importer takes the English text from the repository's description; the Italian text is **never invented**: the draft puts the English text in `it` and asks (Q2), because `appctl` and Regulus need both and a person who speaks Italian must write it.

### The images

For each image the importer asks the **registry** (Docker Hub, `ghcr.io`, `lscr.io`, `quay.io`; others are a refusal, not a guess) for the manifest of the tag with `Accept` for an OCI index and a Docker manifest list, and takes the **digest of the index** from `Docker-Content-Digest`. It prefers the index because every machine then pulls its own architecture; for an image with a single manifest it takes that. The report lists the platforms. **Not checked:** that the image is the one the project built (no signature or provenance of an image is verified), that the digest still exists tomorrow, that the image runs.

A new version of an app is a new release even when only the digest changed (`README.md`); the importer is also how that digest is found again, with `-id` of an app that exists and the new tag, and it prints a diff against the manifest in the repository instead of writing.

## The rules are not copied twice

The importer must not carry a copy of what a manifest may contain. After writing a draft it **runs the same check CI runs**. Today that is `appctl check`, which is a copy of a design that has already drifted from the validator in Regulus (`internal/apps`) in both directions (#21); until #21 is done a draft is also checked by hand with that validator, as the ntfy one was. The mapping above is only what turns *a Compose file* into *a manifest*; what a manifest may contain stays in one place.

## What is derived, and where it goes

The import derives from the upstream file: the **images**, the **published ports**, the **volumes** with their roles, the **secrets**, the **requirements** (every app requires the container runtime) and the **possible settings**. The first four are in the manifest, and the index already lists the images and the permissions. **Settings are not published by this design**: their schema, the basic and advanced split, the way a config-file app (ntfy's `server.yml`) is rendered, and the test record that approves a default are #17. Until #17, the possible settings are only a list in the report.

## ntfy, compared

The upstream example is "docker-compose with non-root user and healthchecks enabled" in `docs/install.md` of ntfy at `v2.38.3`. This is what the importer **should** produce from it, and how the hand-written [`apps/ntfy/app.yaml`](../apps/ntfy/app.yaml) differs. Every difference is a decision in [`apps/ntfy/decisions.md`](../apps/ntfy/decisions.md) or a bug of the importer; #20 turns the table into a test.

| Element | Upstream | Importer (expected) | Hand-written | Why they differ |
|---|---|---|---|---|
| image | `binwiederhier/ntfy` (no tag) | asks which tag, proposes the highest SemVer, `v2.38.3`, and pins its index digest | `…@sha256:874299b2…` | same result; the importer asks, the hand-written one chose |
| `container_name: ntfy` | yes | dropped, reported | absent | same |
| `command: [serve]` | yes | kept | kept | same |
| `environment: [TZ=UTC]` | optional | `TZ: UTC` as a fixed value | **absent** | the hand-written one leaves the time zone to the container; Q: fixed or the machine's |
| `user: UID:GID` | placeholder | `"{{ app.uid }}:{{ app.gid }}"` | same | same |
| `/var/cache/ntfy:/var/cache/ntfy` | bind mount | `{{ volume.cache }}` at `/var/cache/ntfy`, role asked, `data` proposed | **one volume `data` at `/var/lib/ntfy`** | the hand-written one moves the cache and the user database to one place and tells ntfy through `NTFY_CACHE_FILE` and `NTFY_AUTH_FILE`; the importer cannot know the program's options |
| `/etc/ntfy:/etc/ntfy` | bind mount of a config directory | `{{ volume.etc }}` at `/etc/ntfy`, with a question: **the image has no `server.yml`**, is a file needed (#17)? | **absent** | the hand-written one uses `NTFY_*` variables and no file; the importer sees only a mounted directory |
| `ports: [80:80]` | host 80 | kept, **Q: host port** | `2586:2586` and `NTFY_LISTEN_HTTP=:2586` | a non-root user and a privileged port; the importer does not know that ntfy can listen elsewhere |
| `healthcheck` | `wget … localhost:80/v1/health` | kept | the same with port 2586 | follows the port |
| `restart: unless-stopped`, `init: true` | yes | kept | kept | same |
| auth: `deny-all` and the auth file | **not in the file** | not present | present | a security decision with a cost (the first user), `apps/ntfy/decisions.md`; an importer cannot invent it. It is why a **review** of every draft stays |
| `publish`, `limits`, `backup` | not in the file | not present (a comment for limits) | in a comment | Regulus refuses the three today (Regulus#760) |

What the table says about the importer: it gets the **shape** right (an image, a command, a user, a port, a health check) and cannot decide **what the program needs to be safe and useful** (the closed default, the one data volume, the port). Those are the questions, and a person's review. That is the intended division, and the reason an import is a draft.

## What is decided, and what is open

Decided (and in [`decisions.md`](decisions.md)): the importer is in `appctl` here and not in Regulus; it only reads and never runs; the digest is the index's; a question is better than a default that hides a choice; a key it does not know is refused; a secret's value is never copied. **Open:** which registries are allowed beyond the four, whether the import should also read a project's own `.env.example`, how a Compose file with several `profiles` is split, and whether `-id` of an existing app should open the pull request that updates its digest (it must not: a person reviews it).

Implementation: #19 (the command), #20 (tests on ntfy, two more upstream files and a file that must be refused), #21 (one set of rules). Related: Regulus-Apps#17 (settings), Regulus#760, Regulus#761 (a first-run step, the ntfy's first user).
