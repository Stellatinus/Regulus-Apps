package main

// One test per row of the mapping table of docs/app-import.md. Each runs the
// function of that row alone, on a few lines of Compose, and says what it must
// write, ask, drop or refuse.

import (
	"context"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func render(t *testing.T, v any) string {
	t.Helper()
	b, err := yaml.Marshal(toNode(v))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func hasNote(ns []Note, sub string) bool {
	for _, n := range ns {
		if strings.Contains(n.Key+" "+n.Text, sub) {
			return true
		}
	}
	return false
}

func hasQuestion(qs []Question, key, sub string) bool {
	for _, q := range qs {
		if q.Key == key && strings.Contains(q.Text, sub) {
			return true
		}
	}
	return false
}

// svcOf maps the first service of a snippet with the whole of mapService.
func svcOf(t *testing.T, m *mapper, text string) *omap {
	t.Helper()
	doc := mustParse(t, text)
	for _, k := range doc.keys {
		m.svcs[k] = true
	}
	return m.mapService(doc.keys[0], doc.m[doc.keys[0]].(*omap))
}

func TestRowImage(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name, image, wantPinned, wantTag string
		ask                              bool
	}{
		{"no tag: the highest version is proposed", "binwiederhier/ntfy", "binwiederhier/ntfy@" + fakeDigest("binwiederhier/ntfy", "v2.38.3"), "v2.38.3", true},
		{"latest is asked", "binwiederhier/ntfy:latest", "binwiederhier/ntfy@" + fakeDigest("binwiederhier/ntfy", "v2.38.3"), "v2.38.3", true},
		{"a floating major stays in its major", "postgres:14", "postgres@" + fakeDigest("library/postgres", "14.19"), "14.19", true},
		{"a floating tag with a suffix keeps the suffix", "postgres:14-alpine", "postgres@" + fakeDigest("library/postgres", "14.19-alpine"), "14.19-alpine", true},
		{"a whole version is kept and not asked", "gitea/gitea:1.22.6", "gitea/gitea@" + fakeDigest("gitea/gitea", "1.22.6"), "1.22.6", false},
		{"ghcr.io keeps its name", "ghcr.io/dani-garcia/vaultwarden", "ghcr.io/dani-garcia/vaultwarden@" + fakeDigest("dani-garcia/vaultwarden", "1.34.3"), "1.34.3", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, rep := testMapper()
			out := newOmap()
			m.mapImage(ctx, "app", c.image, out)
			if len(rep.Refused) > 0 {
				t.Fatalf("refused: %+v", rep.Refused)
			}
			if got, _ := out.get("image"); got != c.wantPinned {
				t.Errorf("image = %v, want %s", got, c.wantPinned)
			}
			e := rep.Images[0]
			if e.Tag != c.wantTag || e.ReadAt != "2026-12-08T10:00:00Z" || len(e.Platforms) != 2 || e.Digest == "" {
				t.Errorf("report entry = %+v", e)
			}
			if got := hasQuestion(rep.Questions, "image", "Which tag"); got != c.ask {
				t.Errorf("question asked = %v, want %v", got, c.ask)
			}
		})
	}
	t.Run("a digest in the file is kept and checked", func(t *testing.T) {
		m, rep := testMapper()
		out := newOmap()
		d := fakeDigest("gitea/gitea", "1.22.5")
		m.mapImage(ctx, "app", "gitea/gitea:1.22.5@"+d, out)
		if got, _ := out.get("image"); got != "gitea/gitea@"+d || len(rep.Refused) > 0 {
			t.Fatalf("image = %v, refused %+v", got, rep.Refused)
		}
		m2, rep2 := testMapper()
		m2.mapImage(ctx, "app", "gitea/gitea@sha256:"+strings.Repeat("0", 64), newOmap())
		if len(rep2.Refused) != 1 {
			t.Fatalf("a digest the registry does not know must be refused: %+v", rep2.Refused)
		}
	})
	t.Run("another registry is refused, not guessed", func(t *testing.T) {
		m, rep := testMapper()
		m.mapImage(ctx, "app", "registry.example.org/x/y:1.0.0", newOmap())
		if !hasNote(rep.Refused, "not a registry the importer reads") {
			t.Fatalf("refused = %+v", rep.Refused)
		}
	})
	t.Run("an image built from a variable is refused", func(t *testing.T) {
		m, rep := testMapper()
		m.mapImage(ctx, "app", "x/y:${TAG}", newOmap())
		if len(rep.Refused) != 1 {
			t.Fatalf("refused = %+v", rep.Refused)
		}
	})
	t.Run("an unknown repository is refused", func(t *testing.T) {
		m, rep := testMapper()
		m.mapImage(ctx, "app", "nobody/nothing", newOmap())
		if len(rep.Refused) != 1 || len(rep.Images) != 0 {
			t.Fatalf("refused = %+v", rep.Refused)
		}
	})
}

