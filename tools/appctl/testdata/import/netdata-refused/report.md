# Import of netdata from https://raw.githubusercontent.com/netdata/netdata/v2.8.0/packaging/docker/README.md (v2.8.0), 2026-12-08

The page: tag v2.8.0, SHA-256 da384f7063b5c8370f9ab523755f41c9548350b298874fd204577f1efd303cf5, read at 2026-12-08T10:00:00Z. The Compose file is block 1, lines 6-45 of the page.

## Images

none

## Mapped

- `netdata` `restart`: kept as written
- `netdata` `volumes`: named volume netdataconfig at /etc/netdata became {{ volume.netdataconfig }}
- `netdata` `volumes`: named volume netdatalib at /var/lib/netdata became {{ volume.netdatalib }}
- `netdata` `volumes`: named volume netdatacache at /var/cache/netdata became {{ volume.netdatacache }}
- `netdata` `volumes`: bind mount /etc/passwd at /host/etc/passwd became {{ volume.passwd }}
- `netdata` `volumes`: bind mount /etc/group at /host/etc/group became {{ volume.group }}
- `netdata` `volumes`: bind mount /etc/os-release at /host/etc/os-release became {{ volume.os-release }}
- `netdata` `volumes`: bind mount /var/log at /host/var/log became {{ volume.log }}

## Dropped

- `version`: the obsolete Compose version key; Regulus accepts and ignores it
- `netdata` `container_name`: netdata: Regulus chooses the names of the containers
- `netdata` `volumes`: the bind mount of /etc/localtime (the machine's time zone)

## Refused

- `netdata` `pid`: the host's process namespace is not shared
- `netdata` `network_mode`: network_mode host is refused: host and shared network modes bypass the firewall
- `netdata` `cap_add`: the capability SYS_PTRACE is refused (only NET_BIND_SERVICE is allowed)
- `netdata` `cap_add`: the capability SYS_ADMIN is refused (only NET_BIND_SERVICE is allowed)
- `netdata` `security_opt`: the security option "apparmor:unconfined" is refused (only no-new-privileges)
- `netdata` `volumes`: the mount option "rslave" is not accepted (only ro and rw)
- `netdata` `volumes`: the bind mount of /proc: /proc is the machine's own, never given to an app
- `netdata` `volumes`: the bind mount of /sys: /sys is the machine's own, never given to an app
- `netdata` `volumes`: the bind mount of /var/run/docker.sock: the container runtime's socket is never given to an app
- `netdata` `volumes`: the bind mount of /run/dbus: /run is the machine's own, never given to an app

Nothing was written.

## Questions

Nothing was written, so no default was taken: these are what a draft of this file would ask.

**Q1** (id) The app id: no -id was given, so the repository's name netdata was proposed. It is the directory, the Compose project name and the id in the index.
Options: netdata; another (use -id). Default taken: netdata.

**Q2** (netdata x-regulus.volumes.netdataconfig) Role of the volume netdataconfig (from netdataconfig): configuration and data are backed up, a cache is not. The default is data: losing data is worse than backing up a cache.
Options: configuration; data; cache. Default taken: data.

**Q3** (netdata x-regulus.volumes.netdatalib) Role of the volume netdatalib (from netdatalib): configuration and data are backed up, a cache is not. The default is data: losing data is worse than backing up a cache.
Options: configuration; data; cache. Default taken: data.

**Q4** (netdata x-regulus.volumes.netdatacache) Role of the volume netdatacache (from netdatacache): configuration and data are backed up, a cache is not. The default is data: losing data is worse than backing up a cache.
Options: configuration; data; cache. Default taken: data.

**Q5** (netdata volumes) Is /etc/passwd a directory of the app's own, or of the machine (a media library, say)? The first is a volume. A directory of the machine is a resource, which Regulus does not accept yet (Regulus#739); the draft writes a volume either way.
Options: the app's own (volume); of the machine (resource, not accepted yet). Default taken: the app's own (volume).

**Q6** (netdata x-regulus.volumes.passwd) Role of the volume passwd (from /etc/passwd): configuration and data are backed up, a cache is not. The default is data: losing data is worse than backing up a cache.
Options: configuration; data; cache. Default taken: data.

**Q7** (netdata volumes) Is /etc/group a directory of the app's own, or of the machine (a media library, say)? The first is a volume. A directory of the machine is a resource, which Regulus does not accept yet (Regulus#739); the draft writes a volume either way.
Options: the app's own (volume); of the machine (resource, not accepted yet). Default taken: the app's own (volume).

**Q8** (netdata x-regulus.volumes.group) Role of the volume group (from /etc/group): configuration and data are backed up, a cache is not. The default is data: losing data is worse than backing up a cache.
Options: configuration; data; cache. Default taken: data.

**Q9** (netdata volumes) The file mounts /etc/localtime to give the container the machine's time zone. A file of the machine cannot be mounted (Regulus#739); the mount was left out.
Options: set TZ as a fixed value; set TZ as a setting (#17); leave UTC. Default taken: leave UTC.

**Q10** (netdata volumes) Is /etc/os-release a directory of the app's own, or of the machine (a media library, say)? The first is a volume. A directory of the machine is a resource, which Regulus does not accept yet (Regulus#739); the draft writes a volume either way.
Options: the app's own (volume); of the machine (resource, not accepted yet). Default taken: the app's own (volume).

**Q11** (netdata x-regulus.volumes.os-release) Role of the volume os-release (from /etc/os-release): configuration and data are backed up, a cache is not. The default is data: losing data is worse than backing up a cache.
Options: configuration; data; cache. Default taken: data.

**Q12** (netdata volumes) Is /var/log a directory of the app's own, or of the machine (a media library, say)? The first is a volume. A directory of the machine is a resource, which Regulus does not accept yet (Regulus#739); the draft writes a volume either way.
Options: the app's own (volume); of the machine (resource, not accepted yet). Default taken: the app's own (volume).

**Q13** (netdata x-regulus.volumes.log) Role of the volume log (from /var/log): configuration and data are backed up, a cache is not. The default is data: losing data is worse than backing up a cache.
Options: configuration; data; cache. Default taken: data.

**Q14** (x-regulus.description) Title and description: the draft has the id as the title and a TODO as the description, in English and in Italian. A person who speaks Italian must write the Italian text; the importer never invents it.
Default taken: TODO.

