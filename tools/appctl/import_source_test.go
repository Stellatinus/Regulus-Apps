package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSourceAddr(t *testing.T) {
	sha := strings.Repeat("a1", 20)
	good := []struct{ url, ref, kind, repo, path string }{
		{"https://raw.githubusercontent.com/binwiederhier/ntfy/v2.38.3/docs/install.md", "v2.38.3", "tag", "ntfy", "docs/install.md"},
		{"https://raw.githubusercontent.com/o/r/1.34.3/compose.yaml", "1.34.3", "tag", "r", "compose.yaml"},
		{"https://raw.githubusercontent.com/o/r/2024.12.0-rc1/a/b.yml", "2024.12.0-rc1", "tag", "r", "a/b.yml"},
		{"https://raw.githubusercontent.com/o/r/" + sha + "/compose.yaml", sha, "commit", "r", "compose.yaml"},
		{"https://raw.githubusercontent.com/o/r/refs/tags/v1.0.0/compose.yaml", "v1.0.0", "tag", "r", "compose.yaml"},
		{"https://github.com/o/r/raw/v1.0.0/compose.yaml", "v1.0.0", "tag", "r", "compose.yaml"},
		{"https://github.com/o/r/raw/refs/tags/v1.0.0/compose.yaml", "v1.0.0", "tag", "r", "compose.yaml"},
	}
	for _, g := range good {
		a, err := parseSourceAddr(g.url)
		if err != nil || a.Ref != g.ref || a.Kind != g.kind || a.Repo != g.repo || a.Path != g.path {
			t.Errorf("%s: %+v, %v", g.url, a, err)
		}
	}
	bad := map[string]string{
		"http://raw.githubusercontent.com/o/r/v1.0.0/c.yml":                 "https",
		"https://raw.githubusercontent.com/o/r/main/compose.yaml":           "branch",
		"https://raw.githubusercontent.com/o/r/master/compose.yaml":         "branch",
		"https://raw.githubusercontent.com/o/r/refs/heads/main/c.yaml":      "branch",
		"https://raw.githubusercontent.com/o/r/latest/c.yaml":               "branch",
		"https://raw.githubusercontent.com/o/r/stable/c.yaml":               "branch",
		"https://raw.githubusercontent.com/o/r/abc1234/c.yaml":              "abbreviated",
		"https://raw.githubusercontent.com/o/r/v1.0.0":                      "expected",
		"https://raw.githubusercontent.com/o/r/v1.0.0/a/../b.yaml":          "clean",
		"https://raw.githubusercontent.com/o/r/v1.0.0/c.yaml?token=x":       "query",
		"https://user@raw.githubusercontent.com/o/r/v1.0.0/c.yaml":          "https",
		"https://gitlab.com/o/r/-/raw/main/c.yaml":                          "branch",
		"https://gitlab.com/o/r/-/blob/v1.0.0/c.yaml":                       "expected",
		"https://gitlab.com/c.yaml":                                         "expected",
		"https://codeberg.org/o/r/raw/branch/main/c.yaml":                   "branch",
		"https://codeberg.org/o/r/raw/tag/main/c.yaml":                      "version tag",
		"https://codeberg.org/o/r/raw/commit/abc1234/c.yaml":                "whole commit",
		"https://codeberg.org/o/r/src/tag/v1.0.0/c.yaml":                    "expected",
		"https://bitbucket.org/o/r/raw/v1.0.0/c.yaml":                       "not understood",
		"https://example.org/compose.yaml":                                  "not understood",
		"https://github.com/o/r/blob/v1.0.0/c.yaml":                         "expected",
		"https://raw.githubusercontent.com/o/r/feature-1/c.yaml":            "branch",
		"https://raw.githubusercontent.com/wiki/o/r/Page.md":                "branch",
		"ftp://raw.githubusercontent.com/o/r/v1.0.0/c.yaml":                 "https",
		"https://raw.githubusercontent.com/o/r/refs/remotes/origin/x/c.yml": "branch or another ref",
	}
	for u, want := range bad {
		if _, err := parseSourceAddr(u); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", u, err, want)
		}
	}
}

