package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

const sum1 = "1111111111111111111111111111111111111111111111111111111111111111"
const sum2 = "2222222222222222222222222222222222222222222222222222222222222222"

// fixture writes the small files of one release into the assets directory and
// returns the release as the GitHub API would list it.
func fixture(t *testing.T, assets, id, ver string) release {
	t.Helper()
	tag := "app/" + id + "/v" + ver
	dir := assetDir(assets, tag)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mf := strings.ReplaceAll(strings.Replace(goodManifest, "version: 1.4.0", "version: "+ver, 1), "radarr", id)
	write(fmt.Sprintf("%s_%s_app.yaml", id, ver), mf)
	write(fmt.Sprintf("%s_%s_catalog.yaml", id, ver), goodCatalog)
	pkg := fmt.Sprintf("%s_%s.tar.gz", id, ver)
	write(pkg+".sha256", sum1+"  "+pkg+"\n")
	return release{Tag: tag, Prerelease: strings.Contains(ver, "-"), Published: "2026-11-30T10:00:00Z",
		Assets: []asset{{Name: pkg, Size: 1000, URL: "https://example.test/" + pkg}, {Name: pkg + ".sha256", Size: 90, URL: "https://example.test/" + pkg + ".sha256"}}}
}

func opts(assets string, rels ...release) buildOptions {
	return buildOptions{releases: rels, assets: assets, yanked: map[string]string{}, repo: "Stellatinus/Regulus-Apps", now: t0, validFor: 21 * 24 * time.Hour}
}

func TestBuildIndex(t *testing.T) {
	a := t.TempDir()
	rels := []release{
		fixture(t, a, "radarr", "1.4.0-alpha.1"),
		fixture(t, a, "radarr", "1.4.0"),
		fixture(t, a, "radarr", "1.5.0-beta.1"),
		fixture(t, a, "sonarr", "1.0.0-alpha.1"),
		{Tag: "v1.0.0"},                         // a Regulus tag: not ours
		{Tag: "plugin/disks/v0.1.0"},            // a plugin: not ours
		{Tag: "app/radarr/v9.9.9", Draft: true}, // a draft is not published
	}
	ix, err := buildIndex(opts(a, rels...))
	if err != nil {
		t.Fatal(err)
	}
	if ix.Format != 1 || ix.Source != "regulus-apps" || ix.IssuedAt != "2026-12-01T09:00:00Z" || ix.Expires != "2026-12-22T09:00:00Z" {
		t.Fatalf("header = %+v", ix)
	}
	if len(ix.Apps) != 2 || ix.Apps[0].ID != "radarr" || ix.Apps[1].ID != "sonarr" {
		t.Fatalf("apps = %+v", ix.Apps)
	}
	r := ix.Apps[0]
	if len(r.Versions) != 3 || r.Versions[0].Version != "1.5.0-beta.1" || r.Versions[1].Version != "1.4.0" || r.Versions[2].Version != "1.4.0-alpha.1" {
		t.Fatalf("versions must be newest first: %+v", r.Versions)
	}
	if r.Versions[0].Channel != "beta" || r.Versions[1].Channel != "stable" || r.Versions[2].Channel != "alpha" {
		t.Fatalf("channels = %+v", r.Versions)
	}
	if r.Category != "media" || !r.Suggested || r.Upstream != "https://radarr.video" || r.Title.IT != "Radarr" {
		t.Fatalf("catalog fields = %+v", r)
	}
	if r.Homepage != "https://github.com/Stellatinus/Regulus-Apps/tree/main/apps/radarr" {
		t.Fatalf("homepage = %q", r.Homepage)
	}
	stable := r.Versions[1]
	if stable.Artifact.SHA256 != sum1 || stable.Artifact.Size != 1000 || !strings.HasPrefix(stable.Artifact.URL, "https://") {
		t.Fatalf("artifact = %+v", stable.Artifact)
	}
	if stable.Regulus != ">=0.4.0" || len(stable.Images) != 1 || len(stable.Permissions) != 1 {
		t.Fatalf("manifest fields = %+v", stable)
	}
	data, _ := json.Marshal(ix)
	for _, want := range []string{`"yanked":false`, `"format":1`, `"suggested":true`} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("index.json lacks %s", want)
		}
	}
	if err := verifyIndex(data, t0.Add(time.Minute), time.Hour); err != nil {
		t.Fatalf("a fresh index is refused: %v", err)
	}
}

