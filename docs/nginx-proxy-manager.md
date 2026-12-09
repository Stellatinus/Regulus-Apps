# Nginx Proxy Manager as a suggested app (design)

**Status: DESIGN, 2026-12-09, Regulus-Apps#9. Recommendation: option 1 (a plain suggested, integrated app, no panel), which the maintainer's decision of 2026-12-08 already points to ("Nginx Proxy Manager works from its own portal"). Nothing is built and no manifest has been written; the facts about the upstream project below were **not** checked in this session (no network to it) and are marked.**

## The three options of the issue, and the choice

1. **A plain suggested app, no panel.** The administrator uses NPM's own interface. Needs nothing from Regulus beyond the app lifecycle. `publish` requests of other apps are **not** connected to it.
2. **App plus an NPM backend for the reverse proxy manager (Regulus#296):** `publish` requests become proxy hosts through NPM's API. That makes NPM a *backend*, which is a Regulus decision inside #296.
3. **App plus a read-only panel** (status, hosts, certificate expiry) as a widget, after Regulus#498.

**Choice: 1 now**, as flagged `integrated: true` ([store-listing.md](store-listing.md)) with `instructions` for what the person must do by hand. **2 is decided inside Regulus#296** once its backends are chosen. **3 waits** until widgets exist and NPM's API is read from upstream.

## The two-proxies problem, written where the person will see it

Regulus plans its own reverse proxy and certificates manager (Regulus#296: Caddy, Traefik, nginx), and `x-regulus.publish` is a request to **that** proxy. If NPM is installed as well, two programs want ports 80 and 443 and an app's `publish` request has no single owner. Therefore:

- the app's README and its `instructions` say so in plain words *before* install: **use NPM or the reverse proxy manager, not both on the same node**;
- the manifest asks for the host ports by name (`network.lan`, and a **named request** for 80 and 443, never a host path or a privilege: `AGENTS.md`), so Regulus's port conflict check (Regulus#745) can refuse a second owner of port 80 instead of the app failing at start;
- NPM does **not** use `publish` (it is a proxy, not a proxied app).

## Facts to verify when the app is written (not verified now)

| Question | Why it matters |
|---|---|
| Upstream is `jc21/nginx-proxy-manager`; the container exposes 80, 443 and an admin port (81) and keeps data and certificates in volumes | the manifest |
| The image **runs as root** and is built for it | `user: "{{ app.uid }}:{{ app.gid }}"` may not work: it may need its own handling, or `NET_BIND_SERVICE` only |
| Binding 80 and 443 needs `NET_BIND_SERVICE` (the one capability the container manager allows) and, with **rootless Podman**, a system setting (`ip_unprivileged_port_start`); Regulus prefers rootless Podman | a real friction to state in the README |
| **The first login uses default credentials upstream** | a published instance is open to whoever reaches it first: the `instructions` must start with *change the default user*, and a first-run step would be better (Regulus#761) |
| Whether NPM's **API** is a stable public interface and how it is authenticated | the only thing that decides option 2 or 3; read upstream before promising anything |
| Whether a **database** sidecar is needed (upstream supports SQLite and MariaDB) | one service or two; every image pinned |

## What follows

- An `[App] Nginx Proxy Manager` issue, with its own label and milestone, in the same form as the other apps (opened with this design: see the pull request). The directory `apps/nginx-proxy-manager/` is **not** created yet: the facts above come first, and a draft that cannot be checked would only look finished.
- Regulus#296 is told that NPM is an app, not a backend, and that a backend through its API is the open option 2.
- `catalog.yaml` for it will say `category: network`, `suggested: true`, `integrated: true`, `access` with the web panel (`provided_by: upstream`) and the API once its stability is known.
