# Changelog of adguard-home

One section per released version, newest first. Nothing is released yet: `0.1.0-alpha.1` is the first draft.

## 0.1.0-alpha.1

First draft of the app, not tried on a real Docker yet.

- AdGuard Home `v1.0.2` (`adguard/adguardhome`), pinned by multi-architecture index digest.
- Separate `work` (`data`) and `conf` (`configuration`) volumes.
- Publishes DNS (`53/tcp`, `53/udp`) and web UI (`3000/tcp`, `80/tcp`) with `NET_BIND_SERVICE`.
