# Documents of the apps repository

| Document | What it is |
|---|---|
| [Importing an app](app-import.md) | the design of `appctl import`: from an upstream Compose file to a draft manifest and a list of questions, the mapping table, and ntfy compared with the hand-written manifest (design, nothing built) |
| [Store requests](store-requests.md) | what a request from Regulus (or by hand) contains, what is never in it, and how a maintainer turns it into an app |
| [App settings, defaults and test records](app-settings.md) | **draft** for Regulus-Apps#17: a `settings.yaml` per app, secrets, config-file apps, the test record that approves a default, and what the index carries |
| [Companion apps](companion-apps.md) | **draft** for Regulus-Apps#18: a `companions` field for apps that must be updated together (a server and its desktop client) and the notifications it raises |
| [Decisions](decisions.md) | what was decided about the repository and about every app, why, what follows, and what is still open |
| [`../apps/README.md`](../apps/README.md) | the list of all apps, drafts included, with the state of each |
| `../apps/<id>/README.md` | what one app is, what it asks for, how to try it |
| `../apps/<id>/decisions.md` | the decisions of that app's development |
| `../apps/<id>/CHANGELOG.md` | one section per released version |
| [`../README.md`](../README.md) | the rules and what the workflows do |
| [`../AGENTS.md`](../AGENTS.md) | the same rules, for AI agents |

The design of apps, the manifest, the catalog and the container manager are in Regulus ([`docs/apps.md`](https://github.com/Stellatinus/Regulus/blob/main/docs/apps.md), [`docs/managers-and-apps.md`](https://github.com/Stellatinus/Regulus/blob/main/docs/managers-and-apps.md), [`docs/decisions.md`](https://github.com/Stellatinus/Regulus/blob/main/docs/decisions.md)). A decision about an app goes in that app's `decisions.md`; one that concerns several apps or this repository goes in [`decisions.md`](decisions.md) here.
