# Store listing: categories, filters, "Suggested" and integrated apps (design)

**Status: DESIGN, 2026-12-09, Regulus-Apps#8 and #31. The `integrated` flag and the `instructions` are BUILT in `appctl`; the answers below are *proposed* except where marked *maintainer*.** The page that draws all this is Regulus' (Stellatinus/Regulus#793, #898, #906).

## #8: what was asked, and what has changed since

The issue proposed **two kinds of card**: *App* (a container the store installs) and *Integration* (a tool behind a manager, shown but not installable). The maintainer decided on **2026-12-08** that this is not how it works ([`decisions.md`](decisions.md), "Integrations are apps, flagged"):

- an integration is **an app with a high level of integration with Regulus**, flagged with a badge, **not a separate kind**;
- there are **no separate cards that cannot be installed**; Tailscale and restic stay as decided, **not apps and not cards** (Tailscale is preinstalled with a Settings section; restic is the backup manager's backend);
- the category list stays in **English** for now; translating it, and how new languages are added, is its own question (Stellatinus/Regulus#844).

So of the three questions of #8: (1) *two kinds* is **answered by that decision: no**; (2) the category list is kept as it is (below) and its Italian names are not written; (3) where the page lives is Regulus#793 (the Store) and #898 (the per-app page).

## What the data carries (built)

| Element of the page | Field of the index | Who decides |
|---|---|---|
| **Category** chip row | `category`, one of the closed list in `tools/appctl/catalog.go` | the maintainers, in a reviewed pull request |
| **Suggested** switch | `suggested` | the maintainers, in `catalog.yaml`; an app's own manifest cannot say it (it is not in `x-regulus`) |
| **Integrated** badge | `integrated: true` | the maintainers |
| search box | `title`, `sheet.tagline`, `sheet.description` | the client searches the text it already has |
| *Downloaded* / installed state | Regulus' own state | Regulus |

**The categories** are `backup`, `development`, `files`, `home`, `media`, `monitoring`, `network`, `productivity`, `security`, `tools`. A new one is a pull request that changes the list in `catalog.go` and [`decisions.md`](decisions.md). It stays a closed list so the filter does not fill with "Media", "media" and "Multimedia". Their display names in each language are Regulus' (Regulus#844).

**Who is `suggested`.** Only a pull request that edits `catalog.yaml` can set it, and every pull request is reviewed by a maintainer; so the maintainers decide, as the issue asked. If that is not enough (an app author who is not a maintainer proposing their own app), a `CODEOWNERS` rule on the `suggested:` line is the next step; it is a repository setting and not written here.

## #31: the integrated flag and the instructions (built)

```yaml
# catalog.yaml
integrated: true
instructions:
  - { en: "Open the panel on port 81 and change the default user.", it: "Apri il pannello sulla porta 81 e cambia l'utente predefinito." }
  - { en: "Add the address of this machine as a proxy host.", it: "Aggiungi l'indirizzo di questa macchina come proxy host." }
```

- `integrated` is a flag on the **app**, read from its newest version. The badge says *"integrated with Regulus: gives extra functions"*; the app stays usable from its own web panel.
- `instructions` are **steps shown at install**, per version, for where Regulus **cannot configure the integration itself**. Each is a text in both languages, at most 20, none starting with `TODO`. They are plain text: the dashboard numbers them.
- **What is not promised.** The issue asked to find out *whether Regulus can inject the configuration automatically* before promising it. Today **nothing in this repository can**: a manifest holds no call to the app's API, and an app's first-run step is Stellatinus/Regulus#761. So the flag is honest only together with the instructions, and an app that is `integrated` with no `instructions` is allowed only if Regulus does the configuration itself. For Nginx Proxy Manager see [nginx-proxy-manager.md](nginx-proxy-manager.md).

## Not decided

- The look of the badge and of the instructions step list (front end, separate).
- Whether `integrated` should say **with what** (the reverse proxy manager, the backup manager). A free `integrates_with: [reverse-proxy]` list would let the store link to the manager's page. Not added until a second integrated app exists.
- Whether *Suggested* should be a different list per Regulus edition or per node type. No.