// The index is read by Regulus, which decodes a localized text as a map keyed
// by "en" and "it", as the manifest writes it: a Go field name (EN, IT) in the
// JSON would be silently ignored.
func TestIndexTextKeysAreLowerCase(t *testing.T) {
	a := t.TempDir()
	ix, err := buildIndex(opts(a, fixture(t, a, "radarr", "1.4.0")))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(ix)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"title":{"en":"Radarr","it":"Radarr"}`) || strings.Contains(string(b), `"EN"`) {
		t.Fatalf("index text keys: %s", b)
	}
}

func TestYankedVersionsStayListed(t *testing.T) {
	a := t.TempDir()
	r1 := fixture(t, a, "radarr", "1.4.0")
	o := opts(a, r1)
	o.yanked = map[string]string{"radarr 1.4.0": "removed from the catalog"}
	ix, err := buildIndex(o)
	if err != nil {
		t.Fatal(err)
	}
	v := ix.Apps[0].Versions[0]
	if !v.Yanked || v.YankReason != "removed from the catalog" || v.Artifact.URL == "" {
		t.Fatalf("a yanked version must stay listed and downloadable: %+v", v)
	}
	// A typo in yanked.txt is an error, not a silently ignored line.
	o = opts(a, r1)
	o.yanked = map[string]string{"radarr 1.4.1": ""}
	if _, err := buildIndex(o); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("an unknown yanked version: %v", err)
	}
}

func TestBuildIndexRefusesInconsistentReleases(t *testing.T) {
	good := func(a string) release { return fixture(t, a, "radarr", "1.4.0") }
	pkgSum := func(a string, r release) string {
		return filepath.Join(assetDir(a, r.Tag), "radarr_1.4.0.tar.gz.sha256")
	}
	t.Run("manifest of another version", func(t *testing.T) {
		a := t.TempDir()
		r := good(a)
		other := fixture(t, a, "radarr", "1.4.1")
		os.Rename(filepath.Join(assetDir(a, other.Tag), "radarr_1.4.1_app.yaml"), filepath.Join(assetDir(a, r.Tag), "radarr_1.4.0_app.yaml"))
		if _, err := buildIndex(opts(a, r)); err == nil || !strings.Contains(err.Error(), "app.yaml says") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("prerelease flag disagrees with the version", func(t *testing.T) {
		a := t.TempDir()
		r := good(a)
		r.Prerelease = true
		if _, err := buildIndex(opts(a, r)); err == nil || !strings.Contains(err.Error(), "prerelease") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("no package", func(t *testing.T) {
		a := t.TempDir()
		r := good(a)
		r.Assets = nil
		if _, err := buildIndex(opts(a, r)); err == nil || !strings.Contains(err.Error(), "no radarr_1.4.0.tar.gz") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("missing checksum", func(t *testing.T) {
		a := t.TempDir()
		r := good(a)
		os.Remove(pkgSum(a, r))
		if _, err := buildIndex(opts(a, r)); err == nil || !strings.Contains(err.Error(), "no checksum") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("checksum of another file", func(t *testing.T) {
		a := t.TempDir()
		r := good(a)
		os.WriteFile(pkgSum(a, r), []byte(sum1+"  other.tar.gz\n"), 0o644)
		if _, err := buildIndex(opts(a, r)); err == nil || !strings.Contains(err.Error(), ".sha256 is not") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("missing manifest asset", func(t *testing.T) {
		a := t.TempDir()
		r := good(a)
		os.Remove(filepath.Join(assetDir(a, r.Tag), "radarr_1.4.0_app.yaml"))
		if _, err := buildIndex(opts(a, r)); err == nil || !strings.Contains(err.Error(), "app.yaml") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("missing catalog asset", func(t *testing.T) {
		a := t.TempDir()
		r := good(a)
		os.Remove(filepath.Join(assetDir(a, r.Tag), "radarr_1.4.0_catalog.yaml"))
		if _, err := buildIndex(opts(a, r)); err == nil || !strings.Contains(err.Error(), "catalog.yaml") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("a manifest Regulus refuses", func(t *testing.T) {
		a := t.TempDir()
		r := good(a)
		o := opts(a, r)
		o.regulus = fakeRegulus(t, refusal)
		if _, err := buildIndex(o); err == nil || !strings.Contains(err.Error(), "Regulus refuses") || !strings.Contains(err.Error(), "privileged") {
			t.Fatalf("err = %v", err)
		}
		o.regulus = fakeRegulus(t, `echo '{"ok": true, "findings": []}'`)
		if _, err := buildIndex(o); err != nil {
			t.Fatalf("a manifest Regulus accepts: %v", err)
		}
	})
	t.Run("two releases of one version", func(t *testing.T) {
		a := t.TempDir()
		r := good(a)
		if _, err := buildIndex(opts(a, r, r)); err == nil || !strings.Contains(err.Error(), "two releases") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("a tag that is not a version", func(t *testing.T) {
		a := t.TempDir()
		if _, err := buildIndex(opts(a, release{Tag: "app/radarr/vlatest"})); err == nil || !strings.Contains(err.Error(), "not a version") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestEmptyIndexIsValid(t *testing.T) {
	ix, err := buildIndex(opts(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(ix)
	if !bytes.Contains(data, []byte(`"apps":[]`)) {
		t.Fatalf("an index with no app must say apps: [] and not null: %s", data)
	}
}

func TestVerifyIndex(t *testing.T) {
	a := t.TempDir()
	ix, _ := buildIndex(opts(a, fixture(t, a, "radarr", "1.4.0")))
	data, _ := json.Marshal(ix)
	now := t0.Add(10 * time.Minute)
	if err := verifyIndex(data, now, time.Hour); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		now time.Time
		mod func(string) string
		max time.Duration
	}{
		"issued too long ago":  {now: t0.Add(3 * time.Hour), max: time.Hour},
		"issued in the future": {now: t0.Add(-time.Hour), max: time.Hour},
		"expired":              {now: t0.Add(22 * 24 * time.Hour), max: 30 * 24 * time.Hour},
		"valid for too long":   {now: now, max: time.Hour, mod: func(s string) string { return strings.Replace(s, "2026-12-22T09:00:00Z", "2027-12-22T09:00:00Z", 1) }},
		"wrong format":         {now: now, max: time.Hour, mod: func(s string) string { return strings.Replace(s, `"format":1`, `"format":2`, 1) }},
		"no source":            {now: now, max: time.Hour, mod: func(s string) string { return strings.Replace(s, `"source":"regulus-apps"`, `"source":""`, 1) }},
		"insecure url":         {now: now, max: time.Hour, mod: func(s string) string { return strings.Replace(s, "https://example.test", "http://example.test", 1) }},
		"not json":             {now: now, max: time.Hour, mod: func(string) string { return "{" }},
	} {
		d := string(data)
		if c.mod != nil {
			d = c.mod(d)
		}
		if err := verifyIndex([]byte(d), c.now, c.max); err == nil {
			t.Errorf("%s: the index was accepted", name)
		}
	}
}

func TestReadYanked(t *testing.T) {
	dir := t.TempDir()
	write := func(s string) string {
		f := filepath.Join(dir, "y.txt")
		os.WriteFile(f, []byte(s), 0o644)
		return f
	}
	got, err := readYanked(write("# comment\n\nradarr 1.4.0 removed, test only\nother 1.0.0-beta.1\n"))
	if err != nil || got["radarr 1.4.0"] != "removed, test only" || got["other 1.0.0-beta.1"] != "" || len(got) != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, bad := range []string{"radarr\n", "Radarr 1.4.0\n", "radarr v1.4.0\n", "radarr 1.0\n", "a-b 0.1.0\na-b 0.1.0\n"} {
		if _, err := readYanked(write(bad)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if got, err := readYanked(filepath.Join(dir, "absent.txt")); err != nil || len(got) != 0 {
		t.Fatalf("an absent file means nothing yanked: %v %v", got, err)
	}
}

func TestRunCommands(t *testing.T) {
	root := t.TempDir()
	var out, errb bytes.Buffer
	dir := writeApp(t, root, "radarr", goodManifest, goodCatalog, map[string]string{"README.md": "x", "CHANGELOG.md": "## 1.4.0\n\nFirst.\n", "decisions.md": "x"})
	if code := run([]string{"check", dir}, &out, &errb); code != 0 {
		t.Fatalf("check = %d: %s", code, errb.String())
	}
	if code := run([]string{"check", "-release", "1.4.0", dir}, &out, &errb); code != 0 {
		t.Fatalf("check -release = %d: %s", code, errb.String())
	}
	out.Reset()
	if code := run([]string{"version", dir}, &out, &errb); code != 0 || strings.TrimSpace(out.String()) != "1.4.0" {
		t.Fatalf("version = %d %q", code, out.String())
	}
	out.Reset()
	if code := run([]string{"notes", dir, "1.4.0"}, &out, &errb); code != 0 || strings.TrimSpace(out.String()) != "First." {
		t.Fatalf("notes = %d %q", code, out.String())
	}
	errb.Reset()
	bad := writeApp(t, root, "bad", "name: bad\n", "", map[string]string{})
	if code := run([]string{"check", dir, bad}, &out, &errb); code != 1 || !strings.Contains(errb.String(), "bad:") {
		t.Fatalf("a bad app must fail the run: %d %s", code, errb.String())
	}
	if code := run(nil, &out, &errb); code != 2 {
		t.Fatalf("no arguments = %d", code)
	}
	if code := run([]string{"nothing"}, &out, &errb); code != 2 {
		t.Fatalf("unknown command = %d", code)
	}

	// index end to end through the command line, with a fixed time.
	a := t.TempDir()
	r := fixture(t, a, "radarr", "1.4.0")
	rj, _ := json.Marshal([]release{r})
	rf := filepath.Join(t.TempDir(), "releases.json")
	os.WriteFile(rf, rj, 0o644)
	yf := filepath.Join(t.TempDir(), "yanked.txt")
	os.WriteFile(yf, []byte("# nothing\n"), 0o644)
	of := filepath.Join(t.TempDir(), "index.json")
	if code := run([]string{"index", "-releases", rf, "-assets", a, "-repo", "Stellatinus/Regulus-Apps", "-yanked", yf, "-now", "2026-12-01T09:00:00Z", "-o", of}, &out, &errb); code != 0 {
		t.Fatalf("index = %d: %s", code, errb.String())
	}
	data, _ := os.ReadFile(of)
	if err := verifyIndex(data, t0.Add(time.Minute), time.Hour); err != nil {
		t.Fatalf("the index the command wrote is refused: %v", err)
	}
	if code := run([]string{"check-yanked", yf}, &out, &errb); code != 0 {
		t.Fatalf("check-yanked = %d", code)
	}
}