func TestHTTPSource(t *testing.T) {
	big := strings.Repeat("a: b\n", maxComposeBytes/5+10)
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "services: {}\n") })
	mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, big) })
	mux.HandleFunc("/exact", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, strings.Repeat("#", maxComposeBytes))
	})
	mux.HandleFunc("/missing", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	mux.HandleFunc("/same", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/ok", http.StatusFound) })
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "elsewhere") }))
	defer other.Close()
	mux.HandleFunc("/away", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL+"/x", http.StatusFound) })
	mux.HandleFunc("/downgrade", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1:1/x", http.StatusFound)
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	s := newHTTPSource(srv.Client())
	ctx := context.Background()

	if b, err := s.Fetch(ctx, srv.URL+"/ok"); err != nil || string(b) != "services: {}\n" {
		t.Errorf("ok: %q, %v", b, err)
	}
	if b, err := s.Fetch(ctx, srv.URL+"/exact"); err != nil || len(b) != maxComposeBytes {
		t.Errorf("a file of exactly 256 KiB is accepted: %d, %v", len(b), err)
	}
	if b, err := s.Fetch(ctx, srv.URL+"/same"); err != nil || len(b) == 0 {
		t.Errorf("a redirect inside the host is followed: %v", err)
	}
	for path, want := range map[string]string{"/big": "larger than 256 KiB", "/missing": "404", "/away": "redirect to another host", "/downgrade": "another host", "/loop": "too many redirects"} {
		if _, err := s.Fetch(ctx, srv.URL+path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", path, err, want)
		}
	}
	for _, u := range []string{"http://127.0.0.1/x", "file:///etc/passwd", "ftp://x/y", "https:///nohost", "https://user:pw@127.0.0.1/x"} {
		if _, err := s.Fetch(ctx, u); err == nil || !strings.Contains(err.Error(), "not an https address") {
			t.Errorf("%s: err = %v", u, err)
		}
	}
}

