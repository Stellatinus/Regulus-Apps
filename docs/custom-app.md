# Custom app: the user brings a Compose file (design)

**Status: DESIGN, 2026-12-09, Regulus-Apps#6. The answers are *proposed* by an agent; the maintainer changes them. No code is written for it in this repository, and none should be before the maintainer agrees (Regulus `AGENTS.md`).** The dialog, the validation and the lifecycle are Regulus'; Regulus already has issues for the pieces (the screen of its own #797, next steps #749, a second instance #843, one reader of a Compose file #820, the test on a real Docker #742). This page answers the eight questions and says **what this repository gives them**: the importer is the reference for turning a Compose file into an app.

## The proposal in one paragraph

A Compose file in, a short wizard that asks **only what the rules need**, a generated `x-regulus` the person can read before approving, **digests resolved at import**, stored on the hub as `custom` (unsigned, source "the user"), installed with a permission of its own, a recent proof of the password and a confirmation that says plainly it is not reviewed.

## The eight questions

1. **What does the user provide?** A Compose file (pasted, or uploaded), **and optionally an `.env`** whose values fill `${VAR}` references; a value that looks like a secret is **never stored in plain text** (it becomes a secret, below). Regulus also accepts a **native `app.yaml`** (with `x-regulus`): it is validated as an official manifest, with the digests rule relaxed to a warning for a custom app (as Regulus does today for automated apps). A **Dockerfile alone is refused**: it means a build, which the container manager does not do (images only).
2. **How does a plain Compose file become an app?** By the **same questions the importer asks** ([app-import.md](app-import.md)). The importer's report is already a list of numbered questions, each with `service`, `key`, `text`, `options` and a `default` (`appctl import -json`), and every question the wizard needs is there: the id, which tag, the host port, the **role of each volume** (`configuration`, `data`, `cache`), whether a bind mount is the app's own directory (a volume) or the machine's (a *resource* the administrator approves), which environment values are **secrets** (a name like `PASSWORD` is a hint, not proof), the permission `network.lan`, the limits. The proposal is a **wizard that renders those questions**, then a **generated `x-regulus` shown for reading** (the importer's draft), not a free editor: a key the person types cannot let something through by being new.
3. **Which rules apply?** The same as any app, because they are **the validator of Regulus** (`regulus app check`, Regulus-Apps#21): nothing privileged, no host network, no runtime socket, no host path outside a declared volume or resource, no capability but `NET_BIND_SERVICE`, no build. A file with one of them is **refused as a whole, each reason shown**: the importer's `Refused` list is exactly that, with the key named.
4. **Images by digest.** A tag in the user's file is resolved to the digest **of the registry's index** at import, and the digest is what runs; the dialog says **which tag was read and when** (the importer's `Images` table). A newer digest of the same tag is a **notice**, never an install.
5. **Where does it live?** On the hub, **not in this repository**: marked `custom`, unsigned, source "the user", shown apart in Installed; redundant hubs replicate its definition like any app (Stellatinus/Regulus#103). It has **no `catalog.yaml`**, so no sheet: the page of a custom app is drawn from its manifest and what the person typed.
6. **Trust.** A custom app is software nobody reviewed. Installing one needs **a permission of its own** (not the one for catalog apps), **a recent proof of the password** (step-up), and a confirmation that says it is not reviewed. *Unchanged from the first proposal.*
7. **Updates and backup.** **Excluded from automatic updates** unless the administrator adds it by hand ([auto-update.md](auto-update.md)); `data` and `configuration` volumes are backed up like any app's, with `consistency` unknown, and the page says the backup may be inconsistent.
8. **Docker management (Regulus#499, #509).** A container found on a server is *shown, not managed*. **Taking it over** (recreating it from a definition, keeping its data) is a **later step**, not part of the first slice: it needs the container's definition read from the runtime, which is not a Compose file the user wrote. It is a design of its own that reuses this one.

## What this repository gives, and the one open question

| Gives | Where |
|---|---|
| the **mapping table** from a Compose file to a manifest, with every refusal named | [app-import.md](app-import.md), `tools/appctl/import_map.go` |
| the **questions and the report** as data (`-json`) | `appctl import -json` |
| the **sources** it reads: a file at a tag or a commit, or a fenced block of a Markdown page, on GitHub, Codeberg or GitLab | [app-import.md](app-import.md), Regulus-Apps#26 |
| the **rules are not copied**: `regulus app check` | [decisions.md](decisions.md) |

**Open: one reader, not two (Regulus#820).** Regulus has its own reader of a Compose file for automated apps and the importer here is another; they must not drift (the first manifest rules did, Regulus-Apps#21). Options: **(a)** the importer's mapping becomes a **Go package in a module of its own** that Regulus imports (one reader, but Regulus then depends on this repository's code and release cadence); **(b)** Regulus **runs `appctl import`** like CI runs the validator (one reader, no code dependency, but a second executable on a hub); **(c)** both keep their code and a **shared test corpus** (the fixtures in `tools/appctl/testdata/import/`) fails whichever drifts. **Recommendation: (c) now, (a) once the mapping stops changing.** It keeps the rule that Regulus carries no app logic and costs only tests.

## Not decided

- Whether the wizard is one screen or several (front end, separate).
- Whether a custom app may be **proposed to the Store** from Regulus: that is Regulus#798, and the form here is [store-requests.md](store-requests.md).
- Duplicate instances of one app (Regulus#843).
