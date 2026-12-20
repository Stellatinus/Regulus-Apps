# App settings, defaults and test records

**Status (2026-12-09): the schema is BUILT in `appctl` (Regulus-Apps#17): `settings.yaml` and `test-record.yaml` are validated, packaged and carried by the index, and ntfy has the first `settings.yaml`. The decisions below were taken by an agent while the maintainer's answers were not available, and are marked *proposed*: the maintainer changes them. Not built: the form, the rendering of a config file, applying answers, the check in `regulus app check` (all Regulus'). Nothing has run on a real machine.** Where this page and Regulus' [`docs/apps.md`](https://github.com/Stellatinus/Regulus/blob/main/docs/apps.md) disagree, Regulus' page wins and one of them is a bug.

Three files describe an app: `app.yaml` (how it runs), **`settings.yaml`** (what can be configured, this page) and `catalog.yaml` (what it is, [app-sheet.md](app-sheet.md)). The maintainer's request of 2026-12-09 was exactly this split: the manifest holds *the configuration that is installed by default*, and **another file lists every configurable point** (it did not exist before).

## What problem this solves

An app has **options**: environment variables, lines of a config file. Today the manifest can only carry them as fixed values, so a person who wants another time zone edits YAML. The store should show them as a **form** (a name, a type, a default, a help text in English and Italian), with a short first page. The rule that was already agreed: **the app's repository defines the settings and the index publishes them; Regulus only draws the form and applies the answers** (Regulus#746 keeps what the runtime does with the answers). The defaults are chosen **by hand, with tests, one app at a time**.

## The shape: a `settings.yaml` per app, outside `x-regulus`

`x-regulus` is read strictly by Regulus, so a key added for the form would make Regulus refuse the manifest. Same reason `catalog.yaml` exists. So settings live in their own file, **`apps/<id>/settings.yaml`**, packaged with the app and **carried in the index** (an optional field of each version, so a client that does not know it ignores it).

```yaml
format: 1
settings:
  - id: base_url                  # stable: answers are stored by id, never by position
    type: string                  # string | number | bool | choice | secret | path
    level: basic                  # basic | advanced; the first form shows the basic ones
    label: { en: Public address, it: Indirizzo pubblico }
    help:  { en: "The address people use to reach the server.", it: "L'indirizzo con cui si raggiunge il server." }
    default: ""                   # absent = no default: the person must answer
    required: false
    validate: { pattern: '^https?://.+' }   # number: min, max; string: pattern, max_length; choice: the list
    target:                       # where the answer goes: exactly one of
      env: { service: ntfy, name: NTFY_BASE_URL }
    since: 0.1.0                  # the app version that introduced it
  - id: auth_default_access
    type: choice
    level: advanced
    label: { en: Default access, it: Accesso predefinito }
    choices:
      - { value: deny-all, label: { en: Nobody without a user, it: Nessuno senza un utente } }
      - { value: read-only, label: { en: Anyone may read, it: Tutti possono leggere } }
    default: deny-all
    target: { env: { service: ntfy, name: NTFY_AUTH_DEFAULT_ACCESS } }
    since: 0.1.0
```

(`apps/ntfy/settings.yaml` is the real file. It does not hold `auth_default_access`: see "What the code decided".)

**Types.** `string`, `number`, `bool` (written as the program expects: `true`/`false`, `1`/`0`, set by `target.format`), `choice` (a closed list with labels), `path` (a path **inside the container's declared volumes**, never a host path), `secret` (below).

**Where it goes.** A `target` is one of: `env` (a variable of a service), `file` (a key of a **rendered file**, below), `label` (a Compose label; for apps that read their own labels), or `port` (the host port of a published container port; for a `number`). One setting has one target; an app that needs the same answer in two places declares two settings with the second one `derived: <id>`.

**Basic and advanced.** `level` only. The first form lists `basic` settings; "Show advanced" lists the rest. A setting with no default and `required: true` is always shown first, whatever its level.

**Validation should also be Regulus' rule.** The lesson of [Regulus-Apps#21](decisions.md) applies: a schema checked only here can drift from what the hub applies. The goal is that **`regulus app check`** validates `settings.yaml` and `appctl` only copies it into the index. Until the validator reads a second file (Stellatinus/Regulus#746) `appctl` is the only reader and checks the shape itself, so that nothing wrong reaches the signed index; when Regulus takes over, `appctl`'s rules are removed.

## Secrets

Three cases, all through `x-regulus.secrets`, which Regulus owns. In `settings.yaml` a secret is a setting of `type: secret` with a `secret:` mode:

| Case | In `settings.yaml` | Needs from Regulus |
|---|---|---|
| **Generated** | `type: secret`, `secret: generated`; no form field, the person never sees it; declared in `x-regulus.secrets` under the **same name** as the setting's `id` (`generate: 32`) | exists (`secrets.<name>.generate`) |
| **Typed** | `type: secret`, `secret: typed`: asked in the form, stored encrypted, never shown again; counts as a required input of a quick deploy | `prompt` is **refused today** (Regulus#760); the manifest cannot say it |
| **Optional typed** (Yamtrack's provider keys, Plex's claim token) | `type: secret`, `secret: optional`: asked last, may stay empty | an optional `prompt` (the gap listed in Regulus `docs/apps.md`) |

A setting never has the secret's **value** in `settings.yaml`, in the index, in a test record or in a log. `appctl check` refuses a `default` on a `secret`.

## Config-file apps (ntfy's `server.yml`)

First choice, always: **use the program's own environment variables** when it has them (ntfy has an `NTFY_*` variable for every option: no file, nothing to render, [`apps/ntfy/decisions.md`](../apps/ntfy/decisions.md)). A file is for programs that have no other way.

For those, the proposal: the app ships a **template** (`apps/<id>/files/<name>.tmpl`) and settings with `target.file: { path, key }`. Regulus renders it into the `configuration` volume at install and at every change of an answer, with a first line that says it is rendered and from which version. **Who owns the file after a hand edit:** Regulus keeps the **hash of what it wrote**. If the file on disk differs, the app's page says *edited by hand*, the form for those settings shows what Regulus would write next to what is there, and applying asks **keep my file** (settings that target it are frozen) or **replace it** (the edit is saved next to it as `<name>.edited-<date>`). A file is never overwritten silently.

*Not designed yet:* the template language (plain `{{ setting.id }}` substitution only, no logic, is the proposal) and how a file target is checked for a missing key.

## Defaults and their evidence: the test record

A default is a claim: "with this value the app starts and does its job". It is approved by a **test record**, one file per app, **`apps/<id>/test-record.yaml`**, kept next to the manifest and **not** part of the package that hubs install (it is evidence for maintainers; the index only carries its summary).

```yaml
format: 1
records:
  - app_version: 0.1.0-alpha.1
    date: 2026-12-10
    tester: giacomo
    where: { regulus: 0.7.0-beta.4, runtime: docker 27.3, os: debian 13, arch: amd64 }
    tried: "Installed with all defaults, created the first user, sent a message from curl and a phone."
    settings: { auth_default_access: deny-all }     # the values that were different from "all defaults"
    result: pass                                    # pass | partial | fail
    evidence: https://github.com/Stellatinus/Regulus-Apps/issues/22#issuecomment-…
```

- A setting's **default is approved** when a `pass` record exists for the **same app version** (or the last version in which that default did not change, `since`) and it names or covers that default. CI checks only the **shape**; whether the test was honest is the review's job.
- A default with **no passing record** is published with `approved: false`; the install dialog shows it as *not tested by the project*. It is never hidden, because a form that looks equally sure of everything is a lie.
- The index carries per version `tested: pass|partial|none` and the date, nothing else of the record.
- A `[Test]` issue (`AGENTS.md`) is the way a record is produced; the record links its result.

**A changed default never reaches an installed app silently.** At install Regulus stores the **answers** (the default's value as it was then, not a pointer to "the default"). An update that changes a default, adds a setting or removes one shows a **diff** in the update dialog: *new default for X: was A, now B; your value: A (unchanged by you)*. The administrator chooses; the automation of automatic updates (Regulus-Apps#7) must treat "a default changed" like "a new permission": a notice, not an update. A new setting with a default is applied at update only if `apply_on_update: true` (for an option the program needs to start), and the dialog says so.

## What the app declares about ports and networks

Regulus checks conflicts and creates the networks (Regulus#744, #745, #747); the app **only says what it wants**: a default **host port** per published port (a setting of type `number` with `target.port: <container port>`, so the person can change it and Regulus can warn when it is taken or below 1024), the **networks it wants to share** (`networks.wants: [name]`, never created by the app, never a driver or an address), and what it `requires` (already `container-runtime`). All three are Regulus' to read; the schema above carries the first and leaves the last two to Regulus' issues.

## What is built, and what is not

| Where | What | State |
|---|---|---|
| `appctl check` | validates `settings.yaml` and `test-record.yaml` (shape, types, defaults, targets, secrets) and against the manifest (the service exists, a generated secret is declared, a variable is not both fixed and a setting) | built, `settings_test.go` |
| `appctl index` | carries the **whole** settings file and the summary of the records (`tested`, `tested_on`) per version, and `quick_deploy` and `required_inputs` ([quick-deploy.md](quick-deploy.md)) | built |
| packaging | `settings.yaml` is in the archive; `settings.yaml` and `test-record.yaml` are release assets the index is built from; `test-record.yaml` is **not** in the archive | built, `scripts/test-package-app.sh` |
| `apps/ntfy` | the first `settings.yaml` | built (a test record needs #22) |
| Regulus (`internal/apps`, `regulus app check`) | read and validate `settings.yaml` too, so there is one rule (then `appctl`'s copy of the rules is removed, as for the manifest in #21) | **not built**: Stellatinus/Regulus#746 |
| Regulus (store, install dialog) | the form, basic/advanced, *not tested by the project*, the diff at update | not built, front end separate |
| Regulus (lifecycle) | storing the answers by id, rendering a file target with its hash, the "edited by hand" state | not built |
| Regulus#760 | `prompt` and optional `prompt` for secrets | not built |
| Importer | turn `${VAR:-default}` candidates into a draft `settings.yaml` | built (#35; `TODO` labels and help fail `appctl check` until translated) |

## Decisions (proposed, 2026-12-09)

These answer the seven questions the first draft asked. Each is one line to change.

1. **A separate `settings.yaml`.** `catalog.yaml` stays small and store-only; settings grow. One more file per app. *(The maintainer's wording of 2026-12-09, "another file that holds all the configurable points", agrees.)*
2. **The index carries the whole file**, not a link and a hash: the dialog needs no second download; it is a few KiB of text per version.
3. **A config-file app is accepted, with a template**, but **nothing is built for it**: `target.file` exists in the schema and `appctl` checks its shape only. The template language (plain substitution, no logic), the hash of what Regulus wrote and the *keep mine / replace it* choice are Regulus' to build. First choice stays the program's own environment variables.
4. **Anyone may write a test record**, by running the `[Test]` issue and posting the result; the maintainer approves by merging the pull request that adds it. `appctl` checks only the shape, never that the test was honest.
5. **An untested default is shown, not blocked**: *not tested by the project*. The install goes on if the person wants.
6. **Languages:** the **label of every setting** is required in English and Italian; the **help** is required for `basic` settings and optional for `advanced` ones (a `choice` also needs a label for each choice). A text that starts with `TODO` is refused.
7. **`appctl` refuses `default` on a `secret` itself**, not only Regulus. Why this differs from the first proposal ("only Regulus, so there is one rule"): `settings.yaml` is read by nobody else today, the index is **signed**, and a secret value must never reach a signed file. When `regulus app check` reads the file the rule moves there and this one is removed.

### What the code decided where the draft was silent

- **A record covers the version it names and no other.** The first draft allowed "the last version in which that default did not change". That needs a `changed` marker per default that nothing maintains; a new digest is a new release anyway (`README.md`), and the rule that a release is tried is the simpler one. Relax it if the cost of one test per release is too high.
- **`since`** is the app version that introduced the setting; it must be a SemVer without a `v`.
- **`required` and `default` exclude each other**: a setting with a default is never forced on the person. A `generated` secret is never required; an `optional` secret cannot be.
- **`secret:` is a mode** of a setting of type secret: `generated` (Regulus makes it, declared in `x-regulus.secrets` under the same name), `typed` (asked, stored encrypted, never shown again; Regulus#760 must accept it in the manifest), `optional` (typed, asked last).
- **A variable the manifest fixes cannot also be a setting.** Two sources for one answer is how an administrator's choice gets silently overridden. A setting whose default is the value the manifest has today **replaces** it: remove it from `app.yaml` in the same pull request.
- **Danger in doing that today:** while Regulus does not apply settings (Regulus#746), a variable moved from the manifest to a setting is **not applied at all**. Anything whose default must hold on an installation that does not read `settings.yaml` stays fixed in `app.yaml` (ntfy's `NTFY_AUTH_DEFAULT_ACCESS`, `apps/ntfy/decisions.md`).
- **A plain setting that writes a variable named like a secret** (`PASSWORD`, `TOKEN`, `API_KEY`...) is refused: use the type `secret`.
- **A record never holds the value of a secret**: a key of `settings` named like one is refused, and so is a long value.
- **`path` settings** hold a path **inside the container**, absolute, with no `..`; a host path is never a setting.
- **`target.port`** is for a `number`: the host port the person may change. Regulus checks conflicts and below-1024 ports (Regulus#745).

### Still open

- The template language and file-target checks (decision 3).
- Whether `validate` needs more than a pattern, a length and a range (a list of values, a unit).
- Whether `appctl` should publish a JSON Schema for both files so Regulus and editors share one definition ([phase-2.md](phase-2.md)).
- What approving a changed default means for **automatic updates** (Regulus-Apps#7, [auto-update.md](auto-update.md)): the proposal stays *a changed default is a notice, not an update*.
