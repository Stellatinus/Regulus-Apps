# Decisions about the apps

Decisions that concern **every app** of this repository, or the repository itself. A decision about **one** app is in that app's own `apps/<id>/decisions.md`. The design of apps and the decisions of the core are in Regulus (`docs/apps.md`, `docs/decisions.md`); this file only records what was decided *here*. If a decision here contradicts Regulus, one of them is a bug: say so and fix the wrong one.

Each entry: **what was decided, why, and what follows from it.** Newest at the end of each section. A date is the day it was decided; "maintainer" means Giacomo Marra, who decides for the project. An entry marked **proposed** was written by an agent and waits for the maintainer.

## The repository

### The repository copies the structure of Regulus-Plugins (2026-11-29, maintainer)
**Decision:** Regulus-Apps has the same layout, rules, workflows and release model as Regulus-Plugins: a directory per app, a tag per release (`app/<id>/v<version>`), a signed index on GitHub Pages, `main` as the only long-lived branch, one pull request per issue. **Why:** one way to publish things, one way to review them, and the signing identity of each repository stays its own (the reasons are in Regulus-Plugins' `docs/decisions.md`: a core update must not be confused with an app release, and each app needs releases of its own). **Consequence:** the scripts and the tool were copied and renamed (`pluginctl` is `appctl`); what differs is below.

### An app is data, so there is nothing to build (2026-11-29)
**Decision:** a release packs `app.yaml`, `catalog.yaml`, the icon and the `widgets/` folder into one `<id>_<version>.tar.gz`, the same for every architecture; the program is the container image, pulled **by digest** when the app is installed. **Why:** `docs/apps.md` in Regulus: an app is a manifest, the runtime is a container. A package per architecture would carry nothing that differs. **Consequence:** no build job, no Go or UI tests in CI; the index has one `artifact` per version, not a list per os and arch. **Open:** whether the index should also list the images a version uses (it does, `images`, so the dashboard can show what will be pulled).

### The manifest rules copy a design, not a parser (2026-11-29)
**Decision:** `tools/appctl/manifest.go` checks `app.yaml` against `docs/apps.md` and the container manager's rules (`docs/managers-and-apps.md`, "Containers"): an `x-regulus` key it does not know is refused, an image must have a digest, nothing privileged, no host network, one capability (`NET_BIND_SERVICE`), no devices, no runtime socket, no host path, no secret written as a value, titles and descriptions in English and Italian. **Why:** an app that Regulus would refuse must not reach the index. **Consequence:** the rules can drift from the real parser, which does not exist; when Regulus builds it the fix is the one of Regulus#500 for plugins (a `regulus app check` that CI runs). **Not checked:** that a digest exists in its registry, that the image is the one the app claims, that a healthcheck works.

### Store-only data lives in `catalog.yaml`, not in the manifest (2026-11-29)
**Decision:** each app has a `catalog.yaml` with `category`, `suggested` and `upstream`, outside `app.yaml`. **Why:** Regulus reads `x-regulus` strictly, so a key added to it for the store would make Regulus refuse the manifest until Regulus is changed; the plugin repository keeps proposed keys as comments for the same reason. **Consequence:** the index carries these fields; the store client reads the index, not the manifest, to filter. If Regulus later wants them in the manifest, moving them is a change of `appctl` only.

### Categories (2026-11-29, proposed)
**Decision:** the categories are `backup`, `development`, `files`, `home`, `media`, `monitoring`, `network`, `productivity`, `security`, `tools`; adding one is a pull request that changes the list in `tools/appctl/manifest.go` and this entry. **Why:** a closed list keeps the store filter usable and stops "Media", "media" and "Multimedia". **Open:** the list is a first guess to be judged against the apps that exist (Stellatinus/Regulus-Apps#8), and the Italian names are Regulus' to translate.

## Automatic updates

### Automatic updates are an automation installed on first use (2026-11-29, maintainer; details proposed)
**Decision (maintainer):** an administrator can choose to update apps automatically: **which apps, and when**. The behaviour is an **automation**, `app-auto-update` (Regulus-Automations), installed the first time automatic updates are turned on for any app, and **the administrator is warned that it will be installed**. **Why:** one mechanism for anything that runs by itself, visible and removable in the Automations page, instead of a hidden scheduler in the apps code. **Consequence:** the apps repository does not contain the update logic; it contains the apps the automation updates.

**Proposed, to be agreed:**
- **One source of truth.** `docs/apps.md` in Regulus says each app has an update mode (`manual`, `download`, `automatic`) and a maintenance window. With the automation, the `automatic` mode of an app **is** "this app is in the automation's `apps` parameter", and the window is its `window` parameter. The Apps page shows the mode and writes the parameter; there is not a second list. Without this, an app could be `automatic` in one place and absent in the other.
- **The warning** names what is installed (the automation, its version, the permission `apps.update` it asks for), says it can be seen and removed in Automations, and is asked once; later apps join the same automation. Turning off the last app does not remove the automation: removing is a separate act.
- **What it may do:** update to a *newer manifest version of the catalog*, inside the window, with the rollback of `docs/apps.md` (restore the old definition if the app is not healthy within its check period). **What it must not do:** apply a new digest of the same tag (a notice, not an install: that rule of `docs/apps.md` does not change), update to a version of a less stable channel than the app's, or update an app whose manifest asks for a new permission or resource (that needs an administrator: it is a notice).
- **Every run is audited** (`app_updated`, `app_update_rolled_back`), and a failure is a notification, not a retry loop.
- **Redundant hub:** the automation's parameters are part of the hub's replicated state, so the hub that answers after a switch runs the same updates once, not twice (Regulus#103).
**Open:** all of the above; the automation format itself (Regulus#476, Regulus-Automations); whether an app can declare that it must never be updated automatically (a database with a major migration).

## Suggested apps and integrations

### Tailscale is not an app: it is preinstalled and has a Settings section (2026-11-29, maintainer)
**Decision:** Regulus ships Tailscale preinstalled from the start and manages it in a **VPN section of Settings**, as the backend of the VPN manager (Regulus#291). **Why:** it is part of what Regulus provides, not software an administrator chooses to add. **Consequence:** nothing for it in this repository; the work is Stellatinus/Regulus#589, which also asks how "preinstalled" works for an installation of the previous version. In the store it is at most an **Included** card (below).

### restic is an integration of the backup manager, and its REST server waits (2026-11-29, maintainer)
**Decision:** restic stays the backup backend (Regulus#295) and is not an app. The restic **REST server** as an app is **left for later** and is not decided. **Why:** restic is a program Regulus drives; the REST server is a container that would be a backup destination, alongside the backup node (#166). **Consequence:** an `[App]` issue is opened when #295 reaches destinations, not before.

### Nginx Proxy Manager is still open (2026-11-29)
**Decision:** none. nginx is already one of the three reverse proxy backends of Regulus#296, and a built-in module allowed on a hub; Nginx Proxy Manager is a container with its own web interface around nginx, so it overlaps with that backend, not with the idea of using nginx. **Open:** whether it is also offered as an app, and if so how it avoids two programs on ports 80 and 443 (Stellatinus/Regulus-Apps#9; recommendation: a plain suggested app, no panel, a README that warns).

### Integrations are listed in the Apps store (2026-11-29, maintainer; details proposed)
**Decision (maintainer):** the store has an **Integrations** part, inside the Apps store: software that is not Regulus's own code. **Proposed, to be agreed:** *listing* and *managing* are two things. A card that is a real container (a later REST server, Nginx Proxy Manager if chosen) is managed from the Apps section like any app. A card for something that comes with Regulus (Tailscale, restic behind the backup manager) shows **Included**, its detected state, and a link to where its function is managed (Settings > VPN, the backup manager), with no install, update or remove button. **Why:** an Apps page that offered to remove the preinstalled VPN would contradict "preinstalled". **Open:** `catalog.yaml` gets a `kind` field only when this is agreed (Stellatinus/Regulus-Apps#8); no directory exists for an included integration, since Regulus draws its card, not an app manifest.

### Apps can be installed on the hub, as an option (2026-11-29, maintainer)
**Decision (maintainer):** installing apps on the hub is an option the administrator turns on or off, not forbidden by design. **Why:** the hub is a node like the others for this purpose, and the rule of `docs/hub-redundancy.md` (a pure-hub hosts nothing, except built-in modules such as nginx and Tailscale) already allows it when the hub is not pure. **Consequence:** what happens to those apps on a redundant hub (lost, restored from a backup, or on shared storage) is not designed: Stellatinus/Regulus#590. **An earlier text of this repository said Regulus "does not install host packages"; that was the wrong frame** (there is no host: there are a hub and other nodes) and it is removed. What is true is only that Regulus detects Docker or Podman and does not install them.

## Open

- **Repository settings** (protected `main`, the `app-release` environment, Pages, tag rules) are not files and not set (Stellatinus/Regulus-Apps#1); the first release needs them.
- **The index format** is a proposal until Regulus has a client for it (Regulus#475).
- **Who updates the digests.** Every image is pinned, so a security fix upstream is a pull request here. Whether Dependabot or Renovate opens them, and who reviews them, is not decided.
- **The restic REST server as an app,** later (see above).
- **Third-party app sources** are not designed (the trust question of Regulus-Plugins#3 applies to apps too). The custom app (a user's own Compose file) does not come from a source: its design is an issue.
- **Features go in the verification lists** (`docs/verified-systems.md` in Regulus) when Regulus builds the lifecycle: the first app that installs on a real Docker is a `[Test]` issue there, not here.
