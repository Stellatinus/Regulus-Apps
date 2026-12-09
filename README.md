# Regulus apps

The apps of [Regulus](https://github.com/Stellatinus/Regulus), and **nothing else**: their manifests, their CI, their releases, and the CI that writes and signs the official app index. The **store** (the dashboard page that reads an index, checks it and installs apps), the container manager and the app lifecycle are part of Regulus, not of this repository.

> **Status (2026-12-06): one draft app, [ntfy](apps/ntfy/README.md), nothing released.** It was written by hand, passes `appctl check` and the validator of Regulus (`internal/apps`), and has never run in a container (Regulus-Apps#22). The design of the importer that will derive the next apps from an upstream Compose file is in [`docs/app-import.md`](docs/app-import.md). The rest of this note is from 2026-11-29 and still true except where it says there is no app:
>
> **(2026-11-29) the repository is set up and had no app yet.** The tooling (`tools/appctl`, `scripts/`, the four workflows) was copied from [Regulus-Plugins](https://github.com/Stellatinus/Regulus-Plugins) and adapted: an app is **data** (a Compose file with an `x-regulus` key, [Apps](https://github.com/Stellatinus/Regulus/blob/main/docs/apps.md) in Regulus), so there is no program to build and the package is the same for every architecture. **No workflow has run on GitHub, nothing has been released, and no hub reads this index**: Regulus has not built the catalog client (Stellatinus/Regulus#475); since Regulus#750 (2026-12-06) it has a manifest validator, `internal/apps`, and the app lifecycle on a hub and on nodes, tested against a fake runtime only, but no command that CI here can call (Regulus-Apps#21). The other first apps are tracked as issues (Plex, Yamtrack, VERT, Trilium Notes, and the custom app), none has a directory yet. What was checked, and how, is in "What is verified" below. If this file and Regulus' design disagree, the design in Regulus wins, and one of them is a bug.

## Layout

```
apps/
  README.md           the list of all apps, drafts included
  <id>/               one directory per app, named after its id
    app.yaml          the manifest: Compose + x-regulus (docs/apps.md in Regulus)
    catalog.yaml      the app's sheet, for the store only: category, suggested, upstream, and the optional description, links, needs and interfaces (docs/app-sheet.md)
    settings.yaml     optional: every option the store can show as a form, with its default (docs/app-settings.md)
    test-record.yaml  optional: what was tried and how it went; the index keeps the summary, it is not packaged
    README.md         what it is, what it asks for, how to try it
    CHANGELOG.md      one section per released version
    decisions.md      the decisions of this app's development
    icon.svg          optional (x-regulus.icon)
    widgets/          optional: the widgets the app adds to the dashboard (Regulus#498, not designed)
tools/appctl/         the Go tool CI uses: check manifests, print release notes, write and check the index
docs/                 README.md (index) and decisions.md: the decisions that concern every app
scripts/              change detection, versions, packaging, pinned actions, and their tests
.github/workflows/    ci, publish-app, release-app, publish-index
yanked.txt            versions that are yanked (hidden from installs, still listed and downloadable)
```

## Rules

- **A directory is an app.** Every app, a draft included, is listed in [`apps/README.md`](apps/README.md) and has its own `README.md`, `CHANGELOG.md`, `decisions.md` and `catalog.yaml` (CI checks the list and the files). Each app is versioned and released alone.
- **`main` is the only long-lived branch.** Work goes in by pull request, one issue each, in English, with Conventional Commits.
- **Decisions are written down where they apply.** A decision about one app goes in that app's `decisions.md`; one that concerns several apps or this repository goes in [`docs/decisions.md`](docs/decisions.md) (which also lists what is still open). Why, and what follows, not only what.
- **Pushing is not publishing. Only a tag publishes.** An app with no tag is in no index.
- **Every app has an issue label and a milestone named after its id, from the day its directory is created, a draft too.** An issue about an app carries that label and sits in that milestone. Labels and milestones are not files: whoever adds `apps/<id>/` creates them (`scripts/setup-github.sh` does it) and says so in the pull request.
- **A tag is `app/<id>/v<version>`** and must equal `x-regulus.version` in that app's `app.yaml`, on a commit of `main` where CI passed. The version is chosen in a pull request; the workflows check that it is exactly the next one of its channel.
- **Pre-releases are `-alpha.N` and `-beta.N`, numbered from 1, one at a time.** No `-rc`, no `-dev`. The channel comes from the version (the same table as the plugins: `1.2.0` stable, `-beta.N` beta, `-alpha.N` alpha).
- **An image is always pinned by digest** (`name@sha256:…`), never by a tag alone: a tag can move, the manifest pins what was reviewed. `appctl check` refuses anything else. **A new version of an app is a new release**, even when only the digest changed (an image that changes under the same tag is how a compromise arrives).
- **What a manifest may contain is decided by Regulus, not here.** CI builds Regulus and runs `regulus app check` on every app (and `appctl index -regulus` on every manifest of the signed index); `appctl` itself checks only what is store-only. **What a manifest can never ask for** (the validator of Regulus refuses the app as a whole): `privileged`, the host network, PID or IPC namespace, a capability other than `NET_BIND_SERVICE`, devices (a GPU is a declared resource), the runtime's socket, a host path (only `{{ volume.x }}` and `{{ resource.x }}`), a secret written as a value in an environment variable, a build.
- **A yanked version stays downloadable.** Never delete a release or a tag.
- **`catalog.yaml` is not part of the manifest Regulus reads.** It is the app's **sheet**: the category, whether the app is *suggested*, the upstream project's address and, optionally, everything the store page shows (`docs/app-sheet.md`), so a key added for the store never makes Regulus refuse a manifest. **Screenshots are addresses on the upstream project's site, never files in this repository.** `settings.yaml` and `test-record.yaml` are outside the manifest for the same reason.

## What the workflows do

| Workflow | When | What |
|---|---|---|
| `ci.yml` | every pull request, every push to `main`, by hand | Works out what changed (`scripts/changes.sh`) and runs only what that needs. A change to documents only skips everything heavy. **Tooling**: tests of `scripts/` and `tools/`, actionlint, every action pinned to a commit. **Manifests**: `app.yaml`, `catalog.yaml`, `README.md`, `CHANGELOG.md` and `decisions.md` of each app that changed, the list of apps, and a trial package of each. **All checks** is the one result to require: it fails if any job failed or was cancelled. Superseded pull request runs are cancelled; runs on `main` never are |
| `publish-app.yml` ("Release an app") | by hand, on `main`, with the app id | Waits for CI on the commit, checks that the version in `app.yaml` is the next one of its channel and that its CHANGELOG has notes, tags `app/<id>/v<version>` and starts `release-app.yml` on the tag |
| `release-app.yml` | an `app/*/v*` tag | **verify** (commit on `main`, CI green, manifest, notes, version order), **build** (the package and its checksum), **publish** (checks the files against `checksums.txt`, attests the provenance, creates the GitHub release; pre-release when the version has one), then asks for a new index |
| `publish-index.yml` | after a release, every Monday, by hand on `main` | Writes `index.json` from the app releases and `yanked.txt`, checks it, signs it with Sigstore (keyless) and publishes it, with its signature, on GitHub Pages. The index is valid for 21 days |

To know what to write in `app.yaml` for the next release, from a clone with the tags:

```sh
git tag -l 'app/<id>/v*' | sh scripts/app-version.sh next <id> alpha minor
```

To yank a version, add a line to `yanked.txt` by pull request and run **Publish index**. Nothing is ever deleted.

Run what CI runs on the tooling with `make test`, the checks of the apps with `make check` (which also checks the list of apps), and the linters (they need actionlint and shellcheck) with `make lint`.

## Updating apps, and the automation that does it

Apps can be updated by hand or automatically. **Automatic updates are an automation**, `app-auto-update`, which lives in [Regulus-Automations](https://github.com/Stellatinus/Regulus-Automations) and is installed the first time an administrator turns automatic updates on for any app; the administrator is told before it is installed. Which apps and when are the automation's parameters. The design, and what is still open, is in [`docs/decisions.md`](docs/decisions.md) ("Automatic updates").

## Repository settings these need (not files; Stellatinus/Regulus-Apps#1)

What each setting is, and what was **seen** on 2026-12-08 through the GitHub API (read only; the environments, Pages and the Actions settings are not readable from where this was checked, so those are unknown, not "set"):

| Setting | State |
|---|---|
| **Protect `main`** (pull requests; **All checks** required) | **not set** (the API answers "Branch not protected") |
| **A ruleset that restricts who creates `app/*` tags** | **not set** (no ruleset exists) |
| **The environment `app-release`** with required reviewers, used by the publishing job and the signing job | unknown: not readable |
| **Pages** with "GitHub Actions" as its source, and the environment `github-pages` | unknown: not readable; the run of 2026-11-30 failed with 404 at the Pages step, so it was off then |
| **The signature names `publish-index.yml` at `refs/heads/main`**; the store client will pin that identity (Regulus#502) | nothing to set here |
| **Labels and milestones** (`scripts/setup-github.sh`) | **set**: every open issue has a milestone and the labels exist (2026-12-08) |

GitHub switches off scheduled workflows of a repository with no activity for 60 days: the index expires unless someone runs **Publish index**. A maintainer's checklist for the four settings that are not set or not known is in [#1](https://github.com/Stellatinus/Regulus-Apps/issues/1).

## What is verified

Run locally, on Go 1.24 and Linux: the unit tests of `tools/appctl` (the manifest rules on an example built from `docs/apps.md`, the catalog entry, the index, `yanked.txt`, the index check, under `-race`), the tests of `scripts/changes.sh`, `scripts/app-version.sh` and `scripts/package-app.sh` (reproducible archive, refusal of paths that leave the directory and of links in `widgets/`), `actionlint` v1.7.7 on the four workflows, and `scripts/pin-actions.sh --check`. ShellCheck was not available where this was written, so `make lint` has not run in full.

**The ntfy draft (2026-12-06):** `make test` and `make check` pass; the manifest was also parsed by `Parse` of `internal/apps` in Regulus at its `main` of that day (an official manifest, no finding); the image digest and the list of its four platforms were read from Docker Hub, the upstream `Compose` example and `server.yml` from the project's repository at `v2.38.3`; the trial package builds. **Not run:** the container, the health check, the variables, the volume's ownership, a phone (Regulus-Apps#22).

**The path of an app to the store, checked on 2026-12-06 without GitHub:** the trial package of ntfy, a simulated release list, `appctl index` and `appctl verify-index` give a valid index (`ok: the index can be signed`); the `app.yaml` unpacked from that package is accepted by `internal/apps.Parse` of Regulus; the real run of *Publish index* (2026-11-30, empty index, before any app) **wrote and signed the index on GitHub** and failed only at *Publish on GitHub Pages* with 404, because Pages is not enabled (#1). Checking found a bug, fixed here: the index wrote `title` and `description` with the keys `EN` and `IT`, not `en` and `it` as the manifest and Regulus have them. **Regulus cannot read this index yet**: its store client parses plugin indexes only, and given an apps index it returns zero plugins without an error (Stellatinus/Regulus#774). So the store has **not** been shown to work end to end: Pages is off, no release exists, and the client is missing.

**Not verified, because it cannot run here:** the workflows on GitHub (triggers, permissions, environments, `gh api` output shape, `gh release create`), cosign signing, the provenance attestation, GitHub Pages, and any hub reading the index. **The manifest rules are Regulus' own since 2026-12-08** (Regulus-Apps#21): `regulus app check` is `internal/apps.Parse`, and CI builds it from Regulus `main`. Checked locally: `make check` builds it and accepts ntfy; a copy of ntfy with `privileged: true` is refused with the code `refused_key`; `appctl`'s tests use a fake validator, and `TestAgainstRealRegulus` runs the real one when `REGULUS_BIN` is set. **Not run on GitHub:** the CI step that builds Regulus (it needs the Go toolchain Regulus asks for to be fetched) and the validator in the release workflows. **The index format is a proposal** until Regulus builds a client (Regulus#475).
