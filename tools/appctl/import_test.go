package main

// The tests of `appctl import` on whole files (Regulus-Apps#20): three upstream
// files imported through a fake registry and compared with golden drafts, ntfy
// compared with the hand-written manifest, and files that must be refused whole.
// Nothing here uses the network. The fixtures are in testdata/import; each says
// in its header where it was read, at which ref, when, and whether it was
// fetched or reconstructed. Run `go test -run TestImport -update` to rewrite the
// golden files, and read the diff before keeping it.

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

var update = flag.Bool("update", false, "rewrite the golden files of testdata/import")

type importCase struct {
	name, url, id string
}

var importCases = []importCase{
	{"ntfy", "https://raw.githubusercontent.com/binwiederhier/ntfy/v2.38.3/docs/install.md", ""},
	{"gitea-postgres", "https://raw.githubusercontent.com/go-gitea/gitea/v1.22.6/docs/content/installation/with-docker.en-us.md", ""},
	{"vaultwarden-admin", "https://raw.githubusercontent.com/dani-garcia/vaultwarden.wiki/eec835fad1e837517206eafacb6758a6125fd38c/Enabling-admin-page.md", "vaultwarden"},
}

var refusedCases = []importCase{
	{"netdata-refused", "https://raw.githubusercontent.com/netdata/netdata/v2.8.0/packaging/docker/README.md", ""},
	{"synthetic-refused", "https://raw.githubusercontent.com/example/refused/v1.0.0/compose.yaml", ""},
}

// runImportCase runs the command on a fixture and returns its exit code, its
// standard output, the apps directory it wrote to and the fake registry.
func runImportCase(t *testing.T, c importCase, extra ...string) (code int, stdout string, apps string, reg *fakeRegistry) {
	t.Helper()
	env, reg, _ := testEnv(t, c.url, filepath.Join("testdata", "import", c.name, "upstream.yml"))
	apps = filepath.Join(t.TempDir(), "apps")
	args := []string{"-o", apps}
	if c.id != "" {
		args = append(args, "-id", c.id)
	}
	args = append(args, extra...)
	args = append(args, c.url)
	var out, errb bytes.Buffer
	code = runImport(args, &out, &errb, env)
	if code != 0 && len(errb.String()) == 0 {
		t.Errorf("exit %d with nothing on standard error", code)
	}
	return code, out.String(), apps, reg
}

// golden compares got with testdata/import/<case>/<file>.
func golden(t *testing.T, c importCase, file, got string) {
	t.Helper()
	p := filepath.Join("testdata", "import", c.name, file)
	if *update {
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%v (run with -update, and read the result)", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from its golden file:\n--- want\n%s\n--- got\n%s", p, want, got)
	}
}

func readDraft(t *testing.T, apps, id, file string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(apps, id, file))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// idOf is the app id the case produces.
func idOf(c importCase) string {
	if c.id != "" {
		return c.id
	}
	return strings.SplitN(c.name, "-", 2)[0]
}

func TestImportGolden(t *testing.T) {
	for _, c := range importCases {
		t.Run(c.name, func(t *testing.T) {
			code, stdout, apps, reg := runImportCase(t, c)
			if code != 0 {
				t.Fatalf("exit %d\n%s", code, stdout)
			}
			id := idOf(c)
			golden(t, c, "app.yaml", readDraft(t, apps, id, "app.yaml"))
			golden(t, c, "catalog.yaml", readDraft(t, apps, id, "catalog.yaml"))
			report := strings.ReplaceAll(stdout, apps, "apps")
			golden(t, c, "report.md", report)
			// The first line of the draft says where it came from.
			if first := strings.SplitN(readDraft(t, apps, id, "app.yaml"), "\n", 2)[0]; !strings.HasPrefix(first, "# imported from "+c.url+" at ") {
				t.Errorf("first line = %q", first)
			}
			// Only the two files are written, and only under apps/<id>/.
			var files []string
			filepath.Walk(filepath.Dir(apps), func(p string, i os.FileInfo, err error) error {
				if err == nil && !i.IsDir() {
					rel, _ := filepath.Rel(filepath.Dir(apps), p)
					files = append(files, filepath.ToSlash(rel))
				}
				return nil
			})
			sort.Strings(files)
			if want := "apps/" + id + "/app.yaml apps/" + id + "/catalog.yaml"; strings.Join(files, " ") != want {
				t.Errorf("files written = %v, want %s", files, want)
			}
			if len(reg.calls) == 0 {
				t.Error("the registry was never asked")
			}
		})
	}
}

