package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const digest = "@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// goodManifest is the example of docs/apps.md in Regulus, with a catalog entry.
const goodManifest = `name: radarr
services:
  radarr:
    image: lscr.io/linuxserver/radarr` + digest + `
    environment:
      PUID: "{{ app.uid }}"
      PGID: "{{ app.gid }}"
      API_KEY: "{{ secret.api_key }}"
    ports: ["7878:7878"]
    volumes:
      - "{{ volume.config }}:/config"
      - "{{ resource.media }}:/media"
    restart: unless-stopped
x-regulus:
  id: radarr
  version: 1.4.0
  title: { en: Radarr, it: Radarr }
  description:
    en: Movie collection manager.
    it: Gestione della raccolta di film.
  volumes:
    config: { role: configuration, size_hint: 1GiB }
  resources:
    media: { kind: directory, access: read-write, description: { en: Where the movies are, it: Dove sono i film } }
  secrets:
    api_key: { generate: 32 }
  permissions: [network.lan]
  publish: { host: radarr, port: 7878, path: / }
  limits: { memory: 1GiB, cpus: 1.0 }
  backup: { consistency: stop }
`

const goodCatalog = "regulus: \">=0.4.0\"\ncategory: media\nsuggested: true\nupstream: https://radarr.video\n"

func TestManifestRules(t *testing.T) {
	m, err := parseManifest(strings.NewReader(goodManifest))
	if err != nil {
		t.Fatalf("the example manifest is refused: %v", err)
	}
	if len(m.Images) != 1 || !strings.HasSuffix(m.Images[0], digest) {
		t.Fatalf("images = %v", m.Images)
	}
	if _, err := parseManifest(strings.NewReader(strings.Replace(goodManifest, "    restart: unless-stopped", "    restart: unless-stopped\n    cap_add: [NET_BIND_SERVICE]", 1))); err != nil {
		t.Fatalf("NET_BIND_SERVICE is the one capability that is allowed: %v", err)
	}
	for name, c := range map[string]struct{ from, to, want string }{
		"image by tag":                  {digest, "", "pinned by digest"},
		"privileged":                    {"    restart: unless-stopped", "    restart: unless-stopped\n    privileged: true", "privileged"},
		"host network":                  {"    restart: unless-stopped", "    restart: unless-stopped\n    network_mode: host", "network_mode"},
		"docker socket":                 {`- "{{ resource.media }}:/media"`, `- "{{ resource.media }}:/media"` + "\n      - \"{{ resource.media }}:/var/run/docker.sock\"", "socket"},
		"host path":                     {`- "{{ resource.media }}:/media"`, `- "/srv/media:/media"`, "no host path"},
		"cap_add":                       {"    restart: unless-stopped", "    restart: unless-stopped\n    cap_add: [NET_ADMIN]", "only NET_BIND_SERVICE"},
		"secret as a value":             {`API_KEY: "{{ secret.api_key }}"`, `API_KEY: hunter2`, "never a value"},
		"undeclared volume":             {`{{ volume.config }}`, `{{ volume.nothing }}`, "does not declare"},
		"unknown template":              {`{{ app.uid }}`, `{{ host.name }}`, "does not declare"},
		"unknown x-regulus key":         {"  version: 1.4.0", "  version: 1.4.0\n  kind: integration", "kind"},
		"regulus range in the manifest": {"  version: 1.4.0", "  version: 1.4.0\n  regulus: \">=0.4.0\"", "regulus"},
		"unknown top key":               {"services:", "version: \"3\"\nservices:", "not allowed"},
		"name differs":                  {"name: radarr", "name: sonarr", "must be the same"},
		"no italian title":              {"title: { en: Radarr, it: Radarr }", "title: { en: Radarr }", "both en and it"},
		"bad version":                   {"version: 1.4.0", "version: v1.4", "SemVer"},
		"bad role":                      {"role: configuration", "role: logs", "role"},
		"secret with both":              {"api_key: { generate: 32 }", "api_key: { generate: 32, prompt: true }", "never a value"},
		"short secret":                  {"generate: 32", "generate: 4", "between 16 and 128"},
		"bad backup":                    {"consistency: stop", "consistency: maybe", "consistency"},
		"bad permission":                {"[network.lan]", "[LAN]", "permission"},
		"bad publish":                   {"path: / }", "path: x }", "publish"},
	} {
		src := strings.Replace(goodManifest, c.from, c.to, 1)
		if src == goodManifest {
			t.Fatalf("%s: the mutation did not apply", name)
		}
		if _, err := parseManifest(strings.NewReader(src)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error with %q", name, err, c.want)
		}
	}
	for name, src := range map[string]string{"empty": "", "no x-regulus": "name: radarr\nservices:\n  a:\n    image: x" + digest + "\n"} {
		if _, err := parseManifest(strings.NewReader(src)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestCatalogRules(t *testing.T) {
	if c, err := parseCatalog([]byte(goodCatalog)); err != nil || c.Category != "media" || !c.Suggested {
		t.Fatalf("%+v %v", c, err)
	}
	for _, bad := range []string{"", "category: games\nupstream: https://x.test\n", "category: media\nupstream: http://x.test\n", goodCatalog + "tier: 1\n", strings.Replace(goodCatalog, ">=0.4.0", "0.4.0", 1), strings.Replace(goodCatalog, "regulus: \">=0.4.0\"\n", "", 1)} {
		if _, err := parseCatalog([]byte(bad)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func writeApp(t *testing.T, root, id, manifestYAML, catalogYAML string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if manifestYAML != "" {
		files["app.yaml"] = manifestYAML
	}
	if catalogYAML != "" {
		files["catalog.yaml"] = catalogYAML
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCheckApp(t *testing.T) {
	root := t.TempDir()
	docs := func() map[string]string {
		return map[string]string{"README.md": "x", "CHANGELOG.md": "## 1.4.0\n\nFirst.\n", "decisions.md": "x"}
	}
	good := writeApp(t, root, "radarr", goodManifest, goodCatalog, docs())
	if p := checkApp(good, ""); len(p) != 0 {
		t.Fatalf("a good app has problems: %v", p)
	}
	if p := checkApp(good, "1.4.0"); len(p) != 0 {
		t.Fatalf("release 1.4.0: %v", p)
	}
	if p := checkApp(good, "1.5.0"); len(p) == 0 {
		t.Fatal("a release that is not the manifest's version was accepted")
	}
	renamed := filepath.Join(root, "other")
	os.Rename(good, renamed)
	if p := checkApp(renamed, ""); len(p) == 0 || !strings.Contains(p[0], "not named after") {
		t.Fatalf("a directory that is not the id: %v", p)
	}
	noDocs := writeApp(t, root, "radarr2", strings.ReplaceAll(goodManifest, "radarr", "radarr2"), goodCatalog, map[string]string{})
	if p := checkApp(noDocs, ""); len(p) != 3 {
		t.Fatalf("README, CHANGELOG and decisions are required: %v", p)
	}
	noCat := writeApp(t, root, "radarr3", strings.ReplaceAll(goodManifest, "radarr", "radarr3"), "", docs())
	if p := checkApp(noCat, ""); len(p) != 1 || !strings.Contains(p[0], "catalog.yaml") {
		t.Fatalf("catalog.yaml is required: %v", p)
	}
	icon := writeApp(t, root, "radarr4", strings.Replace(strings.ReplaceAll(goodManifest, "radarr", "radarr4"), "  version: 1.4.0\n", "  version: 1.4.0\n  icon: icon.svg\n", 1), goodCatalog, docs())
	if p := checkApp(icon, ""); len(p) != 1 || !strings.Contains(p[0], "icon") {
		t.Fatalf("an icon that is not there: %v", p)
	}
	if v, err := manifestVersion(renamed); err != nil || v != "1.4.0" {
		t.Fatalf("manifestVersion = %q %v", v, err)
	}
}

func TestChangelogSection(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "CHANGELOG.md")
	os.WriteFile(file, []byte("# Changelog\n\n## 1.4.0\n\nNew.\n\n## [1.3.0] - 2026-01-01\n\nOld.\n\n## 1.2.0\n\n"), 0o644)
	if s, err := changelogSection(file, "1.4.0"); err != nil || s != "New." {
		t.Fatalf("%q %v", s, err)
	}
	if s, err := changelogSection(file, "1.3.0"); err != nil || s != "Old." {
		t.Fatalf("%q %v", s, err)
	}
	for _, v := range []string{"1.2.0", "9.9.9"} {
		if _, err := changelogSection(file, v); err == nil {
			t.Errorf("notes for %s were accepted", v)
		}
	}
	if _, err := changelogSection(filepath.Join(dir, "none.md"), "1.0.0"); err == nil {
		t.Error("a missing CHANGELOG was accepted")
	}
}
