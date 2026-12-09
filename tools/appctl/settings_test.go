package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const goodSettings = `format: 1
settings:
  - id: base_url
    type: string
    level: basic
    label: { en: Public address, it: Indirizzo pubblico }
    help: { en: "The address people use to reach the server.", it: "L'indirizzo con cui si raggiunge il server." }
    default: ""
    validate: { pattern: '^https?://.+', max_length: 200 }
    target: { env: { service: radarr, name: RADARR_BASE_URL } }
    since: 1.4.0
  - id: access
    type: choice
    level: advanced
    label: { en: Default access, it: Accesso predefinito }
    choices:
      - { value: deny-all, label: { en: Nobody without a user, it: Nessuno senza un utente } }
      - { value: read-only, label: { en: Anyone may read, it: Tutti possono leggere } }
    default: deny-all
    target: { env: { service: radarr, name: RADARR_ACCESS } }
    since: 1.4.0
  - id: web_port
    type: number
    level: basic
    label: { en: Port, it: Porta }
    help: { en: The port on the machine., it: La porta sulla macchina. }
    default: 7878
    validate: { min: 1024, max: 65535 }
    target: { port: { service: radarr, container: 7878 } }
    since: 1.4.0
  - id: debug
    type: bool
    level: advanced
    label: { en: Debug log, it: Log di debug }
    default: false
    target: { env: { service: radarr, name: RADARR_DEBUG }, format: "1/0" }
    since: 1.4.0
  - id: api_key
    type: secret
    secret: generated
    level: advanced
    label: { en: API key, it: Chiave API }
    target: { env: { service: radarr, name: RADARR_API_KEY } }
    since: 1.4.0
`

func TestParseSettings(t *testing.T) {
	f, err := parseSettings([]byte(goodSettings))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Settings) != 5 || f.Settings[2].Target.Port.Container != 7878 {
		t.Fatalf("%+v", f)
	}
}