// What a draft says about itself is true: appctl check says exactly what a
// person still has to do, and the validator of Regulus (when REGULUS_BIN names
// a built `regulus`; CI and `make check` build it) finds nothing wrong.
func TestImportDraftChecks(t *testing.T) {
	for _, c := range importCases {
		t.Run(c.name, func(t *testing.T) {
			_, _, apps, _ := runImportCase(t, c)
			dir := filepath.Join(apps, idOf(c))
			var got []string
			for _, p := range checkApp(dir, "") {
				got = append(got, strings.TrimPrefix(p, dir+": "))
			}
			for _, want := range []string{"catalog.yaml: regulus", "README.md is missing", "CHANGELOG.md is missing", "decisions.md is missing"} {
				found := false
				for _, g := range got {
					found = found || strings.HasPrefix(g, want)
				}
				if !found {
					t.Errorf("appctl check must still say %q, it says %v", want, got)
				}
			}
			if len(got) != 4 {
				t.Errorf("appctl check says more than what a person has to choose and write: %v", got)
			}
			// The draft is a manifest appctl can read.
			if _, err := manifestVersion(dir); err != nil {
				t.Errorf("manifestVersion: %v", err)
			}
			bin := os.Getenv("REGULUS_BIN")
			if bin == "" {
				t.Skip("REGULUS_BIN is not set: the validator of Regulus was NOT run on this draft")
			}
			problems, _ := regulusValidate(bin, dir)
			if len(problems) > 0 {
				t.Errorf("the validator of Regulus refuses the draft:\n%s", strings.Join(problems, "\n"))
			}
		})
	}
}

// With -regulus the importer runs the validator itself and puts what it says in
// the report: nothing but what a person still has to choose and write. Skipped
// when REGULUS_BIN is not set.
func TestImportRunsTheValidatorOfRegulus(t *testing.T) {
	bin := os.Getenv("REGULUS_BIN")
	if bin == "" {
		t.Skip("REGULUS_BIN is not set: the validator of Regulus was NOT run by the importer")
	}
	for _, c := range importCases {
		code, stdout, _, _ := runImportCase(t, c, "-regulus", bin)
		if code != 0 {
			t.Fatalf("%s: exit %d", c.name, code)
		}
		if strings.Contains(stdout, "NOT checked") || regexp.MustCompile(`check: [^\n]*\[[a-z_]+\]`).MatchString(stdout) {
			t.Errorf("%s: the validator found something:\n%s", c.name, stdout)
		}
	}
}

func TestImportRefusedWritesNothing(t *testing.T) {
	for _, c := range refusedCases {
		t.Run(c.name, func(t *testing.T) {
			code, stdout, apps, reg := runImportCase(t, c)
			if code != 1 {
				t.Fatalf("exit %d, want 1", code)
			}
			if _, err := os.Stat(apps); !os.IsNotExist(err) {
				t.Errorf("a refused import wrote %s", apps)
			}
			if len(reg.calls) != 0 {
				t.Errorf("a refused import asked the registry: %v", reg.calls)
			}
			golden(t, c, "report.md", stdout)
		})
	}
	// What each refusal names.
	_, out, _, _ := runImportCase(t, refusedCases[0])
	for _, want := range []string{"`netdata` `pid`", "`netdata` `network_mode`", "`netdata` `cap_add`: the capability SYS_PTRACE", "SYS_ADMIN", "apparmor:unconfined", "/var/run/docker.sock", "/proc", "/sys", "/run/dbus", "\"rslave\""} {
		if !strings.Contains(out, want) {
			t.Errorf("the netdata report does not say %s", want)
		}
	}
	_, out, _, _ = runImportCase(t, refusedCases[1])
	for _, want := range []string{"`privileged`", "`build`", "`devices`", "`env_file`", "`network_mode`", "docker.sock", "`brand_new_key`", "`extends`"} {
		if !strings.Contains(out, want) {
			t.Errorf("the synthetic report does not say %s", want)
		}
	}
}