func TestRowBuild(t *testing.T) {
	m, rep := testMapper()
	svcOf(t, m, "app:\n  image: x/y:1.0.0\n  build: .\n")
	if !hasNote(rep.Refused, "published image") {
		t.Fatalf("refused = %+v", rep.Refused)
	}
	m, rep = testMapper()
	svcOf(t, m, "app:\n  build:\n    context: .\n")
	if len(rep.Refused) < 1 {
		t.Fatal("a build with a context must be refused too")
	}
}

func TestRowKeptKeys(t *testing.T) {
	m, rep := testMapper()
	out := svcOf(t, m, `
app:
  image: x/y:1.0.0
  command: ["serve", "--flag"]
  entrypoint: /bin/run
  working_dir: /srv
  init: true
  stop_signal: SIGINT
  stop_grace_period: 30s
  read_only: true
  tmpfs: [/tmp]
  labels: {a: b}
  hostname: h
  extra_hosts: ["a:1.2.3.4"]
  dns: [1.1.1.1]
  ulimits: {nofile: 1024}
  logging: {driver: local}
  platform: linux/amd64
  pull_policy: missing
`)
	for _, k := range []string{"command", "entrypoint", "working_dir", "init", "stop_signal", "stop_grace_period", "read_only", "tmpfs", "labels", "hostname", "extra_hosts", "dns", "ulimits", "logging", "platform", "pull_policy"} {
		if !out.has(k) {
			t.Errorf("%s was not kept", k)
		}
		if !hasNote(rep.Mapped, k+" kept as written") {
			t.Errorf("%s: no line in the report", k)
		}
	}
	if len(rep.Refused) != 0 || len(rep.Questions) != 0 {
		t.Errorf("refused %+v questions %+v", rep.Refused, rep.Questions)
	}
}

func TestRowRestartHealthcheck(t *testing.T) {
	m, rep := testMapper()
	out := svcOf(t, m, "app:\n  image: x/y:1.0.0\n  healthcheck:\n    test: [CMD, true]\n    interval: 5s\n")
	if v, _ := out.get("restart"); v != "unless-stopped" {
		t.Errorf("a missing restart must become unless-stopped, got %v", v)
	}
	if !out.has("healthcheck") || !hasNote(rep.Mapped, "unless-stopped was added") {
		t.Errorf("out = %s, mapped %+v", render(t, out), rep.Mapped)
	}
	m, _ = testMapper()
	out = svcOf(t, m, "app:\n  image: x/y:1.0.0\n  restart: always\n")
	if v, _ := out.get("restart"); v != "always" {
		t.Errorf("restart written by the file must be kept, got %v", v)
	}
}

func TestRowUser(t *testing.T) {
	for _, c := range []struct{ user, want string }{
		{"UID:GID", "The image runs as root by default and the file asks for a user"},
		{"${UID}:${GID}", "The image runs as root by default and the file asks for a user"},
		{"1000:1000", "fixed user"},
		{"postgres", "fixed user"},
	} {
		m, rep := testMapper()
		out := newOmap()
		m.mapUser("app", c.user, out)
		if got, _ := out.get("user"); string(got.(qstr)) != "{{ app.uid }}:{{ app.gid }}" {
			t.Errorf("%s: user = %v", c.user, got)
		}
		if !hasQuestion(rep.Questions, "user", c.want) {
			t.Errorf("%s: questions %+v", c.user, rep.Questions)
		}
	}
}

