# Documents of the apps repository

| Document | What it is |
|---|---|
| [Importing an app](app-import.md) | `appctl import`: from an upstream Compose file or a Markdown page to a draft manifest and a list of questions, the mapping table, and ntfy compared with the hand-written manifest |
| [The app sheet](app-sheet.md) | `catalog.yaml` as the full description of an app, drawn by the store page from the index; screenshots as links (Regulus-Apps#32) |
| [Quick deploy](quick-deploy.md) | installing an app on a new machine with no questions, and the profile that repeats an install (Regulus-Apps#33) |
| [Store requests](store-requests.md) | what a request from Regulus (or by hand) contains, what is never in it, and how a maintainer turns it into an app |
| [App settings, defaults and test records](app-settings.md) | Regulus-Apps#17, **built**: `settings.yaml` per app, secrets, config-file apps, the test record that approves a default, and what the index carries |
| [Companion apps](companion-apps.md) | Regulus-Apps#18, **built**: a `companions` field for apps that must be updated together (a server and its desktop client) and the notifications it raises |
| [Automatic app updates](auto-update.md) | design for Regulus-Apps#7 and #30: what the automation reads from the index, and `update.confirm` |
| [Store listing](store-listing.md) | design for Regulus-Apps#8 and #31: categories, filters, *Suggested*, the `integrated` flag and its instructions |
| [Nginx Proxy Manager](nginx-proxy-manager.md) | design for Regulus-Apps#9: a suggested app, no panel, and the two-proxies problem |
| [Custom app](custom-app.md) | design for Regulus-Apps#6: the user brings a Compose file; what the importer gives it |
| [Phase 2](phase-2.md) | what is left after the first pull request, in order, and the recipe for one app |
| [Decisions](decisions.md) | what was decided about the repository and about every app, why, what follows, and what is still open |
| [`../apps/README.md`](../apps/README.md) | the list of all apps, drafts included, with the state of each |
| `../apps/<id>/README.md` | what one app is, what it asks for, how to try it |
| `../apps/<id>/decisions.md` | the decisions of that app's development |
| `../apps/<id>/CHANGELOG.md` | one section per released version |
| [`../README.md`](../README.md) | the rules and what the workflows do |
| [`../AGENTS.md`](../AGENTS.md) | the same rules, for AI agents |

The design of apps, the manifest, the catalog and the container manager are in Regulus ([`docs/apps.md`](https://github.com/Stellatinus/Regulus/blob/main/docs/apps.md), [`docs/managers-and-apps.md`](https://github.com/Stellatinus/Regulus/blob/main/docs/managers-and-apps.md), [`docs/decisions.md`](https://github.com/Stellatinus/Regulus/blob/main/docs/decisions.md)). A decision about an app goes in that app's `decisions.md`; one that concerns several apps or this repository goes in [`decisions.md`](decisions.md) here.
