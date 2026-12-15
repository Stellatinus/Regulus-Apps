# Changelog of trilium-notes

One section per released version, newest first. The text under a version is what the release page and the store show. Nothing is released yet: `0.1.0-alpha.1` is the first draft.

## 0.1.0-alpha.1

First draft of the app, not tried on a real Docker yet.

- Trilium Notes (TriliumNext) 0.108.1, the multi-architecture image `triliumnext/trilium` pinned by digest (amd64, arm64, armv7).
- One data volume for the notes and Trilium's own backups.
- Listens on port 8080. The password is chosen in the browser at first start.
