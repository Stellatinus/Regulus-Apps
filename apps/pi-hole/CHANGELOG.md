# Changelog of pi-hole

One section per released version, newest first. Nothing is released yet: `0.1.0-alpha.1` is the first draft.

## 0.1.0-alpha.1

First draft of the app, not tried on a real Docker yet.

- Pi-hole `2026.11.0` (`pihole/pihole`), pinned by multi-architecture index digest.
- Generated `web_password` secret for `FTLCONF_webserver_api_password`.
- Publishes DNS (`53/tcp`, `53/udp`) and web admin (`80/tcp`, `/admin`) with `NET_BIND_SERVICE`.
