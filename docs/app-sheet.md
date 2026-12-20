# The app sheet: `catalog.yaml`

**Status: built in `appctl` (Regulus-Apps#32), 2026-12-09. Nothing here has run in CI or been read by Regulus yet.** The shape is the maintainer's request of 2026-12-09; every field name and limit below is a **proposal** until the store page of Regulus (Stellatinus/Regulus#906) reads it. Where this page and Regulus' `docs/apps.md` disagree, Regulus' page wins and one of them is a bug.

## What it is

Every app directory has three kinds of file, and each answers one question:

| File | Question | Who reads it |
|---|---|---|
| `app.yaml` | **How is the app run?** Compose plus `x-regulus` | Regulus, strictly |
| `settings.yaml` | **What can be configured?** every option, with type and default ([app-settings.md](app-settings.md)) | the store form; carried by the index |
| `catalog.yaml` | **What is the app?** the sheet: a description, links, needs, interfaces, how it updates | the store page; carried by the index |

`catalog.yaml` is **data, not code**. The page of an app in the store, the install dialog, the update dialog and a [quick deploy](quick-deploy.md) are all drawn from it as the index carries it. Nothing app-specific is written in Regulus. It is outside `x-regulus` on purpose: Regulus reads `x-regulus` strictly, so a key added for the store would make Regulus refuse the manifest ([decisions.md](decisions.md), "Store-only data lives in `catalog.yaml`").

`appctl check` reads it **strictly**: a key that is not in this page is an error. A text a person reads must exist in English (`en`) and in Italian (`it`) and must not start with `TODO` (the importer writes `TODO` where it cannot know, so a draft cannot pass `check` until a person writes the text).

## The fields

Everything except the first four is optional. An app with only the first four is valid (ntfy had only these before).

```yaml
regulus: ">=0.7.0-beta.4"   # the Regulus versions it works with (required)
category: tools              # a closed list, see store-listing.md (required)
suggested: true              # decided by the maintainers, never by the app (required)
upstream: https://ntfy.sh    # the project's own page, https (required)

integrated: true             # a badge: a high level of integration with Regulus (#31)
instructions:                # steps shown at install when Regulus cannot configure it itself (#31)
  - { en: "...", it: "..." }
update: { confirm: true }    # the author's default: ask before updating (#30)
companions: [ ... ]          # parts that must be updated together (#18, companion-apps.md)

sheet:                       # the page of the app
  tagline:     { en: "...", it: "..." }      # one line, at most 120 characters
  description: { en: "...", it: "..." }      # a few sentences, plain text, at most 4000 characters
  license: Apache-2.0 OR GPL-2.0-only        # an SPDX identifier or expression
  links:
    home: https://ntfy.sh                    # required
    source: https://github.com/binwiederhier/ntfy
    docs: https://docs.ntfy.sh
    support: https://github.com/binwiederhier/ntfy/issues
    changelog: https://github.com/binwiederhier/ntfy/releases
  logo: { url: https://... }                 # OR { file: icon.svg }, the icon of x-regulus.icon
  screenshots:                               # at most 10, see below
    - url: https://...
      source: https://github.com/.../docs/static/img   # the page that holds it
      caption: { en: "...", it: "..." }
      alt:     { en: "...", it: "..." }

internet:
  runtime: optional          # none | optional | required, while the app runs
  why: { en: "...", it: "..." }   # required unless none

access:                      # how a person or Regulus can talk to the app
  interfaces:
    - kind: web              # web | rest-api | graphql | grpc | websocket | webhook | mqtt | cli | custom
      name: { en: Web app, it: App web }
      provided_by: upstream  # upstream | regulus
      auth: user             # none | token | user | session (optional)
      docs: https://...      # optional
      note: { en: "...", it: "..." }   # required for kind custom

requirements:                # hints for the page, not enforced by Regulus
  architectures: [amd64, arm64]
  memory_mib: 256
  disk_mib: 512
```

### Why each part exists

- **`sheet`** is what the maintainer asked for: *a description, a URL for the logo or a vector, and a card that describes the app without code*. The description is plain text (no Markdown, no HTML): the dashboard decides how it looks, and a field that cannot carry markup cannot carry a script.
- **`internet`** answers "does it need the internet to work?" Installing always needs the registry, so that is not asked; `runtime` is about the running app. `none` means it works with no internet at all, `optional` means some features need it, `required` means it does not start or work without.
- **`access`** answers "how do we talk to it?", the question of the maintainer's list: a web panel, an API (with the link to its documentation), a command. **`provided_by`** separates what the **upstream project** gives from what **Regulus adds** that the upstream repository does not (a notification channel, a widget, a custom integration): the second kind is `custom`, always with a note, so the page can say "this is something Regulus does, not the project".
- **`requirements`** is for the page ("runs on amd64 and arm64"); the real requirement of the container runtime is added by Regulus to every app, and a GPU or a directory is a **named resource** of the manifest, never written here.
- **`update.confirm`** and **`companions`** are the author's words about an *update*; the index carries them **per version**, because the author of a release decides ([companion-apps.md](companion-apps.md), point 3).

### Screenshots: links, never files

The maintainer's rule: screenshots come from the **upstream project's own repository or site**; this repository does not store them and no machine ever downloads them.

- `url` is an `https` address of the image on the project's side, `source` is the page that holds it (a repository directory, a documentation page), so a reviewer can see where it came from and whether it is still there.
- The index carries the **addresses**. The dashboard shows them **in the browser of the person looking at the store page**; they are not fetched by the hub, not stored, and not part of the package. Installing an app never touches them. (Whether the hub should proxy them for the viewer's privacy is open: Regulus#906.)
- A maintainer, or the person who asks for an app, tags the images to show ("use these three"). Nobody writes an address from memory: it is copied from the project's page and checked to exist (`appctl check` checks the **shape**, not that the address answers; the check against the network is part of the review).
- Alt text is required in both languages, because the page must work for a person who cannot see the image.
- **Not decided:** a size or a number of pixels. The limit is the count (ten).

## What `appctl` does with it

| Where | What |
|---|---|
| `appctl check` | validates the file strictly; a `sheet.logo.file` must be `x-regulus.icon` (only that file is packaged); a companion that is an app of this store must have a directory |
| `appctl index` | writes the sheet into the **app** entry (from the newest version, any channel: `integrated`, `sheet`, `internet`, `access`, `requirements`) and `instructions`, `update`, `companions` into each **version** |
| the package | `catalog.yaml` is in the archive, and a copy is a release asset (`<id>_<version>_catalog.yaml`) from which the index is built |
| `appctl import` | writes the four required fields, `sheet` (`links.home` and `links.source` from the repository address, `TODO` texts and license, no screenshot), `internet`, `access`, and `requirements.architectures` (from the image index platforms); fails `appctl check` until a person writes the texts |

An app that has none of the new fields produces the same index it did before (the fields are `omitempty`); a client that does not know them ignores them.

## The contract with Regulus

The store page (Stellatinus/Regulus#906) reads exactly these fields of an index entry and nothing else from this repository:

| Page part | Field of the index |
|---|---|
| title, tagline, long description, license | `title`, `sheet.tagline`, `sheet.description`, `sheet.license` |
| icon or logo | `sheet.logo` |
| links | `sheet.links` |
| screenshots | `sheet.screenshots` |
| badges | `category`, `suggested`, `integrated`, the channel and `yanked` of a version, `tested` |
| "needs the internet" | `internet` |
| "how to use it" | `access.interfaces` |
| "what it will ask for" | `versions[].permissions`, `versions[].images`, `requirements`; the ports, volumes and resources are read from the manifest the install dialog already shows |
| "install steps" | `versions[].instructions` |
| "used together with" | `versions[].companions` |
| "ask before updating" | `versions[].update.confirm` |
| the settings the install will ask | `versions[].settings` ([app-settings.md](app-settings.md)) |
| quick deploy | `versions[].quick_deploy`, `versions[].required_inputs` ([quick-deploy.md](quick-deploy.md)) |

A client must tolerate a missing field and an unknown one, and fall back to English when a text lacks a language.

## Not decided

- The look of the page, the gallery and the badges: the front end is being rebuilt on components and is a separate issue.
- Whether `description` may later hold a restricted subset of Markdown. Plain text until a need is shown.
- Whether a logo file other than `x-regulus.icon` should be packaged. Today only the icon is; a `url` needs nothing.
- Who checks that a screenshot still exists: today the review; a periodic job could, and would be its own issue.