func TestImportJSON(t *testing.T) {
	c := importCases[1]
	code, stdout, _, _ := runImportCase(t, c, "-json")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var r struct {
		Source struct {
			URL, Ref, SHA256, Block string
			ReadAt                  string `json:"read_at"`
		}
		Images    []ImageEntry
		Mapped    []Note
		Dropped   []Note
		Refused   []Note
		Questions []Question
	}
	if err := json.Unmarshal([]byte(stdout), &r); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join("testdata", "import", c.name, "upstream.yml"))
	if r.Source.URL != c.url || r.Source.Ref != "v1.22.6" || r.Source.SHA256 != fileDigest(pageOf(data)) || !strings.HasPrefix(r.Source.Block, "block 1, lines ") || r.Source.ReadAt != "2026-12-08T10:00:00Z" {
		t.Errorf("source = %+v", r.Source)
	}
	if len(r.Images) != 2 || r.Images[0].Digest != fakeDigest("gitea/gitea", "1.22.6") || r.Images[1].Tag != "14.19" || len(r.Images[1].Platforms) != 2 {
		t.Errorf("images = %+v", r.Images)
	}
	if len(r.Questions) == 0 || r.Questions[0].ID != "Q1" || r.Questions[0].Text == "" {
		t.Errorf("questions = %+v", r.Questions)
	}
	if r.Mapped == nil || r.Dropped == nil || r.Refused == nil {
		t.Error("the lists must be present, empty or not")
	}
	// the secret's value is nowhere in the report
	if strings.Contains(stdout, "PASSWD=gitea") || regexp.MustCompile(`"text":[^\n]*value[^\n]*gitea"`).MatchString(stdout) {
		t.Error("a secret's value appears in the report")
	}
	// the same data as the Markdown
	_, md, _, _ := runImportCase(t, c)
	for _, q := range r.Questions {
		if !strings.Contains(md, "**"+q.ID+"**") {
			t.Errorf("%s is in the JSON and not in the Markdown", q.ID)
		}
	}
}

// A secret's value is never copied: not into the draft, not into the report.
func TestImportNeverCopiesASecret(t *testing.T) {
	c := importCases[1]
	_, md, apps, _ := runImportCase(t, c)
	app := readDraft(t, apps, "gitea", "app.yaml")
	for _, text := range []string{app, md} {
		for _, bad := range []string{"PASSWD=gitea", "PASSWORD=gitea", "PASSWD: gitea", "PASSWORD: gitea"} {
			if strings.Contains(text, bad) {
				t.Errorf("%q appears in\n%s", bad, text)
			}
		}
	}
	if !strings.Contains(app, "{{ secret.") || !strings.Contains(app, "generate: 32") {
		t.Errorf("the secrets are not declared:\n%s", app)
	}
	// the two variables that held the same value became one secret
	if n := strings.Count(app, "generate: 32"); n != 1 {
		t.Errorf("%d secrets declared, want 1 (the same password for Gitea and PostgreSQL)", n)
	}
}