func TestSettingsRefusals(t *testing.T) {
	edit := func(from, to string) string {
		if !strings.Contains(goodSettings, from) {
			t.Fatalf("fixture has no %q", from)
		}
		return strings.Replace(goodSettings, from, to, 1)
	}
	cases := map[string]string{
		"no format":                        edit("format: 1\n", ""),
		"another format":                   edit("format: 1", "format: 2"),
		"an unknown key":                   edit("    since: 1.4.0\n  - id: access", "    since: 1.4.0\n    color: red\n  - id: access"),
		"a type that is not listed":        edit("type: bool", "type: tristate"),
		"an id with a capital":             edit("id: base_url", "id: BaseURL"),
		"a repeated id":                    edit("id: debug", "id: access"),
		"a missing target":                 edit("    target: { env: { service: radarr, name: RADARR_DEBUG }, format: \"1/0\" }\n", ""),
		"two targets":                      edit("target: { env: { service: radarr, name: RADARR_BASE_URL } }", "target: { env: { service: radarr, name: RADARR_BASE_URL }, label: { service: radarr, name: x } }"),
		"a basic setting with no help":     edit("    help: { en: The port on the machine., it: La porta sulla macchina. }\n", ""),
		"a label with no Italian":          edit("label: { en: Port, it: Porta }", "label: { en: Port }"),
		"a default outside the choices":    edit("default: deny-all", "default: allow-all"),
		"a default below the minimum":      edit("default: 7878", "default: 80"),
		"a default that fails the pattern": edit("default: \"\"\n    validate", "default: \"ftp://x\"\n    validate"),
		"a pattern that does not compile":  edit("'^https?://.+'", "'('"),
		"a secret with a default":          edit("    label: { en: API key, it: Chiave API }\n", "    label: { en: API key, it: Chiave API }\n    default: hunter2\n"),
		"a secret with no mode":            edit("    secret: generated\n", ""),
		"a generated secret required":      edit("    secret: generated\n", "    secret: generated\n    required: true\n"),
		"a required setting with default":  edit("    default: 7878\n", "    default: 7878\n    required: true\n"),
		"a path on the host":               edit("type: bool", "type: path"),
		"a port for a string":              edit("target: { env: { service: radarr, name: RADARR_BASE_URL } }", "target: { port: { service: radarr, container: 80 } }"),
		"a bool format on a number":        edit("target: { port: { service: radarr, container: 7878 } }", "target: { port: { service: radarr, container: 7878 }, format: yes/no }"),
		"since with a v":                   edit("since: 1.4.0\n  - id: access", "since: v1.4.0\n  - id: access"),
		"derived pointing nowhere":         edit("    since: 1.4.0\n  - id: access", "    since: 1.4.0\n    derived: nothing\n  - id: access"),
		"no setting at all":                "format: 1\nsettings: []\n",
	}
	for name, bad := range cases {
		if _, err := parseSettings([]byte(bad)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestPathSettingRefusesHostPaths(t *testing.T) {
	path := func(def string) string {
		return "format: 1\nsettings:\n  - id: where\n    type: path\n    level: advanced\n    label: { en: Where, it: Dove }\n    default: " + def + "\n    target: { file: { path: /config/app.conf, key: dir } }\n    since: 1.0.0\n"
	}
	if _, err := parseSettings([]byte(path("/data/files"))); err != nil {
		t.Fatalf("a path inside the container: %v", err)
	}
	for _, bad := range []string{"data", "/data/../etc", "'C:\\x'"} {
		if _, err := parseSettings([]byte(path(bad))); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func TestSettingsAgainstTheManifest(t *testing.T) {
	m, err := parseManifest(strings.NewReader(goodManifest))
	if err != nil {
		t.Fatal(err)
	}
	f, _ := parseSettings([]byte(goodSettings))
	// The generated secret api_key is declared in goodManifest.
	if p := checkSettingsAgainst(f, m, m.secretNames()); len(p) != 0 {
		t.Fatalf("a good file: %v", p)
	}
	bad := strings.ReplaceAll(goodSettings, "service: radarr", "service: nothere")
	f2, _ := parseSettings([]byte(bad))
	if p := checkSettingsAgainst(f2, m, m.secretNames()); len(p) == 0 || !strings.Contains(p[0], "nothere") {
		t.Fatalf("a service that does not exist: %v", p)
	}
	// An environment variable that the manifest fixes cannot also be a setting.
	both := strings.Replace(goodSettings, "RADARR_DEBUG", "PUID", 1)
	f3, _ := parseSettings([]byte(both))
	if p := checkSettingsAgainst(f3, m, m.secretNames()); len(p) != 1 || !strings.Contains(p[0], "one source") {
		t.Fatalf("a variable fixed twice: %v", p)
	}
	// A generated secret must be declared in x-regulus.secrets.
	if p := checkSettingsAgainst(f, m, map[string]bool{}); len(p) != 1 || !strings.Contains(p[0], "x-regulus.secrets") {
		t.Fatalf("an undeclared generated secret: %v", p)
	}
	// A plain setting that writes to a variable named like a secret.
	leak := strings.Replace(goodSettings, "RADARR_DEBUG", "RADARR_TOKEN", 1)
	f4, _ := parseSettings([]byte(leak))
	if p := checkSettingsAgainst(f4, m, m.secretNames()); len(p) != 1 || !strings.Contains(p[0], "looks like a secret") {
		t.Fatalf("a secret as a plain setting: %v", p)
	}
}

func TestQuickDeploy(t *testing.T) {
	if q := quickDeployOf(nil); !q.Possible || len(q.RequiredInputs) != 0 {
		t.Fatalf("an app with no settings: %+v", q)
	}
	f, _ := parseSettings([]byte(goodSettings))
	if q := quickDeployOf(&f); !q.Possible {
		t.Fatalf("every setting has an answer or is generated: %+v", q)
	}
	more := goodSettings + `  - id: admin_email
    type: string
    level: basic
    label: { en: Administrator e-mail, it: E-mail dell'amministratore }
    help: { en: Where alerts go., it: Dove vanno gli avvisi. }
    required: true
    target: { env: { service: radarr, name: ADMIN_EMAIL } }
    since: 1.4.0
  - id: provider_key
    type: secret
    secret: typed
    level: basic
    label: { en: Provider key, it: Chiave del servizio }
    help: { en: The key of your provider., it: La chiave del tuo servizio. }
    target: { env: { service: radarr, name: PROVIDER_KEY } }
    since: 1.4.0
  - id: optional_key
    type: secret
    secret: optional
    level: advanced
    label: { en: Optional key, it: Chiave facoltativa }
    target: { env: { service: radarr, name: OPT_KEY } }
    since: 1.4.0
`
	f2, err := parseSettings([]byte(more))
	if err != nil {
		t.Fatal(err)
	}
	q := quickDeployOf(&f2)
	if q.Possible || strings.Join(q.RequiredInputs, ",") != "admin_email,provider_key" {
		t.Fatalf("a required answer and a typed secret are asked, an optional one is not: %+v", q)
	}
}

const goodRecords = `format: 1
records:
  - app_version: 1.4.0
    date: 2026-12-10
    tester: giacomo
    where: { regulus: 0.7.0-beta.4, runtime: docker 27.3, os: debian 13, arch: amd64 }
    tried: "Installed with all defaults, opened the panel."
    settings: { access: deny-all }
    result: fail
    evidence: https://github.com/Stellatinus/Regulus-Apps/issues/22#issuecomment-1
  - app_version: 1.4.0
    date: 2026-12-11
    tester: giacomo
    where: { regulus: 0.7.0-beta.4, runtime: docker 27.3, os: debian 13, arch: amd64 }
    tried: "Same, after the fix."
    result: pass
    evidence: https://github.com/Stellatinus/Regulus-Apps/issues/22#issuecomment-2
  - app_version: 1.3.0
    date: 2026-11-01
    tester: someone
    where: { regulus: 0.6.0, runtime: podman 5, os: fedora 41, arch: arm64 }
    tried: "Older version."
    result: pass
    evidence: https://github.com/Stellatinus/Regulus-Apps/issues/22#issuecomment-0
`

func TestTestRecords(t *testing.T) {
	f, err := parseRecords([]byte(goodRecords))
	if err != nil {
		t.Fatal(err)
	}
	if s := summarize(&f, "1.4.0"); s.Result != "pass" || s.Date != "2026-12-11" {
		t.Fatalf("a pass after a fail of the same version: %+v", s)
	}
	if s := summarize(&f, "1.5.0"); s.Result != "none" {
		t.Fatalf("a record covers its own version only: %+v", s)
	}
	if s := summarize(nil, "1.4.0"); s.Result != "none" {
		t.Fatalf("no file: %+v", s)
	}
	edit := func(from, to string) string { return strings.Replace(goodRecords, from, to, 1) }
	for name, bad := range map[string]string{
		"a date that is not one":      edit("2026-12-10", "10/12/2026"),
		"an impossible date":          edit("2026-12-10", "2026-13-40"),
		"a result that is not listed": edit("result: fail", "result: great"),
		"no evidence":                 edit("    evidence: https://github.com/Stellatinus/Regulus-Apps/issues/22#issuecomment-1\n", ""),
		"evidence over http":          edit("https://github.com/Stellatinus/Regulus-Apps/issues/22#issuecomment-1", "http://example.test/x"),
		"no tester":                   edit("tester: giacomo", "tester: \"\""),
		"no where":                    edit("os: debian 13, ", ""),
		"a secret value":              edit("settings: { access: deny-all }", "settings: { api_key: hunter2 }"),
		"an unknown key":              edit("tester: giacomo", "tester: giacomo\n    mood: fine"),
		"a v in the version":          edit("app_version: 1.4.0", "app_version: v1.4.0"),
	} {
		if _, err := parseRecords([]byte(bad)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestIndexCarriesSettingsAndTheTestSummary(t *testing.T) {
	a := t.TempDir()
	r := fixture(t, a, "radarr", "1.4.0")
	dir := assetDir(a, r.Tag)
	os.WriteFile(filepath.Join(dir, "radarr_1.4.0_settings.yaml"), []byte(goodSettings), 0o644)
	os.WriteFile(filepath.Join(dir, "radarr_1.4.0_test-record.yaml"), []byte(goodRecords), 0o644)
	ix, err := buildIndex(opts(a, r))
	if err != nil {
		t.Fatal(err)
	}
	v := ix.Apps[0].Versions[0]
	if v.Settings == nil || len(v.Settings.Settings) != 5 || v.Tested != "pass" || v.TestedOn != "2026-12-11" || !v.QuickDeploy {
		t.Fatalf("version = %+v", v)
	}
	// A settings file that does not fit the manifest never reaches the index.
	os.WriteFile(filepath.Join(dir, "radarr_1.4.0_settings.yaml"), []byte(strings.ReplaceAll(goodSettings, "service: radarr", "service: x")), 0o644)
	if _, err := buildIndex(opts(a, r)); err == nil || !strings.Contains(err.Error(), "not in app.yaml") {
		t.Fatalf("a settings file that points nowhere: %v", err)
	}
	// Nor does a test record that is not valid.
	os.WriteFile(filepath.Join(dir, "radarr_1.4.0_settings.yaml"), []byte(goodSettings), 0o644)
	os.WriteFile(filepath.Join(dir, "radarr_1.4.0_test-record.yaml"), []byte("format: 1\nrecords: []\n"), 0o644)
	if _, err := buildIndex(opts(a, r)); err == nil {
		t.Fatal("an empty test record reached the index")
	}
}

func TestCheckAppReadsTheOptionalFiles(t *testing.T) {
	root := t.TempDir()
	docs := map[string]string{"README.md": "x", "CHANGELOG.md": "## 1.4.0\n\nFirst.\n", "decisions.md": "x", "settings.yaml": goodSettings, "test-record.yaml": goodRecords}
	dir := writeApp(t, root, "radarr", goodManifest, goodCatalog, docs)
	if p := checkApp(dir, ""); len(p) != 0 {
		t.Fatalf("%v", p)
	}
	os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte("format: 1\nsettings: [{id: x}]\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "test-record.yaml"), []byte("nonsense: true\n"), 0o644)
	if p := checkApp(dir, ""); len(p) != 2 {
		t.Fatalf("both files are wrong: %v", p)
	}
}
