package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fullCatalog is a complete sheet: every optional section of docs/app-sheet.md.
const fullCatalog = goodCatalog + `integrated: true
instructions:
  - { en: "Open the web panel and add the first user.", it: "Apri il pannello web e aggiungi il primo utente." }
update: { confirm: true }
companions:
  - name: { en: Radarr desktop, it: Radarr desktop }
    kind: desktop
    link: https://radarr.video/releases
    rule: compatible-range
    range: ">=4.0 <5.0"
    note: { en: "Update the desktop client after the server.", it: "Aggiorna il client desktop dopo il server." }
sheet:
  tagline: { en: Movie collection manager, it: Gestione della raccolta di film }
  description: { en: "Radarr watches for new movies.", it: "Radarr cerca i nuovi film." }
  license: GPL-3.0-only
  links:
    home: https://radarr.video
    source: https://github.com/Radarr/Radarr
    docs: https://wiki.servarr.com/radarr
  logo: { url: "https://radarr.video/img/logo.svg" }
  screenshots:
    - url: https://radarr.video/img/screens/one.png
      source: https://radarr.video
      caption: { en: The movie list, it: L'elenco dei film }
      alt: { en: A grid of movie posters, it: Una griglia di locandine }
internet:
  runtime: optional
  why: { en: "It reads release information from the internet.", it: "Legge le informazioni sulle uscite da internet." }
access:
  interfaces:
    - { kind: web, name: { en: Web panel, it: Pannello web }, provided_by: upstream }
    - { kind: rest-api, name: { en: REST API, it: API REST }, docs: "https://radarr.video/docs/api", auth: token, provided_by: upstream }
    - kind: custom
      name: { en: Regulus widget, it: Widget di Regulus }
      provided_by: regulus
      note: { en: "A dashboard widget that Regulus adds.", it: "Un widget che Regulus aggiunge." }
requirements:
  architectures: [amd64, arm64]
  memory_mib: 512
  disk_mib: 1024
`

func TestFullSheetIsAccepted(t *testing.T) {
	c, err := parseCatalog([]byte(fullCatalog))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Integrated || len(c.Instructions) != 1 || c.Sheet == nil || len(c.Sheet.Screenshots) != 1 || len(c.Access.Interfaces) != 3 {
		t.Fatalf("%+v", c)
	}
}

