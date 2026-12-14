# Notes for AI coding agents

## Principles come first

[`docs/principles.md` in Regulus](https://github.com/Stellatinus/Regulus/blob/main/docs/principles.md) is binding on this repository too: it is the single source of truth for the whole Regulus ecosystem (Regulus, Regulus-Apps, Regulus-Automations, Regulus-Plugins). Read it before anything else.

- Nothing here (an app, a workflow, a script, a decision) may contradict it. Cite the principles you apply by id (for example `ECO-3`) in the decision and the pull request.
- If a task cannot be done without contradicting a principle, stop and ask the maintainer; do not work around it or add a local exception.
- It is changed only in Regulus, and only with the maintainer's explicit approval (Stellatinus/Regulus#980). Never propose an edit of it from this repository.

## This repository

This repository holds **only apps** and what builds and releases them. The store (the client that reads an index and installs apps), the container manager, the app lifecycle and the manifest parser are in [Stellatinus/Regulus](https://github.com/Stellatinus/Regulus); do not add them here.

Read before starting, in Regulus: `AGENTS.md`, `CONTRIBUTING.md`, **`docs/apps.md`** (the design this repository follows), `docs/managers-and-apps.md` ("Containers", which says what an app can never ask for) and `docs/ui-and-apps-direction.md`. Then this repository's `README.md`.

- One pull request per issue, `Closes #N`, English only, Conventional Commits. Issues about the store client, the lifecycle or the dashboard belong in Regulus; issues about an app or this repository's CI belong here.
- An app is a Compose file with an `x-regulus` key and a `catalog.yaml`. `x-regulus` is read strictly by Regulus: a key it does not know refuses the app, so store-only data goes in `catalog.yaml`. Keys that Regulus has not accepted yet stay out of `app.yaml`.
- **Every image is pinned by digest.** Take the digest from the registry, never invent one; say in the pull request which tag it was taken from and when. Never put a secret in a manifest: use `{{ secret.name }}`.
- Never delete or move a release or a tag. Do not say a part is verified unless it ran; the workflows have not run on GitHub yet, no app has been started in a real container manager (it does not exist), and nothing here has run on a real hub (`README.md`, "What is verified").
- Before pushing, run `make test`, `make check` and `make lint` (actionlint and shellcheck on the PATH). A workflow that parses is not a workflow that works.
- Every action in a workflow is pinned to a commit (`scripts/pin-actions.sh --check`). `tools/appctl/manifest.go` copies a design (`docs/apps.md`): change it only when Regulus changes the design.
- **A new app directory, a draft too, needs these in the same pull request:** a row in `apps/README.md` (`scripts/check-app-list.sh` fails CI without it), its own `README.md`, `CHANGELOG.md`, `decisions.md` and `catalog.yaml` (`appctl check` fails without them), and a label and a milestone named after the app's id (not files: `scripts/setup-github.sh` creates them; if you cannot run it, list what is missing in the pull request).
- **The sheet is data, never code** (`docs/app-sheet.md`): `catalog.yaml` describes the app for the store page, `settings.yaml` lists what can be configured, `test-record.yaml` says what was tried. Every text a person reads is in English **and** Italian and never says `TODO`. **Screenshots are links to the upstream project's own site, never copies and never from memory**: ask the maintainer which images to point at.
- **Write decisions down where they apply:** about one app in `apps/<id>/decisions.md`; about several apps or this repository in `docs/decisions.md`; about the design of apps themselves in Regulus (`docs/decisions.md`, `docs/apps.md`).
- If you learn something that matters and it is not written down, add it to the right file in the same pull request.
- Anything an app needs from the host (a port, a GPU, a media folder) is a **named request** in `x-regulus`, never a host path or a privilege in the container definition.
