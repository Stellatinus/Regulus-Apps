# Companion apps: updating parts that must stay in step (design)

**Status: DRAFT for the maintainer (2026-12-08), Regulus-Apps#18. Nothing here is decided and nothing is built.** Each point below answers one of the six of the issue with a **proposal** that the maintainer changes. Where this page and Regulus disagree, Regulus wins and one of them is a bug.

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

## What would be built, after agreement

| Where | What |
|---|---|
| This repository | the `companions` field in `catalog.yaml`: `appctl` validation and its tests, the index field, this page moved from draft |
| This repository | `apps/trilium-notes` with the first entry (#5) |
| Regulus (store) | show companions on the app's page and in the install and update dialogs |
| Regulus (update flow) | on an update, resolve the companions of the new version, name the nodes for a store-app partner, raise the two notifications (the sticky one is Regulus#756, which depends on the model of #690) |
| Regulus-Automations | `app-auto-update` skips an app with companions unless added by hand |

## Questions for the maintainer

1. **`catalog.yaml` or the manifest?** The proposal puts it in `catalog.yaml` so that Regulus does not have to change to accept it. Is that right, given that the hub must read it at update time (it can: from the index)?
2. **Are three `rule`s enough,** or should an author be able to say "this release breaks old partners" with a flag instead of changing `rule`? (A flag `breaks_older: true` per release would be simpler for an author and louder for an administrator.)
3. **Should the notification name an outside partner's version** when the author gives one in `range`, as something to check ("needs 0.98 to 0.99"), even though Regulus cannot verify it?
4. **Warn only, or warn and ask for a typed confirmation** when a partner *store app* on another node is known to be on an incompatible version?
5. **Exclusion from automatic update:** "excluded by default, the administrator adds it by hand" as proposed, or "allowed, with the sticky notification"?
6. **A name for it in the store:** "companions" is the issue's word. The dashboard text in English and Italian ("Used together with…") is Regulus' to write; is that wording right?