// -id of an app that exists writes nothing and prints a diff instead.
func TestImportExistingAppIsADiff(t *testing.T) {
	c := importCases[0]
	env, _, _ := testEnv(t, c.url, filepath.Join("testdata", "import", c.name, "upstream.yml"))
	apps := t.TempDir()
	if err := os.MkdirAll(filepath.Join(apps, "ntfy"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := "name: ntfy\nservices: {}\n"
	if err := os.WriteFile(filepath.Join(apps, "ntfy", "app.yaml"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := runImport([]string{"-o", apps, "-id", "ntfy", c.url}, &out, &errb, env); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "The app exists already: nothing was written") || !strings.Contains(out.String(), "+ ") {
		t.Errorf("no diff in\n%s", out.String())
	}
	if b, _ := os.ReadFile(filepath.Join(apps, "ntfy", "app.yaml")); string(b) != old {
		t.Error("an existing app.yaml was changed")
	}
	if _, err := os.Stat(filepath.Join(apps, "ntfy", "catalog.yaml")); err == nil {
		t.Error("catalog.yaml was written next to an existing app")
	}
}

func TestImportUsageAndErrors(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"import"}, &out, &errb); code != 2 {
		t.Errorf("no url: exit %d, want 2", code)
	}
	if code := run([]string{"import", "-nonsense", "x"}, &out, &errb); code != 2 {
		t.Errorf("a bad flag: exit %d, want 2", code)
	}
	env := importEnv{Source: &fakeSource{files: map[string][]byte{}}, Registry: newFakeRegistry()}
	for _, u := range []string{"http://raw.githubusercontent.com/a/b/v1.0.0/c.yml", "https://raw.githubusercontent.com/a/b/main/c.yml", "https://example.org/c.yml"} {
		errb.Reset()
		if code := runImport([]string{"-o", t.TempDir(), u}, &out, &errb, env); code != 1 || !strings.Contains(errb.String(), "error:") {
			t.Errorf("%s: exit %d, stderr %q", u, code, errb.String())
		}
	}
	if !strings.Contains(usage, "appctl import") {
		t.Error("the usage text does not list import")
	}
}

// ---- ntfy, compared ----

// flatten turns a decoded YAML value into path → value pairs.
func flatten(prefix string, v any, out map[string]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			flatten(prefix+"."+k, e, out)
		}
	case []any:
		for i, e := range x {
			flatten(prefix+"."+itoa(i), e, out)
		}
	default:
		b, _ := json.Marshal(x)
		out[prefix] = string(b)
	}
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

var digestInTest = regexp.MustCompile(`@sha256:[0-9a-f]{64}`)

func loadFlat(t *testing.T, file string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := yaml.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	flatten("", v, out)
	for k, s := range out {
		out[k] = digestInTest.ReplaceAllString(s, "@sha256:DIGEST") // the fake registry's digest is not the real one
	}
	return out
}

// ntfyDifferences is every difference between the draft of the importer and the
// hand-written apps/ntfy, each with the words that docs/app-import.md,
// "ntfy, compared", must contain for it. A difference that is not here is a bug
// of the importer (or the hand-written file changed); one that is not in the
// document fails the test too.
var ntfyDifferences = []struct {
	path string // a prefix of the paths that differ
	doc  string // must be in the document's section
}{
	{".services.ntfy.environment.TZ", "`TZ`"},
	{".services.ntfy.environment.NTFY_", "`NTFY_*`"},
	{".services.ntfy.ports.0", "`2586:2586`"},
	{".services.ntfy.volumes", "`{{ volume.cache }}`"},
	{".services.ntfy.healthcheck.test", "health check"},
	{".x-regulus.volumes", "`x-regulus.volumes`"},
	{".x-regulus.description", "description"},
	{".x-regulus.publish", "`publish`"},
	{".x-regulus.limits", "`limits`"},
	{".x-regulus.backup", "`backup`"},
}

