package main

// The fakes of the import tests: a registry and a source that need no network.
// The digests the fake registry gives are NOT real: each is the SHA-256 of the
// text "fake-registry:<repo>:<tag>", so a test can predict it and nobody can
// mistake it for the digest of a real image.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func fakeDigest(repo, tag string) string {
	h := sha256.Sum256([]byte("fake-registry:" + repo + ":" + tag))
	return "sha256:" + hex.EncodeToString(h[:])
}

type fakeRegistry struct {
	mu    sync.Mutex
	repos map[string][]string // "<registry>/<repo>" → tags
	calls []string
}

func newFakeRegistry() *fakeRegistry {
	return &fakeRegistry{repos: map[string][]string{
		"docker.io/binwiederhier/ntfy":        {"latest", "v2.38", "v2.38.2", "v2.38.3", "v2.37.0", "v2.38.3-amd64"},
		"docker.io/gitea/gitea":               {"1", "1.22", "1.22.5", "1.22.6", "1.22.6-rootless", "1.23.0-rc1", "latest"},
		"docker.io/library/postgres":          {"14", "14-alpine", "14.18", "14.19", "14.19-alpine", "15.13", "17.5", "latest"},
		"ghcr.io/dani-garcia/vaultwarden":     {"latest", "1.33.2", "1.34.2", "1.34.3", "1.34.3-alpine", "testing"},
		"docker.io/library/mysql":             {"8", "8.4.5", "9.3.0"},
		"docker.io/binwiederhier/ntfy-nosemv": {"latest", "stable"},
	}}
}

func (f *fakeRegistry) key(img ImageRef) string { return img.Registry + "/" + img.Repo }

func (f *fakeRegistry) Tags(_ context.Context, img ImageRef) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "tags "+f.key(img))
	t, ok := f.repos[f.key(img)]
	if !ok {
		return nil, fmt.Errorf("fake registry: no repository %s", f.key(img))
	}
	return t, nil
}

func (f *fakeRegistry) Resolve(_ context.Context, img ImageRef, ref string) (Resolved, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "resolve "+f.key(img)+" "+ref)
	tags, ok := f.repos[f.key(img)]
	if !ok {
		return Resolved{}, fmt.Errorf("fake registry: no repository %s", f.key(img))
	}
	for _, t := range tags {
		if t == ref || fakeDigest(img.Repo, t) == ref {
			return Resolved{Digest: fakeDigest(img.Repo, t), MediaType: "application/vnd.oci.image.index.v1+json", Platforms: []string{"linux/amd64", "linux/arm64"}}, nil
		}
	}
	return Resolved{}, fmt.Errorf("fake registry: %s has no %s", f.key(img), ref)
}

type fakeSource struct {
	files map[string][]byte
	asked []string
}

func (s *fakeSource) Fetch(_ context.Context, rawURL string) ([]byte, error) {
	s.asked = append(s.asked, rawURL)
	b, ok := s.files[rawURL]
	if !ok {
		return nil, fmt.Errorf("fake source: no file at %s", rawURL)
	}
	return b, nil
}

var fakeNow = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

// pageOf wraps a block in a Markdown page.
func pageOf(block []byte) []byte {
	return []byte("# A page of the project's documentation\n\nSome text before.\n\n```yaml\n" + string(block) + "```\n\nMore text.\n\n```bash\ndocker compose up -d\n```\n")
}

func testEnv(t *testing.T, url, file string) (importEnv, *fakeRegistry, *fakeSource) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if isMarkdown(url) {
		// The fixture is the fenced block of a real page (Regulus-Apps#26): the
		// importer is handed a page that holds it, as the address says.
		data = pageOf(data)
	}
	reg, src := newFakeRegistry(), &fakeSource{files: map[string][]byte{url: data}}
	return importEnv{Source: src, Registry: reg, Now: func() time.Time { return fakeNow }}, reg, src
}

// testMapper is a mapper over the fake registry, for the tests of single rows.
func testMapper() (*mapper, *Report) {
	rep := &Report{Images: []ImageEntry{}, Mapped: []Note{}, Dropped: []Note{}, Refused: []Note{}, Questions: []Question{}}
	m := newMapper(rep, newFakeRegistry(), func() time.Time { return fakeNow })
	return m, rep
}

func mustParse(t *testing.T, text string) *omap {
	t.Helper()
	om, err := parseCompose([]byte(strings.TrimLeft(text, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	return om
}
