# App settings, defaults and test records (design)

**Status: DRAFT for the maintainer (2026-12-08), Regulus-Apps#17. Nothing here is decided and nothing is built.** It is a proposal to be changed. Questions for the maintainer are at the end; the implementation issues are opened only after the answers. Where this page and Regulus' [`docs/apps.md`](https://github.com/Stellatinus/Regulus/blob/main/docs/apps.md) disagree, Regulus' page wins and one of them is a bug.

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
```

**Types.** `string`, `number`, `bool` (written as the program expects: `true`/`false`, `1`/`0`, set by `target.format`), `choice` (a closed list with labels), `path` (a path **inside the container's declared volumes**, never a host path), `secret` (below).

**Where it goes.** A `target` is one of: `env` (a variable of a service), `file` (a key of a **rendered file**, below), `label` (a Compose label; for apps that read their own labels). One setting has one target; an app that needs the same answer in two places declares two settings with the second one `derived: <id>`.

**Basic and advanced.** `level` only. The first form lists `basic` settings; "Show advanced" lists the rest. A setting with no default and `required: true` is always shown first, whatever its level.

**Validation is also Regulus' rule.** The lesson of [Regulus-Apps#21](decisions.md) applies: a schema checked only here would drift from what the hub applies. `settings.yaml` must be validated by **`regulus app check`**, not by `appctl`; `appctl` only copies it into the index. That is a change in Regulus (the validator reads a second file), listed in "What would be built".

## Secrets

Three cases, all through `x-regulus.secrets`, which Regulus owns:

| Case | Setting | Needs from Regulus |
|---|---|---|
| **Generated** | `type: secret`, `generate: 32`; no form field, the person never sees it | exists (`secrets.<name>.generate`) |
| **Typed** | `type: secret`, asked in the form, stored encrypted, never shown again | `prompt` is **refused today** (Regulus#760); the manifest cannot say it |
| **Optional typed** (Yamtrack's provider keys, Plex's claim token) | `type: secret`, `required: false` | an optional `prompt`; asked last (the gap listed in Regulus `docs/apps.md`) |

A setting never has the secret's **value** in `settings.yaml`, in the index, in a test record or in a log. A `default` on a `secret` is refused.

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

## What would be built, after agreement

| Where | What |
|---|---|
| Regulus (`internal/apps`, `regulus app check`) | read and validate `settings.yaml` (the schema, `target`, secrets, no value of a secret); a `Summary` field for the dialog |
| Regulus (store, install dialog) | the form, basic/advanced, *not tested by the project*, the diff at update |
| Regulus (lifecycle) | storing the answers, rendering a file target with its hash, the "edited by hand" state |
| Regulus#760 | `prompt` and optional `prompt` for secrets |
| This repository (`appctl`) | copy `settings.yaml` and the test summary into the index; check that the shape of `test-record.yaml` is valid; `docs/` updated |
| Importer (#19) | turn `${VAR:-default}` candidates of an upstream file into draft settings instead of a list in the report |
| `apps/ntfy` | the first `settings.yaml` and the first test record (from #22) |

## Questions for the maintainer

1. **A separate `settings.yaml`, or inside `catalog.yaml`?** I propose a separate file because `catalog.yaml` is store-only and small, and settings will grow. The cost is one more file in every app directory.
2. **Should the index carry the whole settings file** (the dialog works with no second download) **or only a link and a hash** (a smaller index)? I propose the whole file: it is text, a few KiB per version.
3. **Is the template for config files acceptable** (plain substitution, a hash to detect a hand edit, "keep mine / replace")? Or should config-file apps simply not be accepted until later, only the ones with environment variables?
4. **Who may write a test record:** only the maintainer, or anyone who runs the `[Test]` issue and posts the result? The proposal is anyone, with the maintainer approving by merging.
5. **Is "not tested by the project" in the dialog right,** or should an untested default stop the install? The proposal is to show it and let the person go on.
6. **Languages:** the schema asks English and Italian for every label and help, like titles. Is that required for *every* setting, or only for the basic ones?
7. **Should `appctl` refuse a setting with `type: secret` and a `default`** itself, or only the validator of Regulus (the proposal: only Regulus, so there is one rule)?