func TestSheetRefusals(t *testing.T) {
	edit := func(from, to string) string {
		if !strings.Contains(fullCatalog, from) {
			t.Fatalf("fixture has no %q", from)
		}
		return strings.Replace(fullCatalog, from, to, 1)
	}
	cases := map[string]string{
		"an Italian text missing":             edit("it: Gestione della raccolta di film }", "it: \"\" }"),
		"a TODO text":                         edit("it: \"Radarr cerca i nuovi film.\"", "it: \"TODO: scrivere\""),
		"a screenshot over http":              edit("https://radarr.video/img/screens/one.png", "http://radarr.video/img/screens/one.png"),
		"a screenshot with no source":         edit("      source: https://radarr.video\n", ""),
		"a screenshot with no alt text":       edit("      alt: { en: A grid of movie posters, it: Una griglia di locandine }\n", ""),
		"an unknown key in the sheet":         edit("  license: GPL-3.0-only\n", "  license: GPL-3.0-only\n  price: 10\n"),
		"a licence that is not SPDX":          edit("GPL-3.0-only", "do what you want"),
		"a bad internet level":                edit("runtime: optional", "runtime: sometimes"),
		"internet with no reason":             edit("  why: { en: \"It reads release information from the internet.\", it: \"Legge le informazioni sulle uscite da internet.\" }\n", ""),
		"an unknown interface kind":           edit("kind: rest-api", "kind: carrier-pigeon"),
		"an interface with no provider":       edit("provided_by: upstream }\n    - { kind: rest-api", "}\n    - { kind: rest-api"),
		"a custom interface with no note":     edit("      note: { en: \"A dashboard widget that Regulus adds.\", it: \"Un widget che Regulus aggiunge.\" }\n", ""),
		"an unknown architecture":             edit("[amd64, arm64]", "[amd64, sparc]"),
		"a companion with app and link":       edit("    link: https://radarr.video/releases\n", "    link: https://radarr.video/releases\n    app: other\n"),
		"a companion with neither":            edit("    link: https://radarr.video/releases\n", ""),
		"a range on the wrong rule":           edit("rule: compatible-range", "rule: same-minor"),
		"a companion kind that is not listed": edit("kind: desktop", "kind: toaster"),
		"a logo with both file and url":       edit("logo: { url: \"https://radarr.video/img/logo.svg\" }", "logo: { url: \"https://radarr.video/img/logo.svg\", file: icon.svg }"),
		"too long a tagline":                  edit("Movie collection manager", strings.Repeat("a", 130)),
		"an instruction with a missing it":    edit("it: \"Apri il pannello web e aggiungi il primo utente.\"", "it: \"\""),
		"a companion link that is not https":  edit("https://radarr.video/releases", "ftp://radarr.video/releases"),
		"an unknown top level key":            fullCatalog + "tier: 1\n",
	}
	for name, bad := range cases {
		if _, err := parseCatalog([]byte(bad)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestSheetTenScreenshotsAtMost(t *testing.T) {
	one := "    - url: https://radarr.video/img/s%d.png\n      source: https://radarr.video\n      caption: { en: a, it: a }\n      alt: { en: a, it: a }\n"
	body := strings.Split(fullCatalog, "  screenshots:\n")[0] + "  screenshots:\n"
	for i := 0; i < 11; i++ {
		body += fmt.Sprintf(one, i)
	}
	if _, err := parseCatalog([]byte(body)); err == nil {
		t.Fatal("eleven screenshots accepted")
	}
}

func TestEffectiveUpdateDefaultsFromCompanions(t *testing.T) {
	c, _ := parseCatalog([]byte(goodCatalog))
	if c.effectiveUpdate() != nil {
		t.Fatal("no update policy and no companions must say nothing")
	}
	c, _ = parseCatalog([]byte(fullCatalog))
	c.Update = nil
	if u := c.effectiveUpdate(); u == nil || !u.Confirm {
		t.Fatal("an app with companions asks for confirmation by default (#18, #30)")
	}
	c.Update = &updatePolicy{Confirm: false}
	if u := c.effectiveUpdate(); u == nil || u.Confirm {
		t.Fatal("the author's explicit false stands")
	}
}

func TestCheckCatalogFiles(t *testing.T) {
	root := t.TempDir()
	docs := map[string]string{"README.md": "x", "CHANGELOG.md": "## 1.4.0\n\nFirst.\n", "decisions.md": "x"}
	mk := func(id, cat string, extra map[string]string) string {
		files := map[string]string{}
		for k, v := range docs {
			files[k] = v
		}
		for k, v := range extra {
			files[k] = v
		}
		return writeApp(t, root, id, strings.ReplaceAll(goodManifest, "radarr", id), cat, files)
	}
	// A companion that is an app of this store must exist next to it.
	withApp := strings.Replace(fullCatalog, "    link: https://radarr.video/releases\n", "    app: ghost\n", 1)
	withApp = strings.Replace(withApp, "    rule: compatible-range\n    range: \">=4.0 <5.0\"\n", "    rule: same-minor\n", 1)
	dir := mk("radarr", withApp, nil)
	if p := checkApp(dir, ""); len(p) != 1 || !strings.Contains(p[0], "ghost") {
		t.Fatalf("a companion app with no directory: %v", p)
	}
	mk("ghost", goodCatalog, nil)
	if p := checkApp(dir, ""); len(p) != 0 {
		t.Fatalf("a companion app that exists: %v", p)
	}
	// A logo file must be the icon that the package carries.
	logoFile := strings.Replace(fullCatalog, "logo: { url: \"https://radarr.video/img/logo.svg\" }", "logo: { file: icon.svg }", 1)
	d2 := mk("radarr5", strings.Replace(logoFile, "    link: https://radarr.video/releases\n", "    link: https://radarr.video/releases\n", 1), nil)
	if p := checkApp(d2, ""); len(p) != 1 || !strings.Contains(p[0], "sheet.logo.file") {
		t.Fatalf("a logo file that is not the icon: %v", p)
	}
}

func TestIndexCarriesTheSheet(t *testing.T) {
	a := t.TempDir()
	r := fixture(t, a, "radarr", "1.4.0")
	dir := assetDir(a, r.Tag)
	if err := os.WriteFile(filepath.Join(dir, "radarr_1.4.0_catalog.yaml"), []byte(fullCatalog), 0o644); err != nil {
		t.Fatal(err)
	}
	ix, err := buildIndex(opts(a, r))
	if err != nil {
		t.Fatal(err)
	}
	app := ix.Apps[0]
	if !app.Integrated || app.Sheet == nil || app.Sheet.License != "GPL-3.0-only" || app.Internet == nil || app.Access == nil || app.Requirements == nil {
		t.Fatalf("app = %+v", app)
	}
	v := app.Versions[0]
	if len(v.Instructions) != 1 || v.Update == nil || !v.Update.Confirm || len(v.Companions) != 1 || v.Companions[0].Kind != "desktop" {
		t.Fatalf("version = %+v", v)
	}
	// No settings.yaml: nothing to ask, so a quick deploy is possible, and the
	// index says nothing was tried.
	if v.Tested != "none" || !v.QuickDeploy || len(v.RequiredInputs) != 0 || v.Settings != nil {
		t.Fatalf("version = %+v", v)
	}
	data, _ := json.Marshal(ix)
	for _, want := range []string{`"integrated":true`, `"screenshots"`, `"provided_by":"regulus"`, `"required_inputs":[]`, `"tested":"none"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("index.json lacks %s", want)
		}
	}
}

func TestIndexOfAnOldCatalogHasNoNewSections(t *testing.T) {
	a := t.TempDir()
	ix, err := buildIndex(opts(a, fixture(t, a, "radarr", "1.4.0")))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(ix)
	for _, no := range []string{`"sheet"`, `"internet"`, `"access"`, `"companions"`, `"update"`, `"instructions"`} {
		if strings.Contains(string(data), no) {
			t.Errorf("an app with the old four fields must not grow %s", no)
		}
	}
}