func TestImportNtfyComparedWithTheHandWrittenManifest(t *testing.T) {
	c := importCases[0]
	_, _, apps, _ := runImportCase(t, c)
	draft := loadFlat(t, filepath.Join(apps, "ntfy", "app.yaml"))
	hand := loadFlat(t, filepath.Join("..", "..", "apps", "ntfy", "app.yaml"))

	var diff []string
	seen := map[string]bool{}
	for k, v := range draft {
		seen[k] = true
		if hv, ok := hand[k]; !ok || hv != v {
			diff = append(diff, k)
		}
	}
	for k := range hand {
		if !seen[k] {
			diff = append(diff, k)
		}
	}
	sort.Strings(diff)

	section := ntfyComparedSection(t)
	covered := map[string]bool{}
	for _, d := range diff {
		ok := false
		for _, e := range ntfyDifferences {
			if strings.HasPrefix(d, e.path) {
				ok, covered[e.path] = true, true
			}
		}
		if !ok {
			t.Errorf("an unexplained difference between the draft and apps/ntfy/app.yaml: %s\n  draft: %s\n  hand:  %s", d, draft[d], hand[d])
		}
	}
	for _, e := range ntfyDifferences {
		if !covered[e.path] {
			t.Errorf("the list of expected differences names %s, which no longer differs: remove it from the test and from docs/app-import.md", e.path)
		}
		if !strings.Contains(section, e.doc) {
			t.Errorf(`docs/app-import.md, "ntfy, compared", does not mention %s`, e.doc)
		}
	}
	// What is the same, said once: the image (but for the fake digest), the command, the
	// user, the restart policy, init, the name and the version.
	for _, k := range []string{".name", ".services.ntfy.image", ".services.ntfy.command.0", ".services.ntfy.user", ".services.ntfy.restart", ".services.ntfy.init", ".x-regulus.id", ".x-regulus.version", ".x-regulus.title.en"} {
		if draft[k] != hand[k] || draft[k] == "" {
			t.Errorf("%s: draft %s, hand-written %s", k, draft[k], hand[k])
		}
	}
	// The catalog: what the importer leaves to a person, and what it takes from the address.
	catDraft := readDraft(t, apps, "ntfy", "catalog.yaml")
	for _, want := range []string{"regulus: TODO", "category: TODO", "upstream: https://github.com/binwiederhier/ntfy"} {
		if !strings.Contains(catDraft, want) {
			t.Errorf("catalog.yaml has no %q:\n%s", want, catDraft)
		}
	}
	for _, want := range []string{"`catalog.yaml`", "suggested", "upstream: https://github.com/binwiederhier/ntfy"} {
		if !strings.Contains(section, want) {
			t.Errorf(`docs/app-import.md, "ntfy, compared", does not mention %s`, want)
		}
	}
}

func ntfyComparedSection(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "app-import.md"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	i := strings.Index(s, "\n## ntfy, compared")
	if i < 0 {
		t.Fatal(`docs/app-import.md has no "ntfy, compared" section`)
	}
	rest := s[i+1:]
	if j := strings.Index(rest[3:], "\n## "); j >= 0 {
		rest = rest[:j+3]
	}
	return rest
}

func TestImportDraftCatalogSheet(t *testing.T) {
	c := importCases[0]
	_, _, apps, _ := runImportCase(t, c)
	raw := readDraft(t, apps, "ntfy", "catalog.yaml")

	var cat catalog
	if err := yaml.Unmarshal([]byte(raw), &cat); err != nil {
		t.Fatalf("yaml.Unmarshal: %v\n%s", err, raw)
	}
	if cat.Sheet == nil {
		t.Fatal("expected sheet to be drafted")
	}
	if cat.Sheet.License != "TODO" || cat.Sheet.Tagline.EN != "TODO" || cat.Sheet.Tagline.IT != "TODO" || cat.Sheet.Description.EN != "TODO" || cat.Sheet.Description.IT != "TODO" {
		t.Errorf("sheet TODOs = %+v", cat.Sheet)
	}
	if cat.Sheet.Links.Home != "https://github.com/binwiederhier/ntfy" || cat.Sheet.Links.Source != "https://github.com/binwiederhier/ntfy" {
		t.Errorf("sheet.links = %+v", cat.Sheet.Links)
	}
	if cat.Sheet.Links.Docs != "" || cat.Sheet.Links.Support != "" || cat.Sheet.Links.Changelog != "" || len(cat.Sheet.Screenshots) != 0 {
		t.Errorf("sheet must not invent links or screenshots: %+v", cat.Sheet)
	}
	if cat.Internet == nil || cat.Internet.Runtime != "optional" || cat.Internet.Why.EN != "TODO" || cat.Internet.Why.IT != "TODO" {
		t.Errorf("internet = %+v", cat.Internet)
	}
	if cat.Access == nil || len(cat.Access.Interfaces) != 1 || cat.Access.Interfaces[0].Name.EN != "TODO" || cat.Access.Interfaces[0].Name.IT != "TODO" {
		t.Errorf("access = %+v", cat.Access)
	}
	if cat.Requirements == nil || len(cat.Requirements.Architectures) != 2 || cat.Requirements.Architectures[0] != "amd64" || cat.Requirements.Architectures[1] != "arm64" {
		t.Errorf("requirements.architectures = %+v", cat.Requirements)
	}
	if _, err := parseCatalog([]byte(raw)); err == nil {
		t.Fatal("expected parseCatalog to fail on draft catalog.yaml with TODOs")
	}
}

