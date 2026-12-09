# Automatic app updates: what this repository gives the automation (design)

**Status: DESIGN, 2026-12-09, Regulus-Apps#7, with the part of #30 that is built. The answers below are *proposed* by an agent; the maintainer changes them. Nothing here has run.** The automation, `app-auto-update`, is in [Regulus-Automations](https://github.com/Stellatinus/Regulus-Automations); the Apps page and the lifecycle are Regulus'. This page joins them and says **what the index must carry** so the automation can decide without knowing any app by name. What was already decided (an automation installed on first use, with a warning) is in [`decisions.md`](decisions.md), "Automatic updates".

## The eight points of the issue

1. **Two lists of the same thing.** One record: the automation's parameters (`apps`, `window`). The Apps page writes them and shows the *mode* (`manual`, `download`, `automatic`) from them; there is no second list. *Unchanged from the first proposal.*
2. **The warning.** Shown the first time any app is switched to automatic: it names the automation, its version and the permission it asks (`apps.update`), says it can be seen and removed under Automations, and is asked once. Turning off the last app does not remove it. *Unchanged.*
3. **What it may do.** Update an app to a **newer version of the catalog** inside the window, with the rollback of `docs/apps.md`. The table below says, for each guard, which field of the index decides it.
4. **One window or one per app?** **One window** in the first version. A per-app window is another parameter type, added when someone needs it; nothing in the index depends on it.
5. **Redundant hub.** The parameters are part of the hub's replicated state (Stellatinus/Regulus#103), and an update is keyed by *(app, node, target version)*, so after a switch of hub the same update is not run twice. The key is the automation's; the index only has to make the target version unambiguous (it does: one `artifact` per version).
6. **Custom apps** are excluded unless the administrator adds them by hand: they are in no index, so there is no author, no `update` policy and no test record ([custom-app.md](custom-app.md)).
7. **An app that must never update by itself.** Answered by `update: { confirm: true }` (below, built).
8. **Dependencies it cannot satisfy today:** the automation engine and format (Regulus#476, #475), the lifecycle with rollback (Regulus#288), and a way for Regulus to install an automation as a side effect of an Apps setting. Not this repository's.

## What the automation reads from the index

Per version of an app (all in `index.json`, [app-sheet.md](app-sheet.md)):

| Guard of the automation | Field | Rule |
|---|---|---|
| a **newer** version | `versions[].version`, `channel` | SemVer order; never a downgrade; the **same channel** as the one installed or a more stable one, never a less stable one |
| not withdrawn | `versions[].yanked` | a yanked version is never a target |
| the hub can run it | `versions[].regulus` | a version whose range excludes the hub is skipped (a notice) |
| **no new permission or resource** | `versions[].permissions` (and the manifest's resources) | if the new version asks for anything the installed one did not, it is **a notice, not an update** |
| **a new digest of an unchanged version is never applied** | `versions[].images` | a changed digest under the same version is impossible by rule (a new digest is a new release); if seen, it is a notice |
| **the author says ask first** | `versions[].update.confirm` | `true`: the automation **does not update**; the Apps page says *update available, needs your confirmation* (Regulus#845). Set by the author, **per version**; an app with `companions` is `true` unless its author wrote otherwise |
| **companions** | `versions[].companions` | with `confirm` true they are skipped; if an administrator added the app by hand, the **sticky notification** is raised after every update (Regulus#756) |
| **a changed default** | `versions[].settings` | a default that changed, a setting removed, or a setting added with `apply_on_update` is a **notice**, as a new permission is ([app-settings.md](app-settings.md)) |
| not known to work | `versions[].tested` | a version with `tested: fail` is **a notice**; `none` and `partial` follow the administrator's setting (proposal: `none` updates, shown in the audit) |

Every run is audited (`app_updated`, `app_update_rolled_back`) and a failure is a notification, never a retry loop. All of this is as decided before; what is new is the **column on the right**: each guard has one field to read, so the automation does not parse manifests.

## What is built

**Built (Regulus-Apps#30):** `update: { confirm: true }` in `catalog.yaml`, validated and carried by the index per version, with the default for apps with companions (`sheet_test.go`, `TestEffectiveUpdateDefaultsFromCompanions`, `TestIndexCarriesTheSheet`). The **name** is proposed (`update.confirm`) and has to be agreed with Stellatinus/Regulus#845 and Regulus-Automations; renaming it is a change of one struct tag here.

**Not built:** the automation, the Apps page, the warning, the rollback (Regulus, Regulus-Automations). `appctl` has nothing to add for them beyond the fields above.

## What the maintainer still has to decide

- **`tested: none` and `partial`** (table above): update, or notice? (Proposal: `none` updates and is audited; `partial` is a notice.)
- **What approving does** when a confirmed update asks for a new permission: the dialog shows the new permission and approving covers both, or two approvals? (Proposal: one dialog, both listed, one approval, as an install.)
- **A hub that is away longer than the index is valid** (21 days): the automation must not update from a stale index. The signature check of the store client already refuses an expired index; the automation inherits it.
