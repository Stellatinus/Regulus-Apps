# Phase 2: what is left, in what order, and how to pick it up

**Written 2026-12-09, at the end of phase 1 (one pull request, twelve issues).** The maintainer's rule: **at most about a dozen issues in one pull request**, and with more than twenty open, only the first ten. 18 issues were open when phase 1 started (below the twenty), but the work was split by *kind* instead, so that the **design and the machinery** (what every app depends on) come before the **single apps**. This page is the plan for the rest, so that a person or another session can take it over without anything else.

## What phase 1 did

| Issue | What | State |
|---|---|---|
| #32 | the app sheet in `catalog.yaml` | built ([app-sheet.md](app-sheet.md)) |
| #33 | quick deploy: `quick_deploy`, `required_inputs`, the profile | index built, rest designed ([quick-deploy.md](quick-deploy.md)) |
| #17 | settings, defaults, test records | built ([app-settings.md](app-settings.md)) |
| #18 | companion apps | built ([companion-apps.md](companion-apps.md)) |
| #30 | `update.confirm` | built ([auto-update.md](auto-update.md)) |
| #31 | `integrated` and `instructions` | built ([store-listing.md](store-listing.md)) |
| #26 | a Markdown page as a source, more hosts | built ([app-import.md](app-import.md)) |
| #27 | six keys and the default permission | built ([app-import.md](app-import.md)) |
| #8 | store categories, filters, suggested | designed and answered ([store-listing.md](store-listing.md)) |
| #7 | automatic updates | designed, the index half built ([auto-update.md](auto-update.md)) |
| #6 | custom app | designed ([custom-app.md](custom-app.md)) |
| #9 | Nginx Proxy Manager | designed, option 1 ([nginx-proxy-manager.md](nginx-proxy-manager.md)); app issue #34 opened |

"Designed" means **an agent wrote the answers as a proposal**; each design issue stays open until the maintainer says yes, and then `docs/decisions.md` and the Regulus issues follow. "Built" means built in `appctl` with tests; **nothing has run in CI or on a real machine, and no Regulus code reads any of it yet**.

## What is not in phase 1, and why

| Issue | Why not |
|---|---|
| #22 ntfy on a real Docker | needs a machine with Docker and a phone: the maintainer's |
| #28 registry client on quay.io and lscr.io | needs a machine that can reach them |
| #2 Plex, #3 Yamtrack, #4 VERT, #5 Trilium Notes, #14 OctoPrint, #15 Klipper stack, #34 Nginx Proxy Manager | the single apps; the maintainer asked for the machinery first, so every app starts from the sheet, the settings and the importer as they now are |
| the issues that touch Regulus | Regulus is being rebuilt on components; they are listed below as hand-overs |

## The order for the apps

**Do the machinery gaps first**, because every app benefits and they are small:

1. #35 the importer drafts `settings.yaml`
2. #36 the importer drafts the sheet
3. #37 JSON Schemas

Then the apps, **at most ten in the pull request** (the maintainer's number), proposed order, simplest first:

| Order | Issue | Why there |
|---|---|---|
| 1 | #3 Yamtrack | a plain web app with a database and provider keys: exercises optional typed secrets |
| 2 | #5 Trilium Notes | exercises `companions` (its desktop client), the first real use of the field |
| 3 | #4 VERT | a single-container converter: the simplest case |
| 4 | #34 Nginx Proxy Manager | exercises `integrated` and `instructions`, and the two-proxies README |
| 5 | #2 Plex | exercises resources (a media directory), a claim token and GPU as a named resource |
| 6 | #14 OctoPrint | needs devices (a serial port): **the manifest cannot ask for a device**, so this may be refused until Regulus has a named request for it |
| 7 | #15 Klipper stack | several apps that talk to each other: needs Regulus#744 and #747 (networks, dependencies); likely blocked |

Apps 6 and 7 are probably **blocked by Regulus**; say so in the issue instead of forcing a manifest that the validator refuses.

## The recipe for one app (the same every time)

1. Create `apps/<id>/` (label and milestone: `scripts/setup-github.sh`; the row in `apps/README.md`).
2. **Import:** `appctl import -regulus <regulus> <url> -id <id>` on the project's Compose file **at a tag** (a page works: `-block N`). Paste the report in the pull request: it says which tag each digest came from and when (`AGENTS.md`).
3. **Answer every question** of the report in the manifest, in `decisions.md` of the app. Write what the importer cannot know: the closed default, the one data volume, the port.
4. **`settings.yaml`:** one setting per option worth a form, `basic` for the few, `advanced` for the rest. A variable that must hold on an installation that does not read settings yet stays fixed in `app.yaml`.
5. **`catalog.yaml`:** the sheet, in English **and Italian** (a person reads the Italian; never leave `TODO`), `internet`, `access` (say what **Regulus** adds apart from what the project gives), `companions`, `instructions`, `update`. **Screenshots: ask the maintainer which images to point at**, copy the address from the project's own page; never from memory, never a copy.
6. `make test check lint`, with the validator of Regulus (`REGULUS=<built binary>`).
7. A `[Test]` issue when the app needs a real machine; its result becomes a `test-record.yaml` in a later pull request.
8. Say in the pull request what was **not** verified.

## Follow-ups that exist now

| Issue | What |
|---|---|
| #35, #36, #37 | the importer drafts settings and the sheet; JSON Schemas (above) |
| #38 | check that links and screenshot addresses still answer |
| #22, #28 | the checks that need a machine |

## Hand-overs to Regulus (the maintainer's other repository)

Written as issues or comments there, **front end excluded** until the components exist:

| Regulus issue | What it needs from here |
|---|---|
| Stellatinus/Regulus#906 (opened with phase 1) | reads the whole sheet from the index: [app-sheet.md](app-sheet.md) |
| #746 settings form and answers | reads `versions[].settings`; stores answers by `id`; [app-settings.md](app-settings.md) |
| #845 per-app *ask before updating* | `versions[].update.confirm`; [auto-update.md](auto-update.md) |
| #756 the sticky notification | `versions[].companions`; [companion-apps.md](companion-apps.md) |
| #760 typed secrets, `limits`, `publish`, `backup` | [app-settings.md](app-settings.md), "Secrets" |
| #820 one reader of a Compose file | the three options of [custom-app.md](custom-app.md) |
| #296 reverse proxy manager | NPM is an app, not a backend: [nginx-proxy-manager.md](nginx-proxy-manager.md) |
| #793, #898 the Store and the per-app page | the data contract of the page |
| #907 quick install and profiles | the lifecycle half of [quick-deploy.md](quick-deploy.md) |
| #908 `[Dashboard]` (deferred, Backlog) | the single app page, drawn on components, after they exist |
| Regulus-Automations#14 `app-auto-update` | the guards table of [auto-update.md](auto-update.md) |

## To start phase 2 in a new session

Read `AGENTS.md`, then `README.md`, `docs/README.md` and this page. Then: *"Do phase 2, step 1 (#35, #36, #37) as one pull request into `main` of Regulus-Apps, following the recipe and the rules of AGENTS.md; report the completeness score, the gaps as issues and their milestones."* A second pull request takes the apps in the order above, up to ten.
