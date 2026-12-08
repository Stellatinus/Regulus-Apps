# Store requests

**Status (2026-12-08): the form and the label exist; the importer that does most of the work (#19) does not yet.** Until it does, step 3 below is done by hand, the way [ntfy](../apps/ntfy/README.md) was.

A **store request** is what a person sends when they want an app in the Regulus Store: a custom app or an automated app they made in Regulus (Regulus#798, "Request to add it to the Store"), or a project they would like to see here. It is an **issue** in this repository. It is a request only: nothing is published from it, and nobody has to accept it.

## How one is made

- **From Regulus.** The button copies the text and opens GitHub's new-issue page of this repository with the title and the text filled in. The person submits it with their own account. **Regulus sends nothing and holds no token** (`docs/apps.md` in Regulus, "Store request").
- **By hand.** *New issue → Store request* shows a form with the same parts.

Either way the issue is called `[Store request] <name>`. A workflow ([`label-store-requests.yml`](../.github/workflows/label-store-requests.yml)) puts the label `store-request` on every issue with that title, because GitHub ignores the filled-in text of an address for an issue **form** and does not let someone without write access choose a label from the address.

## What a request contains

The text Regulus writes (`buildStoreRequest` in its dashboard) and the form ask for the same things:

| Part | What it is |
|---|---|
| Title | `[Store request] <name>`: the app's id |
| Description | one or two sentences, as the person wrote them |
| Source | the `https://` address of the project's Compose file or repository, the **reference** (tag or commit) and the path of the file |
| Made with | how it was made (for example "an automated app of Regulus"); absent in a hand-written request |
| Components | one row per service: image, container-side ports, where it mounts data |
| Settings | one row per option: service, kind (`env`, `port`, `volume`, `image`…), name, value, description |
| A JSON block | the same data for a machine: `regulus_store_request: 1`, `name`, `description`, `source`, `fields` (`kind`, `service`, `key`, `value`, `private`, `description`) |

**No private value.** A setting the person marked as private (or that Regulus found looks private: a secret by its name, an address of their machine, a path of their host) has its value replaced by `‹private information›` in the tables and is `null` in the JSON, with `"private": true`. The form has a box the person ticks to say nothing private was pasted. **A maintainer who sees a private value in a request edits it out of the issue at once** and tells the person; the history of an edited issue stays visible to everyone, so an exposed secret has to be treated as exposed (changed), not just hidden.

Descriptions are sent as written. What is **not** sent: the address of the person's machines, node names, passwords, anything the person flagged.

## How a request becomes an app

A request is a **starting point**, never the manifest. Regulus describes what a person set up on their machine; the app is what this repository publishes, reviewed.

1. **Triage.** A maintainer reads it. A request is declined, with the reason, when the software cannot be an app (it needs `privileged`, the host network, the Docker socket or a build: [what a manifest can never ask for](../README.md)), when its source cannot be pinned to a tag or a commit, or when it is already in the Store. Declined and accepted requests are closed with a comment, never deleted.
2. **Open the app's issue.** An accepted request gets an `[App] <name>` issue with its own label and milestone (`scripts/setup-github.sh`), as for every app (`README.md`, "Rules"). The request links to it.
3. **Draft.** The maintainer runs the importer on the request's **source at its reference** (`appctl import`, [Importing an app](app-import.md), #19): it maps the Compose file, resolves each image tag to the digest of its index and writes a draft with numbered **questions**. The request's tables are compared with the draft: a difference is a question for the author, not something to guess. **Until the importer exists** the draft is written by hand from the project's own Compose file, as ntfy was. Values in the request never go into the draft: a secret is always `{{ secret.<name> }}` and generated.
4. **Review.** The draft passes `appctl check -regulus` (the validator of Regulus), the report of the importer is pasted in the pull request, the Italian texts are written by a person, and the app follows the rules of this repository (one pull request, its documents, a `[Test]` issue when it needs a real machine).
5. **Release.** Only a tag publishes (`README.md`). The request is closed when the pull request is merged (`Closes #N` in it), and the author is told which version carries the app.

What is **not** promised: a time, or that an app is added. An app is software the maintainers have to keep up to date, because every image is pinned and a security fix upstream is a new release here.

## For maintainers

- The labels and the form are created by `scripts/setup-github.sh` (the label) and `.github/ISSUE_TEMPLATE/` (the form). Run the script again after this change: a label is not a file.
- A request from Regulus keeps working if the form changes, because it fills in the title and the text, not the form's fields. If Regulus should one day use the fields (`?template=store-request.yml&name=…`), that is a change in Regulus.
- Decision and its reasons: [`decisions.md`](decisions.md), "Store requests".
