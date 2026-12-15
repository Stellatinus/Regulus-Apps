# Trilium Notes

[Trilium Notes](https://github.com/TriliumNext/Trilium) (the TriliumNext project) is a hierarchical note-taking app with a web interface. This app runs its server.

**State: draft, `0.1.0-alpha.1`, not released and not tried on a real machine.** The image was never started; see [decisions.md](decisions.md) for what was read and what was not. The `[Test]` issue of this app lists what must be checked on a real Docker.

## What it asks for

| | |
|---|---|
| Image | `triliumnext/trilium`, tag `v0.108.1`, pinned by the digest of its multi-architecture index (read from Docker Hub on 2026-12-15; the same digest answers on `ghcr.io`) |
| Port | `8080` (from the image's exposed ports) |
| Volume | `data` (role `data`): the notes database and Trilium's own backups |
| Runs as | its own user, `{{ app.uid }}` (not verified, see decisions.md) |
| Network | the LAN (`network.lan`) |
| Secrets | none: the password is chosen in the browser |

No resource (no directory of the machine), no GPU, no capability, no host path.

## Read this before you install it

**The first visitor sets the password.** Until someone has opened the page and chosen one, anybody who can reach port 8080 can. Open the page yourself right after the install, before you publish it or tell anyone.

## What works without a reverse proxy

The web interface over plain HTTP on the local network. Sync with the desktop and mobile clients is meant to go over HTTPS through the published address, which needs the reverse proxy manager (Regulus#296); that part is not designed here and not tried.

## Backup

The notes are a SQLite database, so the safe backup is with the app stopped (`backup: stop`, kept as a comment in `app.yaml` until Regulus accepts the key). Trilium also writes its own backups inside the data directory, and they are copied with it.