func TestParseCompose(t *testing.T) {
	t.Run("anchors, aliases and merge keys are expanded", func(t *testing.T) {
		om, err := parseCompose([]byte("x-c: &c\n  restart: always\n  init: true\nservices:\n  a:\n    <<: *c\n    image: i\n    restart: no\n  b:\n    <<: *c\n    image: j\n"))
		if err != nil {
			t.Fatal(err)
		}
		svcs := om.m["services"].(*omap)
		a, b := svcs.m["a"].(*omap), svcs.m["b"].(*omap)
		if a.m["restart"] != "no" || a.m["init"] != true || b.m["restart"] != "always" {
			t.Errorf("a = %+v b = %+v", a.m, b.m)
		}
	})
	t.Run("order of keys is the file's", func(t *testing.T) {
		om := mustParse(t, "z: 1\na: 2\nm: 3\n")
		if strings.Join(om.keys, "") != "zam" {
			t.Errorf("keys = %v", om.keys)
		}
	})
	t.Run("an alias bomb is refused", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("a: &a [x, x, x, x, x, x, x, x, x, x]\n")
		prev := "a"
		for i := 0; i < 8; i++ {
			name := fmt.Sprintf("l%d", i)
			fmt.Fprintf(&b, "%s: &%s [*%s, *%s, *%s, *%s, *%s, *%s, *%s, *%s, *%s, *%s]\n", name, name, prev, prev, prev, prev, prev, prev, prev, prev, prev, prev)
			prev = name
		}
		if _, err := parseCompose([]byte(b.String())); err == nil || !strings.Contains(err.Error(), "expanded") {
			t.Errorf("err = %v", err)
		}
	})
	for name, c := range map[string]struct{ text, want string }{
		"two documents":       {"a: 1\n---\nb: 2\n", "one YAML document"},
		"a list":              {"- a\n- b\n", "not a mapping"},
		"duplicate key":       {"a: 1\na: 2\n", "is repeated"},
		"not yaml":            {"a: [1, 2\n", "not valid YAML"},
		"empty":               {"", "empty"},
		"a merge of a scalar": {"a: &x 1\nb:\n  <<: *x\n", "must name a mapping"},
		"too large":           {strings.Repeat("#", maxComposeBytes+1), "larger than 256 KiB"},
	} {
		if _, err := parseCompose([]byte(c.text)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

// include, extends and env_file are refused and never followed: the fake source
// would answer for any address, and records every one it is asked.
func TestImportNeverFollowsAnything(t *testing.T) {
	url := "https://raw.githubusercontent.com/o/r/v1.0.0/compose.yaml"
	text := "include:\n  - other.yml\nservices:\n  a:\n    image: x/y:1.0.0\n    env_file: .env\n    extends:\n      file: base.yml\n      service: s\n"
	src := &fakeSource{files: map[string][]byte{url: []byte(text), "https://raw.githubusercontent.com/o/r/v1.0.0/other.yml": []byte("services: {}")}}
	reg := newFakeRegistry()
	rep, _, err := doImport(context.Background(), importOptions{URL: url, ID: "x", Out: t.TempDir()}, importEnv{Source: src, Registry: reg, Now: func() time.Time { return fakeNow }})
	if err != nil {
		t.Fatal(err)
	}
	if len(src.asked) != 1 || len(reg.calls) != 0 {
		t.Errorf("asked %v, registry %v", src.asked, reg.calls)
	}
	for _, k := range []string{"include", "env_file", "extends"} {
		if !hasNote(rep.Refused, k) {
			t.Errorf("%s was not refused: %+v", k, rep.Refused)
		}
	}
}

// Regulus-Apps#26: other hosts.
func TestSourceAddrOtherHosts(t *testing.T) {
	sha := strings.Repeat("b2", 20)
	for _, g := range []struct{ url, host, owner, repo, ref, kind, path string }{
		{"https://codeberg.org/forgejo/forgejo/raw/tag/v11.0.0/docs/compose.yml", "codeberg.org", "forgejo", "forgejo", "v11.0.0", "tag", "docs/compose.yml"},
		{"https://codeberg.org/o/r/raw/commit/" + sha + "/c.yaml", "codeberg.org", "o", "r", sha, "commit", "c.yaml"},
		{"https://gitlab.com/gitlab-org/project/-/raw/v1.2.3/docker/compose.yml", "gitlab.com", "gitlab-org", "project", "v1.2.3", "tag", "docker/compose.yml"},
		{"https://gitlab.com/group/sub/project/-/raw/" + sha + "/c.yaml", "gitlab.com", "group/sub", "project", sha, "commit", "c.yaml"},
		{"https://raw.githubusercontent.com/o/r/v1.0.0/c.yaml", "github.com", "o", "r", "v1.0.0", "tag", "c.yaml"},
	} {
		a, err := parseSourceAddr(g.url)
		if err != nil || a.Host != g.host || a.Owner != g.owner || a.Repo != g.repo || a.Ref != g.ref || a.Kind != g.kind || a.Path != g.path {
			t.Errorf("%s: %+v, %v", g.url, a, err)
		}
	}
}

const twoBlockPage = "# Install\n\nBasic:\n\n```yaml\nservices:\n  app:\n    image: x/y:1.0.0\n```\n\nWith a database:\n\n~~~yml\nservices:\n  app:\n    image: x/y:1.0.0\n  db:\n    image: x/db:1.0.0\n~~~\n\n```bash\ndocker run x/y\n```\n\n```json\n{\"services\":\n}\n```\n\n```yaml\nnot: compose\n```\n"

func TestComposeBlocks(t *testing.T) {
	bs := composeBlocks([]byte(twoBlockPage))
	if len(bs) != 2 || bs[0].N != 1 || bs[1].N != 2 || bs[0].Start != 6 || bs[0].End != 8 {
		t.Fatalf("blocks = %+v", bs)
	}
	if !strings.Contains(string(bs[1].Body), "db:") || strings.Contains(string(bs[0].Body), "db:") {
		t.Fatalf("bodies = %q / %q", bs[0].Body, bs[1].Body)
	}
	if _, err := pickBlock([]byte(twoBlockPage), 0); err == nil || !strings.Contains(err.Error(), "-block N") || !strings.Contains(err.Error(), "lines 6-8") {
		t.Fatalf("two blocks and no choice: %v", err)
	}
	if b, err := pickBlock([]byte(twoBlockPage), 2); err != nil || b.N != 2 {
		t.Fatalf("block 2: %+v %v", b, err)
	}
	for _, n := range []int{3, -1} {
		if _, err := pickBlock([]byte(twoBlockPage), n); err == nil {
			t.Errorf("-block %d accepted", n)
		}
	}
	one := "```\nservices:\n  a:\n    image: x:1.0.0\n```\n"
	if b, err := pickBlock([]byte(one), 0); err != nil || b.N != 1 {
		t.Fatalf("one block, no language: %+v %v", b, err)
	}
	for name, page := range map[string]string{
		"no block":          "just text\n",
		"an unclosed fence": "```yaml\nservices:\n  a: {}\n",
		"not YAML-labelled": "```python\nservices:\n```\n",
		"indented code":     "        ```yaml\n        services:\n        ```\n",
	} {
		if _, err := pickBlock([]byte(page), 0); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestImportOfAPageNeedsTheBlockNumber(t *testing.T) {
	const u = "https://raw.githubusercontent.com/o/app/v1.0.0/docs/install.md"
	reg := newFakeRegistry()
	reg.repos["docker.io/x/y"] = []string{"1.0.0"}
	reg.repos["docker.io/x/db"] = []string{"1.0.0"}
	env := importEnv{Source: &fakeSource{files: map[string][]byte{u: []byte(twoBlockPage)}}, Registry: reg, Now: func() time.Time { return fakeNow }}
	_, _, err := doImport(context.Background(), importOptions{URL: u, ID: "app", Out: t.TempDir()}, env)
	if err == nil || !strings.Contains(err.Error(), "-block N") {
		t.Fatalf("two blocks: %v", err)
	}
	rep, _, err := doImport(context.Background(), importOptions{URL: u, ID: "app", Out: t.TempDir(), Block: 2}, env)
	if err != nil || len(rep.Images) != 2 || !strings.Contains(rep.Source.Block, "block 2, lines 14-18") {
		t.Fatalf("block 2: %+v %v", rep, err)
	}
	if md := rep.Markdown(); !strings.Contains(md, "The page: tag v1.0.0") || !strings.Contains(md, "The Compose file is block 2") {
		t.Fatalf("report: %s", md)
	}
	// -block is for a page; a file has no blocks.
	const f = "https://raw.githubusercontent.com/o/app/v1.0.0/compose.yaml"
	env.Source = &fakeSource{files: map[string][]byte{f: []byte("services:\n  a:\n    image: x/y:1.0.0\n")}}
	if _, _, err := doImport(context.Background(), importOptions{URL: f, ID: "app", Out: t.TempDir(), Block: 1}, env); err == nil {
		t.Fatal("-block on a file was accepted")
	}
}
