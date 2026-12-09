# Companion apps: updating parts that must stay in step (design)

**Status (2026-12-09): the field is BUILT in `appctl` (Regulus-Apps#18): `companions` in `catalog.yaml` is validated, tested and carried by the index per version. The answers to the six questions of the issue are *proposed* (an agent wrote them; the maintainer changes them). Not built: the store display, the update dialog, the two notifications (Regulus), the skip in `app-auto-update` (Regulus-Automations). Nothing has run on a real hub.** Where this page and Regulus disagree, Regulus wins and one of them is a bug.

## The problem

Some software comes in parts that must be the same version, or compatible ones: Trilium Next has a **server** (an app here) and a **desktop** program (on someone's PC, not in Regulus). Updating the server alone can break sync or corrupt notes. The store has no way to say *"this app has partners"*, so an update of one part gives no hint about the others.

What the maintainer asked for (2026-12-06): a **standard field** in every store entry, usable by any app, and **two notifications** on an update of an app that has it: the usual "app updated", and a second one that **does not archive itself** and tells the administrator to update **every system where the app or its partner is installed** (the sticky notification itself is Regulus#756).

## 1. Field name and shape

An optional **`companions`** list in **`catalog.yaml`** of each app version. Not in `x-regulus`: Regulus reads it strictly and would refuse the manifest, and the field is for the store and for the update notification, which read the index (`docs/decisions.md`, "Store-only data lives in `catalog.yaml`"). It is per version, so the author of a release decides (point 3).

```yaml
# apps/trilium-notes/catalog.yaml
companions:
  - name: { en: Trilium Next desktop, it: Trilium Next desktop }
    kind: desktop                 # server | desktop | mobile | cli | other
    link: https://github.com/TriliumNext/Trilium/releases   # outside Regulus: a link is required
    # app: trilium-desktop       # OR an app of this store (an id); exactly one of app / link
    rule: same-minor              # same-version | same-minor | compatible-range
    range: ">=0.98 <0.100"        # only for compatible-range: the partner's versions, for people
    note:
      en: "Update every desktop and mobile client after the server; an old client may fail to sync."
      it: "Aggiorna ogni client desktop e mobile dopo il server; un client vecchio può non sincronizzare."
```

- **Validated** by `appctl check` (this is store-only data): `kind` from the closed list, exactly one of `app` and `link`, an `app` that exists in `apps/`, `link` an `https://` address, `range` only with `compatible-range`, `note` in English and Italian (it is shown to the administrator). The index carries `companions` for each version.
- **Shown** on the app's page in the store, before install ("Used together with: Trilium Next desktop, update both").
- **What `rule` means.** `same-version`: every release of this app affects the partner. `same-minor`: only a change of major or minor version does. `compatible-range`: the partner must be inside `range`; a release whose `range` is different from the previous release's is the one that affects it.

## 2. What the hub can know

| Partner | The hub knows | The notification says |
|---|---|---|
| **An app of this store** (`app:`) | which nodes have it installed, and at which version | "Update on: *node-a* (1.2.0), *node-c* (1.2.0)" and flags a node whose version breaks the rule |
| **Outside Regulus** (`link:`) | **nothing** | the author's `note` and the link, and, in plain words: *"Regulus cannot see this program. Check every computer where it is installed."* It never says it checked |

The second case is the common one (a desktop program), and the notification must not suggest otherwise.

## 3. When it fires

On an update of this app **to a version whose `companions` entry says it affects the partner by its `rule`** (point 1). A patch that does not touch the rule needs no second notification. **The manifest of the new version decides**, so an author can write `rule: same-version` for the one release that breaks old clients and go back to `same-minor` afterwards.

## 4. Version pinning: warn, or refuse?

**Warn first, never block**, as the issue proposes. A hub that knows a partner **store app** is on an incompatible version on another node shows that in the update dialog ("trilium-desktop 0.97 on *node-b* is outside the range"), and the administrator decides. A refusal would be a rule the hub cannot always enforce (it cannot see a program outside Regulus) and would give a false sense of safety. Revisit after real use.

## 5. Automatic updates

**An app with `companions` is excluded from silent automatic update by default** (Regulus-Apps#7, the guards of the automation): the administrator has to add it by hand, and the automation then **still raises the sticky notification** after every update. A silent update of half of a pair is the case the whole design exists to avoid.

## 6. Trilium Next as the first user

`apps/trilium-notes/catalog.yaml` gets one entry, **desktop** (`link:` to the project's releases, `same-minor`, the note above), when that app is written (#5). A mobile client is another entry of kind `mobile`. If a desktop app is ever offered in the store (a container cannot be a desktop program, so unlikely), the entry becomes `app:`.

## What is built, and what is not

| Where | What | State |
|---|---|---|
| This repository | `companions` in `catalog.yaml`: validated by `appctl check` (`kind`, exactly one of `app` and `link`, an `app` that has a directory, an `https` link, `range` only with `compatible-range` and required by it, a note in English and Italian, at most ten, no repeats); carried by the index per version; with tests (`sheet_test.go`) | built |
| This repository | the default `update.confirm: true` for an app with companions, computed by the index ([Regulus-Apps#30](decisions.md)) | built |
| This repository | `apps/trilium-notes` with the first entry (#5) | not built: the app is not written |
| Regulus (store) | show companions on the app's page and in the install and update dialogs | not built, Stellatinus/Regulus#906 for the data |
| Regulus (update flow) | resolve the companions of the new version, name the nodes for a store-app partner, raise the two notifications (the sticky one is Regulus#756, which depends on the model of #690) | not built |
| Regulus-Automations | `app-auto-update` skips an app whose `update.confirm` is true | not built |

## What the code decided where the proposal was silent

- **`companions` and `update` are per version**, in `catalog.yaml`, so the manifest of the new release decides.
- **The default confirm.** The index publishes `update: {confirm: true}` for a version with companions and no `update` of its own. An author who writes `update: {confirm: false}` explicitly **stands**: the proposal said "defaults to", not "cannot opt out". The administrator's choice stays Regulus' (Stellatinus/Regulus#845).
- **A companion that is an app of this store must exist** as a directory next to the app (the check refuses `app: ghost`), and cannot be the app itself.
- **At most ten**, none repeated (the same kind and the same target).
- **`range` is text for people**, never parsed: Regulus cannot check a program outside it.

## The six questions, with the answer taken (proposed, 2026-12-09)

1. **`catalog.yaml` or the manifest?** `catalog.yaml`. The hub reads it from the index at update time, so Regulus needs no change to accept the manifest.
2. **Are three `rule`s enough?** Yes for now; **no `breaks_older` flag**. The author changes `rule` for the release that breaks old partners and writes it back afterwards, which keeps one mechanism. Revisit if authors find it clumsy.
3. **Should the notification name an outside partner's version?** Yes: the `range` and the author's `note` are shown as *something to check*, with the sentence that Regulus cannot verify it.
4. **Warn only, or typed confirmation?** **Warn only.** A typed confirmation would suggest a safety the hub cannot give for a program it cannot see.
5. **Automatic update:** **excluded by default** (`update.confirm: true` by default), and the sticky notification is raised after every update of such an app, also when an administrator added it to the automation by hand ([auto-update.md](auto-update.md)).
6. **A name in the store:** keep *companions* in the data; the dashboard wording ("Used together with...") is Regulus' to write in both languages.

**Still open:** what an administrator sees when two nodes run different minor versions of a store-app partner and the update dialog is opened on a third; and whether Trilium's mobile client is its own entry or a note.
