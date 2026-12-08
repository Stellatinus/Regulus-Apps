package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestParseImageRef(t *testing.T) {
	d := "sha256:" + strings.Repeat("b", 64)
	for in, want := range map[string]ImageRef{
		"binwiederhier/ntfy":              {Registry: "docker.io", Repo: "binwiederhier/ntfy", Name: "binwiederhier/ntfy"},
		"postgres:14":                     {Registry: "docker.io", Repo: "library/postgres", Tag: "14", Name: "postgres"},
		"docker.io/library/postgres:14":   {Registry: "docker.io", Repo: "library/postgres", Tag: "14", Name: "docker.io/library/postgres"},
		"ghcr.io/dani-garcia/vaultwarden": {Registry: "ghcr.io", Repo: "dani-garcia/vaultwarden", Name: "ghcr.io/dani-garcia/vaultwarden"},
		"lscr.io/linuxserver/plex:1.41.0": {Registry: "lscr.io", Repo: "linuxserver/plex", Tag: "1.41.0", Name: "lscr.io/linuxserver/plex"},
		"quay.io/a/b:v1@" + d:             {Registry: "quay.io", Repo: "a/b", Tag: "v1", Digest: d, Name: "quay.io/a/b"},
		"localhost:5000/x":                {Registry: "localhost:5000", Repo: "x", Name: "localhost:5000/x"},
		"registry.example.org:443/x/y:1":  {Registry: "registry.example.org:443", Repo: "x/y", Tag: "1", Name: "registry.example.org:443/x/y"},
	} {
		got, err := parseImageRef(in)
		if err != nil || got != want {
			t.Errorf("%s: %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "a b", "x@sha256:short", "x@md5:" + strings.Repeat("a", 32)} {
		if _, err := parseImageRef(in); err == nil {
			t.Errorf("%q must be refused", in)
		}
	}
	for _, h := range []string{"docker.io", "ghcr.io", "lscr.io", "quay.io"} {
		if !supportedRegistry(h) {
			t.Errorf("%s must be supported", h)
		}
	}
	if supportedRegistry("gcr.io") || supportedRegistry("registry.example.org") {
		t.Error("another registry must not be supported")
	}
	if registryEndpoints["lscr.io"] != registryEndpoints["ghcr.io"] {
		t.Error("lscr.io is read at ghcr.io")
	}
}

func TestChooseTag(t *testing.T) {
	tags := []string{"latest", "1", "1.2", "1.2.3", "1.2.4", "1.10.0", "1.10.0-rc1", "2.0.0-beta.1", "1.9.0-alpine", "1.10.0-alpine", "v3.0.0", "3.0.1", "stable"}
	for _, c := range []struct {
		file, want string
		ask        bool
	}{
		{"", "3.0.1", true},
		{"latest", "3.0.1", true},
		{"stable", "3.0.1", true},
		{"1", "1.10.0", true},
		{"1.2", "1.2.4", true},
		{"1-alpine", "1.10.0-alpine", true},
		{"1.2.3", "1.2.3", false},
		{"1.2.3-alpine", "1.2.3-alpine", false},
		{"v3", "v3.0.0", true}, // the v is part of the family: v3 stays among the v tags
		{"9", "9", true},
	} {
		got, ask := chooseTag(c.file, tags)
		if got != c.want || ask != c.ask {
			t.Errorf("chooseTag(%q) = %q, %v; want %q, %v", c.file, got, ask, c.want, c.ask)
		}
	}
	if got, _ := chooseTag("", []string{"v1.2.3", "1.2.3"}); got != "1.2.3" {
		t.Errorf("the same version with and without v: %q", got)
	}
}

// registryServer is a registry that wants a token, like Docker Hub and ghcr.io.
func registryServer(t *testing.T, tokenCalls *int32) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(tokenCalls, 1)
		if r.Header.Get("Authorization") != "" {
			t.Error("the token request carried credentials")
		}
		if r.URL.Query().Get("service") != "fake.registry" || !strings.HasPrefix(r.URL.Query().Get("scope"), "repository:") {
			t.Errorf("token query = %s", r.URL.RawQuery)
		}
		fmt.Fprint(w, `{"token":"anon-token"}`)
	})
	auth := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") == "Bearer anon-token" {
			return true
		}
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer realm="%s/token",service="fake.registry",scope="repository:x/y:pull"`, srv.URL))
		w.WriteHeader(http.StatusUnauthorized)
		return false
	}
	mux.HandleFunc("/v2/x/y/tags/list", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		if r.URL.Query().Get("last") == "" {
			w.Header().Set("Link", `</v2/x/y/tags/list?n=1000&last=1.0.0>; rel="next"`)
			fmt.Fprint(w, `{"name":"x/y","tags":["1.0.0","latest"]}`)
			return
		}
		fmt.Fprint(w, `{"name":"x/y","tags":["1.1.0"]}`)
	})
	index := `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[` +
		`{"platform":{"os":"linux","architecture":"amd64"}},{"platform":{"os":"linux","architecture":"arm64","variant":"v8"}},` +
		`{"platform":{"os":"unknown","architecture":"unknown"}}]}`
	single := `{"schemaVersion":2,"mediaType":"application/vnd.docker.distribution.manifest.v2+json","config":{}}`
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return "sha256:" + hex.EncodeToString(h[:]) }
	mux.HandleFunc("/v2/x/y/manifests/", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		acc := r.Header.Get("Accept")
		for _, want := range []string{"application/vnd.oci.image.index.v1+json", "application/vnd.docker.distribution.manifest.list.v2+json", "application/vnd.oci.image.manifest.v1+json", "application/vnd.docker.distribution.manifest.v2+json"} {
			if !strings.Contains(acc, want) {
				t.Errorf("Accept lacks %s: %s", want, acc)
			}
		}
		ref := strings.TrimPrefix(r.URL.Path, "/v2/x/y/manifests/")
		switch ref {
		case "1.0.0", sum(index):
			w.Header().Set("Docker-Content-Digest", sum(index))
			fmt.Fprint(w, index)
		case "single":
			w.Header().Set("Docker-Content-Digest", sum(single))
			fmt.Fprint(w, single)
		case "nodigest":
			fmt.Fprint(w, single) // no Docker-Content-Digest: the digest is computed
		case "lying":
			w.Header().Set("Docker-Content-Digest", "sha256:"+strings.Repeat("0", 64))
			fmt.Fprint(w, single)
		default:
			http.NotFound(w, r)
		}
	})
	srv = httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestHTTPRegistry(t *testing.T) {
	var tokens int32
	srv := registryServer(t, &tokens)
	r := newHTTPRegistry(srv.Client())
	r.endpoints = map[string]string{"docker.io": srv.URL, "ghcr.io": srv.URL}
	img := ImageRef{Registry: "docker.io", Repo: "x/y"}
	ctx := context.Background()
	index := `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[` +
		`{"platform":{"os":"linux","architecture":"amd64"}},{"platform":{"os":"linux","architecture":"arm64","variant":"v8"}},` +
		`{"platform":{"os":"unknown","architecture":"unknown"}}]}`
	h := sha256.Sum256([]byte(index))
	indexDigest := "sha256:" + hex.EncodeToString(h[:])

	tags, err := r.Tags(ctx, img)
	if err != nil || strings.Join(tags, " ") != "1.0.0 1.1.0 latest" {
		t.Fatalf("tags = %v, %v (two pages, followed by their Link)", tags, err)
	}
	if tokens == 0 {
		t.Error("the anonymous token flow was not used")
	}
	res, err := r.Resolve(ctx, img, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if res.Digest != indexDigest || res.MediaType != "application/vnd.oci.image.index.v1+json" || strings.Join(res.Platforms, " ") != "linux/amd64 linux/arm64/v8" {
		t.Errorf("res = %+v (the digest is the index's, and the attestation entry is not a platform)", res)
	}
	if res2, err := r.Resolve(ctx, img, indexDigest); err != nil || res2.Digest != indexDigest {
		t.Errorf("by digest: %+v, %v", res2, err)
	}
	if res, err := r.Resolve(ctx, img, "single"); err != nil || len(res.Platforms) != 0 || res.MediaType != "application/vnd.docker.distribution.manifest.v2+json" {
		t.Errorf("a single manifest: %+v, %v", res, err)
	}
	if res, err := r.Resolve(ctx, img, "nodigest"); err != nil || !strings.HasPrefix(res.Digest, "sha256:") {
		t.Errorf("no Docker-Content-Digest: %+v, %v", res, err)
	}
	if _, err := r.Resolve(ctx, img, "lying"); err == nil || !strings.Contains(err.Error(), "is not the SHA-256") {
		t.Errorf("a digest that is not the body's must be refused: %v", err)
	}
	if _, err := r.Resolve(ctx, img, "missing"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("missing: %v", err)
	}
	if _, err := r.Tags(ctx, ImageRef{Registry: "gcr.io", Repo: "x/y"}); err == nil || !strings.Contains(err.Error(), "not one the importer reads") {
		t.Errorf("another registry: %v", err)
	}
	// the context's deadline is honoured
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.Resolve(cctx, img, "1.0.0"); err == nil {
		t.Error("a cancelled context must stop the request")
	}
}

func TestHTTPRegistryRefusesWhatIsNotAnonymous(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="registry"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	r := newHTTPRegistry(srv.Client())
	r.endpoints = map[string]string{"docker.io": srv.URL}
	if _, err := r.Tags(context.Background(), ImageRef{Registry: "docker.io", Repo: "x/y"}); err == nil || !strings.Contains(err.Error(), "credentials") {
		t.Errorf("err = %v", err)
	}
	srv2 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="http://insecure.example/token",service="s"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv2.Close()
	r2 := newHTTPRegistry(srv2.Client())
	r2.endpoints = map[string]string{"docker.io": srv2.URL}
	if _, err := r2.Tags(context.Background(), ImageRef{Registry: "docker.io", Repo: "x/y"}); err == nil || !strings.Contains(err.Error(), "https token service") {
		t.Errorf("a token service that is not https: %v", err)
	}
}

// TestRegistryLive reads Docker Hub and ghcr.io for real, read-only and
// anonymously. It is skipped unless REGISTRY_LIVE=1, so `make test` needs no
// network; the maintainer's checks of #81 run it by hand.
func TestRegistryLive(t *testing.T) {
	if os.Getenv("REGISTRY_LIVE") != "1" {
		t.Skip("REGISTRY_LIVE is not set: the real registry client was NOT run against a live registry")
	}
	r := newHTTPRegistry(nil)
	ctx := context.Background()
	for _, c := range []struct{ image, tag string }{
		{"binwiederhier/ntfy", "v2.38.3"},
		{"ghcr.io/dani-garcia/vaultwarden", "1.34.3"},
	} {
		img, err := parseImageRef(c.image)
		if err != nil {
			t.Fatal(err)
		}
		tags, err := r.Tags(ctx, img)
		if err != nil || len(tags) == 0 {
			t.Fatalf("%s tags: %d, %v", c.image, len(tags), err)
		}
		res, err := r.Resolve(ctx, img, c.tag)
		if err != nil {
			t.Fatalf("%s: %v", c.image, err)
		}
		t.Logf("%s:%s -> %s %s %v", c.image, c.tag, res.Digest, res.MediaType, res.Platforms)
		if !strings.HasPrefix(res.Digest, "sha256:") || len(res.Platforms) == 0 {
			t.Errorf("%s: %+v", c.image, res)
		}
	}
}