func TestImportDraftSettings(t *testing.T) {
	compose := `services:
  app:
    image: binwiederhier/ntfy:v2.38.3
    ports:
      - "127.0.0.1:${APP_PORT:-8080}:8080"
    environment:
      - APP_PORT_COPY=${APP_PORT:-8080}
      - PUBLIC_URL=${PUBLIC_URL}
      - BARE_OPT
      - CUSTOM_AUTH=${AUTH_API_KEY:-never_copy_me}
`
	rawURL := "https://raw.githubusercontent.com/binwiederhier/ntfy/v2.38.3/compose.yaml"
	composeFile := filepath.Join(t.TempDir(), "compose.yaml")
	if err := os.WriteFile(composeFile, []byte(compose), 0o644); err != nil {
		t.Fatal(err)
	}
	env, _, _ := testEnv(t, rawURL, composeFile)
	apps := t.TempDir()
	var out, errb bytes.Buffer
	if code := runImport([]string{"-o", apps, "-id", "demo", rawURL}, &out, &errb, env); code != 0 {
		t.Fatalf("exit %d: %s\n%s", code, errb.String(), out.String())
	}
	md := out.String()
	if !strings.Contains(md, "settings.yaml") {
		t.Errorf("report does not list settings.yaml:\n%s", md)
	}
	raw := readDraft(t, apps, "demo", "settings.yaml")
	if strings.Contains(raw, "never_copy_me") {
		t.Fatalf("secret default was copied into settings.yaml:\n%s", raw)
	}
	var f settingsFile
	if err := yaml.Unmarshal([]byte(raw), &f); err != nil {
		t.Fatalf("yaml.Unmarshal: %v\n%s", err, raw)
	}
	if _, err := parseSettings([]byte(raw)); err == nil || !strings.Contains(err.Error(), "TODO") {
		t.Fatalf("expected parseSettings to fail on TODO, got: %v", err)
	}
	if f.Format != 1 {
		t.Errorf("format = %d, want 1", f.Format)
	}
	byID := map[string]setting{}
	for _, s := range f.Settings {
		byID[s.ID] = s
	}
	// 1. A variable with a default (used twice: ports + environment -> deduplicated to 1)
	if len(f.Settings) != 4 {
		t.Fatalf("got %d settings (%v), want 4", len(f.Settings), f.Settings)
	}
	port, ok := byID["app_port"]
	if !ok || port.Type != "string" || port.Default != "8080" || port.Level != "basic" || port.Target.Env == nil || port.Target.Env.Name != "APP_PORT" || port.Target.Env.Service != "app" {
		t.Errorf("app_port = %+v", port)
	}
	if !strings.HasPrefix(port.Label.EN, "TODO") || !strings.HasPrefix(port.Label.IT, "TODO") || !strings.HasPrefix(port.Help.EN, "TODO") || !strings.HasPrefix(port.Help.IT, "TODO") {
		t.Errorf("app_port labels/help should be TODO: %+v", port)
	}
	// 2. No default (${PUBLIC_URL} and bare BARE_OPT)
	pub, ok := byID["public_url"]
	if !ok || pub.Type != "string" || pub.Default != nil || !pub.Required {
		t.Errorf("public_url = %+v", pub)
	}
	bare, ok := byID["bare_opt"]
	if !ok || bare.Type != "string" || bare.Default != nil || !bare.Required {
		t.Errorf("bare_opt = %+v", bare)
	}
	// 3. A secret (${AUTH_API_KEY:-never_copy_me}) -> type: secret, no default
	sec, ok := byID["auth_api_key"]
	if !ok || sec.Type != "secret" || sec.Secret != "typed" || sec.Default != nil || !sec.Required {
		t.Errorf("auth_api_key = %+v", sec)
	}
	// 4. appctl check fails until TODOs are filled
	problems := checkApp(filepath.Join(apps, "demo"), "")
	hasTODO := false
	for _, p := range problems {
		if strings.Contains(p, "TODO") && strings.Contains(p, "settings.yaml") {
			hasTODO = true
			break
		}
	}
	if !hasTODO {
		t.Errorf("expected appctl check to report TODO in settings.yaml, got: %v", problems)
	}
}
