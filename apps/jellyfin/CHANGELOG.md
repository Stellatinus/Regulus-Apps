# Changelog of jellyfin

One section per released version, newest first. Nothing is released yet: `0.1.0-alpha.1` is the first draft.

## 0.1.0-alpha.1

First draft of the app, not tried on a real Docker yet.

- Jellyfin `12.4` (`jellyfin/jellyfin`), pinned by multi-architecture index digest (`amd64`, `arm64`).
- `config` and `cache` volumes, plus read-only `media` directory resource.
- Web interface on port `8096`.