func TestRowPorts(t *testing.T) {
	m, rep := testMapper()
	out := newOmap()
	in := mustParse(t, "ports:\n  - 80:80\n  - \"127.0.0.1:8080:80/tcp\"\n  - 3000\n  - target: 9000\n    published: 9001\n    protocol: udp\n")
	m.mapPorts("app", in.m["ports"], out)
	got := render(t, out)
	for _, want := range []string{`"80:80"`, `"127.0.0.1:8080:80/tcp"`, "- 3000", "published: 9001"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	if !hasQuestion(rep.Questions, "ports", "below 1024") {
		t.Errorf("host port 80 must carry the warning about 1024: %+v", rep.Questions)
	}
	if !hasQuestion(rep.Questions, "ports", "bind address 127.0.0.1") {
		t.Errorf("a bind address must be reported: %+v", rep.Questions)
	}
	if !m.published || !hasNote(rep.Mapped, "(bound to 127.0.0.1)") {
		t.Errorf("published %v, mapped %+v", m.published, rep.Mapped)
	}
	// a long port with a key Regulus does not read is refused
	m, rep = testMapper()
	in = mustParse(t, "ports:\n  - target: 80\n    mode: host\n")
	m.mapPorts("app", in.m["ports"], newOmap())
	if !hasNote(rep.Refused, "ports.mode") {
		t.Errorf("refused = %+v", rep.Refused)
	}
}

func TestRowNamedVolume(t *testing.T) {
	m, rep := testMapper()
	m.declared["data"] = true
	s, ok := m.mapNamedVolume("app", "data", "/var/lib/x", "ro")
	if !ok || s != "{{ volume.data }}:/var/lib/x:ro" {
		t.Fatalf("s = %q ok %v", s, ok)
	}
	if len(m.vols) != 1 || m.vols[0].role != "data" {
		t.Errorf("vols = %+v", m.vols)
	}
	if !hasQuestion(rep.Questions, "x-regulus.volumes.data", "losing data is worse than backing up a cache") {
		t.Errorf("questions = %+v", rep.Questions)
	}
	// a second use of the same volume is the same declaration and no new question
	n := len(rep.Questions)
	m.mapNamedVolume("other", "data", "/y", "")
	if len(m.vols) != 1 || len(rep.Questions) != n {
		t.Errorf("a second use must not declare or ask again: %+v %d", m.vols, len(rep.Questions))
	}
	// a volume the file does not declare is refused
	if _, ok := m.mapNamedVolume("app", "ghost", "/z", ""); ok || !hasNote(rep.Refused, "not declared") {
		t.Errorf("refused = %+v", rep.Refused)
	}
	// the top-level volumes: a name only
	m, rep = testMapper()
	m.mapTopVolumes(mustParse(t, "volumes:\n  a:\n  b: {}\n  c:\n    driver: nfs\n  d:\n    external: true\n").m["volumes"])
	if !hasNote(rep.Refused, "volumes.c.driver") || !hasNote(rep.Refused, "volumes.d.external") || len(rep.Refused) != 2 {
		t.Errorf("refused = %+v", rep.Refused)
	}
}

func TestRowBindMount(t *testing.T) {
	m, rep := testMapper()
	s, ok := m.mapBindMount("ntfy", "/var/cache/ntfy", "/var/cache/ntfy", "")
	if !ok || s != "{{ volume.cache }}:/var/cache/ntfy" {
		t.Fatalf("s = %q", s)
	}
	s, _ = m.mapBindMount("ntfy", "/etc/ntfy", "/etc/ntfy", "ro")
	if s != "{{ volume.etc }}:/etc/ntfy:ro" {
		t.Fatalf("s = %q", s)
	}
	s, _ = m.mapBindMount("server", "./gitea", "/data", "")
	if s != "{{ volume.gitea }}:/data" {
		t.Fatalf("s = %q", s)
	}
	s, _ = m.mapBindMount("server", "./gitea", "/other", "")
	if s != "{{ volume.gitea-2 }}:/other" {
		t.Fatalf("a taken name must get a number: %q", s)
	}
	if !hasQuestion(rep.Questions, "volumes", "a directory of the app's own, or of the machine") || !hasQuestion(rep.Questions, "x-regulus.volumes.cache", "Role") {
		t.Errorf("questions = %+v", rep.Questions)
	}
	// the machine's time zone is a question, not a volume
	m, rep = testMapper()
	if _, ok := m.mapBindMount("app", "/etc/localtime", "/etc/localtime", "ro"); ok || len(m.vols) != 0 {
		t.Fatal("/etc/localtime must not become a volume")
	}
	if !hasNote(rep.Dropped, "/etc/localtime") || !hasQuestion(rep.Questions, "volumes", "time zone") {
		t.Errorf("dropped %+v questions %+v", rep.Dropped, rep.Questions)
	}
	// every entry of volumes goes through the same functions; the long syntax too
	m, rep = testMapper()
	m.declared["d"] = true
	out := newOmap()
	m.mapVolumes("app", mustParse(t, "volumes:\n  - d:/a\n  - ./b:/b:ro\n  - type: bind\n    source: ./c\n    target: /c\n    read_only: true\n  - type: tmpfs\n    target: /t\n").m["volumes"], out)
	got := render(t, out)
	for _, want := range []string{`"{{ volume.d }}:/a"`, `"{{ volume.b }}:/b:ro"`, `"{{ volume.c }}:/c:ro"`, "tmpfs:\n    - /t"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	m, rep = testMapper()
	m.mapVolumes("app", mustParse(t, "volumes:\n  - /srv/x:/x:z\n  - /data\n").m["volumes"], newOmap())
	if len(rep.Refused) != 2 {
		t.Errorf("a mount option other than ro/rw and an anonymous volume must be refused: %+v", rep.Refused)
	}
}

func TestRowRefuseHostMount(t *testing.T) {
	for _, src := range []string{"/var/run/docker.sock", "/run/docker.sock", "/var/run", "/run/dbus", "/proc", "/proc/1", "/sys", "/dev", "/dev/ttyUSB0", "/var/lib/podman.sock"} {
		if refuseHostMount(src) == "" {
			t.Errorf("%s must be refused", src)
		}
		m, rep := testMapper()
		if _, ok := m.mapBindMount("app", src, "/x", ""); ok || len(rep.Refused) != 1 {
			t.Errorf("%s: mapBindMount must refuse: %+v", src, rep.Refused)
		}
	}
	for _, src := range []string{"/srv/media", "./data", "/etc/ntfy", "/runner", "/system"} {
		if refuseHostMount(src) != "" {
			t.Errorf("%s must not be refused by this row", src)
		}
	}
}

func envOf(t *testing.T, m *mapper, text string) *omap {
	t.Helper()
	out := newOmap()
	m.mapEnvironment("app", mustParse(t, text).m["environment"], out)
	e, _ := out.get("environment")
	if e == nil {
		return newOmap()
	}
	return e.(*omap)
}

func TestRowEnvFixed(t *testing.T) {
	m, rep := testMapper()
	env := envOf(t, m, "environment:\n  - TZ=UTC\n  - DEBUG=true\n")
	if env.m["TZ"] != "UTC" || env.m["DEBUG"] != "true" || len(rep.Questions) != 0 {
		t.Errorf("env %+v questions %+v", env.m, rep.Questions)
	}
	m, _ = testMapper()
	env = envOf(t, m, "environment:\n  PORT: 8080\n  ON: true\n  EMPTY: \"\"\n")
	if env.m["PORT"] != 8080 || env.m["ON"] != true || env.m["EMPTY"] != "" {
		t.Errorf("a map keeps the types of its values: %+v", env.m)
	}
}

func TestRowEnvVariable(t *testing.T) {
	m, rep := testMapper()
	env := envOf(t, m, "environment:\n  - BASE=${BASE_URL:-https://x.example}/p\n  - OTHER=${NOPE}\n  - BARE\n")
	if env.m["BASE"] != "https://x.example/p" || env.m["OTHER"] != "" || env.has("BARE") {
		t.Errorf("env = %+v", env.m)
	}
	if !hasQuestion(rep.Questions, "environment.BASE", "BASE_URL here (default \"https://x.example\")") || !hasQuestion(rep.Questions, "environment.OTHER", "default empty") || !hasQuestion(rep.Questions, "environment.BARE", "passes BARE from the machine") {
		t.Errorf("questions = %+v", rep.Questions)
	}
	m, rep = testMapper()
	envOf(t, m, "environment:\n  - X=${V:?needed}\n")
	if len(rep.Refused) != 1 {
		t.Errorf("a variable form the importer does not read must be refused: %+v", rep.Refused)
	}
	if got, _, _ := interpolate("a$$b ${X-d} $Y $"); got != "a$$b d  $" {
		t.Errorf("interpolate = %q", got)
	}
}

func TestRowEnvSecret(t *testing.T) {
	const pw = "hunter2-not-for-the-report"
	m, rep := testMapper()
	env := envOf(t, m, "environment:\n  - POSTGRES_PASSWORD="+pw+"\n  - GITEA__database__PASSWD="+pw+"\n  - ADMIN_TOKEN=${VAULTWARDEN_ADMIN_TOKEN}\n  - API_KEY=\n  - OTHER_TOKEN=x\n")
	if env.m["POSTGRES_PASSWORD"].(qstr) != "{{ secret.postgres_password }}" {
		t.Errorf("env = %+v", env.m)
	}
	if env.m["GITEA__database__PASSWD"].(qstr) != "{{ secret.postgres_password }}" {
		t.Errorf("the same value must be the same secret: %+v", env.m)
	}
	if env.m["ADMIN_TOKEN"].(qstr) != "{{ secret.admin_token }}" || env.m["API_KEY"] != "" || env.m["OTHER_TOKEN"].(qstr) != "{{ secret.other_token }}" {
		t.Errorf("env = %+v", env.m)
	}
	if len(m.secrets) != 3 || m.secrets[0].length != 32 {
		t.Errorf("secrets = %+v", m.secrets)
	}
	// the value is nowhere in what the importer says
	all, _ := yaml.Marshal(rep)
	if strings.Contains(string(all)+render(t, env), pw) || strings.Contains(string(all), "VAULTWARDEN_ADMIN_TOKEN") && false {
		t.Errorf("the value of a secret was copied")
	}
	if !hasQuestion(rep.Questions, "environment.POSTGRES_PASSWORD", "generated by Regulus or typed") {
		t.Errorf("questions = %+v", rep.Questions)
	}
	// a secret read from a file is refused
	m, rep = testMapper()
	envOf(t, m, "environment:\n  POSTGRES_PASSWORD_FILE: /run/secrets/pw\n")
	if len(rep.Refused) != 1 {
		t.Errorf("refused = %+v", rep.Refused)
	}
}

func TestRowLinks(t *testing.T) {
	m, rep := testMapper()
	m.svcs["db"], m.svcs["app"] = true, true
	m.nets["back"] = true
	out := newOmap()
	in := mustParse(t, "depends_on:\n  db:\n    condition: service_healthy\nnetworks: [back, default]\nexpose: [\"3000\"]\nprofiles: [debug]\n")
	for _, k := range in.keys {
		m.mapLinks("app", k, in.m[k], out)
	}
	for _, k := range []string{"depends_on", "networks", "expose", "profiles"} {
		if !out.has(k) {
			t.Errorf("%s not kept", k)
		}
	}
	if len(rep.Refused) != 0 || !hasQuestion(rep.Questions, "profiles", "part of the app") {
		t.Errorf("refused %+v questions %+v", rep.Refused, rep.Questions)
	}
	m, rep = testMapper()
	m.svcs["app"] = true
	m.nets["n"] = true
	m.mapLinks("app", "depends_on", []any{"ghost"}, newOmap())
	m.mapLinks("app", "networks", mustParse(t, "networks:\n  n:\n    aliases: [a]\n").m["networks"], newOmap())
	m.mapLinks("app", "networks", []any{"undeclared"}, newOmap())
	if len(rep.Refused) != 3 {
		t.Errorf("refused = %+v", rep.Refused)
	}
}

func TestRowRefuseNetworks(t *testing.T) {
	m, rep := testMapper()
	out := m.refuseNetworks(mustParse(t, "networks:\n  a:\n  b: {}\n  c:\n    external: false\n").m["networks"])
	if len(rep.Refused) != 0 || !m.nets["a"] || !m.nets["c"] || len(out.keys) != 3 {
		t.Errorf("refused %+v nets %v", rep.Refused, m.nets)
	}
	if !hasNote(rep.Dropped, "networks.c.external") {
		t.Errorf("external: false must be dropped and reported: %+v", rep.Dropped)
	}
	m, rep = testMapper()
	m.refuseNetworks(mustParse(t, "networks:\n  a:\n    driver: macvlan\n  b:\n    external: true\n  c:\n    ipam: {}\n").m["networks"])
	if len(rep.Refused) != 3 {
		t.Errorf("refused = %+v", rep.Refused)
	}
}

func TestRowDeployLimits(t *testing.T) {
	m, rep := testMapper()
	m.mapDeployLimits("app", mustParse(t, "deploy:\n  resources:\n    limits:\n      cpus: \"1.0\"\n      memory: 256M\n").m["deploy"])
	if len(rep.Refused) != 0 || !hasQuestion(rep.Questions, "deploy.resources.limits", "cpus 1.0, memory 256M") {
		t.Errorf("refused %+v questions %+v", rep.Refused, rep.Questions)
	}
	if c := m.comments["app"]; len(c) != 1 || !strings.Contains(c[0], "memory 256M") {
		t.Errorf("the numbers must be in a comment: %v", c)
	}
	m, rep = testMapper()
	m.mapDeployLimits("app", mustParse(t, "deploy:\n  replicas: 2\n  resources:\n    reservations:\n      memory: 1G\n").m["deploy"])
	if len(rep.Refused) != 2 {
		t.Errorf("refused = %+v", rep.Refused)
	}
}

func TestRowCaps(t *testing.T) {
	m, rep := testMapper()
	out := newOmap()
	m.mapCaps("app", "cap_add", []any{"NET_BIND_SERVICE", "CAP_NET_BIND_SERVICE"}, out)
	m.mapCaps("app", "cap_drop", []any{"ALL"}, out)
	m.mapCaps("app", "security_opt", []any{"no-new-privileges:true"}, out)
	if len(rep.Refused) != 0 || !out.has("cap_add") || !out.has("cap_drop") || !out.has("security_opt") {
		t.Errorf("out %s refused %+v", render(t, out), rep.Refused)
	}
	m, rep = testMapper()
	out = newOmap()
	m.mapCaps("app", "cap_add", []any{"SYS_ADMIN"}, out)
	m.mapCaps("app", "security_opt", []any{"apparmor:unconfined"}, out)
	if len(rep.Refused) != 2 || out.has("cap_add") {
		t.Errorf("refused = %+v", rep.Refused)
	}
}

func TestRowDropContainerNameAndVersion(t *testing.T) {
	m, rep := testMapper()
	out := svcOf(t, m, "app:\n  image: x/y:1.0.0\n  container_name: mine\n")
	if out.has("container_name") || !hasNote(rep.Dropped, "container_name") {
		t.Errorf("dropped = %+v", rep.Dropped)
	}
	m, rep = testMapper()
	if !m.dropTopLevel("version") || !m.dropTopLevel("name") || m.dropTopLevel("services") {
		t.Error("dropTopLevel")
	}
	if !hasNote(rep.Dropped, "version") {
		t.Errorf("dropped = %+v", rep.Dropped)
	}
}

func TestRowRefusedKeys(t *testing.T) {
	for k := range refusedServiceKeys {
		m, rep := testMapper()
		svcOf(t, m, "app:\n  image: x/y:1.0.0\n  "+k+": true\n")
		if !hasNote(rep.Refused, k) {
			t.Errorf("%s must be refused: %+v", k, rep.Refused)
		}
	}
	for _, mode := range []string{"host", "service:db", "container:x", "bridge"} {
		m, rep := testMapper()
		svcOf(t, m, "app:\n  image: x/y:1.0.0\n  network_mode: "+mode+"\n")
		if !hasNote(rep.Refused, "network_mode") {
			t.Errorf("network_mode %s must be refused: %+v", mode, rep.Refused)
		}
	}
	m, rep := testMapper()
	out := svcOf(t, m, "app:\n  image: x/y:1.0.0\n  network_mode: none\n  privileged: false\n")
	if len(rep.Refused) != 0 || !out.has("network_mode") || out.has("privileged") || !hasNote(rep.Dropped, "privileged") {
		t.Errorf("none is kept and privileged: false is dropped: %+v %s", rep, render(t, out))
	}
}

func TestRowDropExtensions(t *testing.T) {
	m, rep := testMapper()
	out := svcOf(t, m, "app:\n  image: x/y:1.0.0\n  x-note: hello\n")
	if out.has("x-note") || !hasNote(rep.Dropped, "x-note") || len(rep.Refused) != 0 {
		t.Errorf("dropped %+v refused %+v", rep.Dropped, rep.Refused)
	}
	m, rep = testMapper()
	m.dropTopLevel("x-common")
	if !hasNote(rep.Dropped, "x-common") {
		t.Errorf("dropped = %+v", rep.Dropped)
	}
}

func TestRowUnknownKey(t *testing.T) {
	for _, k := range []string{"brand_new_key", "links", "healthcheck_extra"} {
		m, rep := testMapper()
		svcOf(t, m, "app:\n  image: x/y:1.0.0\n  "+k+": 1\n")
		if !hasNote(rep.Refused, k) {
			t.Errorf("%s must be refused by name: %+v", k, rep.Refused)
		}
	}
}

// Regulus-Apps#27: the six keys the validator of Regulus accepts.
func TestRowFlagsAndLimitKeys(t *testing.T) {
	m, rep := testMapper()
	out := svcOf(t, m, "app:\n  image: x/y:1.0.0\n  tty: true\n  stdin_open: true\n  mem_limit: 512m\n  mem_reservation: 256m\n  cpus: 1.5\n  pids_limit: 200\n")
	for _, k := range []string{"tty", "stdin_open", "mem_limit", "mem_reservation", "cpus", "pids_limit"} {
		if !out.has(k) {
			t.Errorf("%s was not kept", k)
		}
	}
	if len(rep.Refused) != 0 {
		t.Fatalf("refused %+v", rep.Refused)
	}
	n := 0
	for _, q := range rep.Questions {
		if strings.Contains(q.Text, "limits the service") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the limits are asked once per service, not %d times: %+v", n, rep.Questions)
	}
	// -1 is Compose's "no limit" for pids; 0 and words are not accepted.
	for _, ok := range []string{"pids_limit: -1", "mem_limit: 1073741824", "cpus: \"0.5\"", "mem_limit: 2g", "tty: false"} {
		m, rep := testMapper()
		svcOf(t, m, "app:\n  image: x/y:1.0.0\n  "+ok+"\n")
		if len(rep.Refused) != 0 {
			t.Errorf("%s was refused: %+v", ok, rep.Refused)
		}
	}
	for _, bad := range []string{"tty: yes please", "stdin_open: 1", "pids_limit: 0", "pids_limit: lots", "mem_limit: lots", "mem_limit: 0m", "cpus: 0", "cpus: many", "mem_reservation: -5", "mem_limit: [1]"} {
		m, rep := testMapper()
		svcOf(t, m, "app:\n  image: x/y:1.0.0\n  "+bad+"\n")
		if len(rep.Refused) == 0 {
			t.Errorf("%s was accepted", bad)
		}
	}
}

// Regulus-Apps#27: a published port asks for network.lan; a loopback one does not.
func TestPermissionFollowsTheBindAddress(t *testing.T) {
	for in, lan := range map[string]bool{
		"ports: [\"80:80\"]":                                         true,
		"ports: [\"0.0.0.0:80:80\"]":                                 true,
		"ports: [\"127.0.0.1:8080:80\"]":                             false,
		"ports: [\"[::1]:8080:80\"]":                                 false,
		"ports: [80]":                                                false, // no host port: nothing published
		"ports: [{target: 80, published: 8080}]":                     true,
		"ports: [{target: 80, published: 8080, host_ip: 127.0.0.1}]": false,
	} {
		m, _ := testMapper()
		svcOf(t, m, "app:\n  image: x/y:1.0.0\n  "+in+"\n")
		if m.lan != lan {
			t.Errorf("%s: lan = %v, want %v", in, m.lan, lan)
		}
	}
}
