# Import of refused from https://raw.githubusercontent.com/example/refused/v1.0.0/compose.yaml (v1.0.0), 2026-12-08

The file: tag v1.0.0, SHA-256 582b7247eb2449ed64855210959a1add3e51764859d40b74d40c62bab4df7161, read at 2026-12-08T10:00:00Z.

## Images

none

## Mapped

- `app` `restart`: the file has none: unless-stopped was added
- `other` `restart`: the file has none: unless-stopped was added

## Dropped

none

## Refused

- `app` `privileged`: privileged mode gives the container the whole machine
- `app` `build`: an app uses a published image; a build runs code from the file
- `app` `devices`: a device is a declared resource, not a line in a file
- `app` `env_file`: a file the importer would have to fetch and trust is never followed
- `app` `network_mode`: network_mode host is refused: host and shared network modes bypass the firewall
- `app` `volumes`: the bind mount of /var/run/docker.sock: the container runtime's socket is never given to an app
- `app` `brand_new_key`: this key is not in the mapping table: a new Compose key must never let something through by being new
- `other` `extends`: a file the importer would have to fetch and trust is never followed

Nothing was written.

## Questions

Nothing was written, so no default was taken: these are what a draft of this file would ask.

**Q1** (id) The app id: no -id was given, so the repository's name refused was proposed. It is the directory, the Compose project name and the id in the index.
Options: refused; another (use -id). Default taken: refused.

**Q2** (x-regulus.description) Title and description: the draft has the id as the title and a TODO as the description, in English and in Italian. A person who speaks Italian must write the Italian text; the importer never invents it.
Default taken: TODO.

