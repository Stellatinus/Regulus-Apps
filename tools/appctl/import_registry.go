package main

// The registry reader of `appctl import`: what the registry says about an
// image, and nothing else. It is an interface so that the tests of the mapping
// use a fake and `make test` needs no network; the real reader below speaks the
// registry HTTP API (v2) anonymously.
//
// Registries: Docker Hub, ghcr.io, lscr.io and quay.io. Any other registry is a
// refusal and not a guess (docs/app-import.md). lscr.io is a front for
// ghcr.io/linuxserver, so it is read at ghcr.io with the same repository path;
// the draft keeps the name the upstream file used.
//
// Not checked here: that the image is the one the project built (no signature
// or provenance is verified), that the digest still exists tomorrow, that the
// image runs.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ImageRef is an image reference split into its parts.
type ImageRef struct {
	Registry string // the host as the file wrote it: "docker.io" for Docker Hub when it wrote none
	Repo     string // "library/postgres", "binwiederhier/ntfy", "dani-garcia/vaultwarden"
	Tag      string // "" when the file had none
	Digest   string // "sha256:…" when the file had one
	// Name is the reference as the draft writes it, without tag and digest.
	Name string
}

// Resolved is what a registry answered for one manifest.
type Resolved struct {
	// Digest is the digest of the manifest the tag points to: the index
	// (manifest list) when there is one, so that every machine pulls its own
	// architecture.
	Digest    string
	MediaType string
	// Platforms lists the entries of an index (linux/amd64, linux/arm64/v8); it
	// is empty for an image with a single manifest.
	Platforms []string
}

// Registry reads tags and manifests. The fake of the tests and the real client
// both implement it.
type Registry interface {
	Tags(ctx context.Context, img ImageRef) ([]string, error)
	Resolve(ctx context.Context, img ImageRef, reference string) (Resolved, error)
}

// parseImageRef splits "ghcr.io/o/r:1.2@sha256:…" the way Docker does.
func parseImageRef(s string) (ImageRef, error) {
	if s == "" || strings.ContainsAny(s, " \t") {
		return ImageRef{}, fmt.Errorf("%q is not an image reference", s)
	}
	var r ImageRef
	rest := s
	if i := strings.Index(rest, "@"); i >= 0 {
		r.Digest = rest[i+1:]
		rest = rest[:i]
		if !strings.HasPrefix(r.Digest, "sha256:") || len(r.Digest) != 71 {
			return r, fmt.Errorf("the digest of %q is not sha256:<64 hex digits>", s)
		}
	}
	// A tag is after the last colon that comes after the last slash.
	if i := strings.LastIndex(rest, ":"); i > strings.LastIndex(rest, "/") {
		r.Tag = rest[i+1:]
		rest = rest[:i]
	}
	r.Name = rest
	parts := strings.Split(rest, "/")
	first := parts[0]
	if len(parts) > 1 && (strings.ContainsAny(first, ".:") || first == "localhost") {
		r.Registry, r.Repo = first, strings.Join(parts[1:], "/")
	} else {
		r.Registry, r.Repo = "docker.io", rest
	}
	switch r.Registry {
	case "docker.io", "index.docker.io", "registry-1.docker.io":
		r.Registry = "docker.io"
		if !strings.Contains(r.Repo, "/") {
			r.Repo = "library/" + r.Repo
		}
	}
	if r.Repo == "" || strings.HasPrefix(r.Repo, "/") || strings.Contains(r.Repo, "//") {
		return r, fmt.Errorf("%q is not an image reference", s)
	}
	return r, nil
}

// registryEndpoints maps a registry named in a Compose file to where its API is.
var registryEndpoints = map[string]string{
	"docker.io": "https://registry-1.docker.io",
	"ghcr.io":   "https://ghcr.io",
	"lscr.io":   "https://ghcr.io",
	"quay.io":   "https://quay.io",
}

// supportedRegistry reports whether the importer reads this registry.
func supportedRegistry(host string) bool { _, ok := registryEndpoints[host]; return ok }

const manifestAccept = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"

// httpRegistry is the real reader.
type httpRegistry struct {
	client *http.Client
	// endpoints replaces registryEndpoints (a test points it at a local server).
	endpoints map[string]string
}

func newHTTPRegistry(c *http.Client) *httpRegistry {
	if c == nil {
		c = &http.Client{Timeout: 30 * time.Second}
	}
	return &httpRegistry{client: c}
}

func (h *httpRegistry) base(img ImageRef) (string, error) {
	eps := registryEndpoints
	if h.endpoints != nil {
		eps = h.endpoints
	}
	b, ok := eps[img.Registry]
	if !ok {
		return "", fmt.Errorf("the registry %s is not one the importer reads (Docker Hub, ghcr.io, lscr.io, quay.io)", img.Registry)
	}
	return b, nil
}

var challengeRE = regexp.MustCompile(`(\w+)="([^"]*)"`)

// get does one GET with the anonymous token flow: a 401 with a Bearer
// challenge names a token service; the token is asked for with no credentials
// and the request is repeated once.
func (h *httpRegistry) get(ctx context.Context, rawURL, accept string) (*http.Response, error) {
	do := func(token string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		req.Header.Set("User-Agent", "appctl-import")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		return h.client.Do(req)
	}
	resp, err := do("")
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	challenge := resp.Header.Get("WWW-Authenticate")
	resp.Body.Close()
	if !strings.HasPrefix(strings.ToLower(challenge), "bearer ") {
		return nil, errors.New("the registry asks for credentials (it is not anonymous)")
	}
	params := map[string]string{}
	for _, m := range challengeRE.FindAllStringSubmatch(challenge, -1) {
		params[strings.ToLower(m[1])] = m[2]
	}
	realm, err := url.Parse(params["realm"])
	if err != nil || realm.Scheme != "https" || realm.Host == "" {
		return nil, errors.New("the registry named no https token service")
	}
	q := realm.Query()
	if s := params["service"]; s != "" {
		q.Set("service", s)
	}
	if s := params["scope"]; s != "" {
		q.Set("scope", s)
	}
	realm.RawQuery = q.Encode()
	treq, err := http.NewRequestWithContext(ctx, http.MethodGet, realm.String(), nil)
	if err != nil {
		return nil, err
	}
	treq.Header.Set("User-Agent", "appctl-import")
	tresp, err := h.client.Do(treq)
	if err != nil {
		return nil, err
	}
	defer tresp.Body.Close()
	if tresp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the token service answered %s", tresp.Status)
	}
	var tok struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(tresp.Body, 1<<20)).Decode(&tok); err != nil {
		return nil, fmt.Errorf("the token service gave no token: %v", err)
	}
	if tok.Token == "" {
		tok.Token = tok.AccessToken
	}
	if tok.Token == "" {
		return nil, errors.New("the token service gave no token")
	}
	return do(tok.Token)
}

// Tags lists the tags of a repository, following Link headers for at most 20
// pages of 1000.
func (h *httpRegistry) Tags(ctx context.Context, img ImageRef) ([]string, error) {
	base, err := h.base(img)
	if err != nil {
		return nil, err
	}
	next := fmt.Sprintf("%s/v2/%s/tags/list?n=1000", base, img.Repo)
	var all []string
	for page := 0; next != "" && page < 20; page++ {
		resp, err := h.get(ctx, next, "application/json")
		if err != nil {
			return nil, err
		}
		var body struct {
			Tags []string `json:"tags"`
		}
		err = func() error {
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("%s: listing the tags of %s answered %s", img.Registry, img.Repo, resp.Status)
			}
			return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&body)
		}()
		if err != nil {
			return nil, err
		}
		all = append(all, body.Tags...)
		next = ""
		if l := resp.Header.Get("Link"); l != "" {
			if i := strings.Index(l, ">"); strings.HasPrefix(l, "<") && i > 0 && strings.Contains(l, `rel="next"`) {
				u, err := url.Parse(l[1:i])
				if err == nil {
					next = resolveAgainst(base, u)
				}
			}
		}
	}
	sort.Strings(all)
	return all, nil
}

// resolveAgainst makes a Link target absolute against the registry, and keeps it
// on the registry's own host.
func resolveAgainst(base string, u *url.URL) string {
	b, err := url.Parse(base)
	if err != nil {
		return ""
	}
	r := b.ResolveReference(u)
	if r.Host != b.Host {
		return ""
	}
	return r.String()
}

// Resolve reads the manifest of a tag or a digest. The digest is taken from
// Docker-Content-Digest and checked against the SHA-256 of the body.
func (h *httpRegistry) Resolve(ctx context.Context, img ImageRef, reference string) (Resolved, error) {
	base, err := h.base(img)
	if err != nil {
		return Resolved{}, err
	}
	resp, err := h.get(ctx, fmt.Sprintf("%s/v2/%s/manifests/%s", base, img.Repo, reference), manifestAccept)
	if err != nil {
		return Resolved{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Resolved{}, fmt.Errorf("%s: %s:%s answered %s", img.Registry, img.Repo, reference, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return Resolved{}, err
	}
	sum := sha256.Sum256(body)
	computed := "sha256:" + hex.EncodeToString(sum[:])
	digest := resp.Header.Get("Docker-Content-Digest")
	if digest == "" {
		digest = computed
	}
	if digest != computed {
		return Resolved{}, fmt.Errorf("%s: Docker-Content-Digest %s is not the SHA-256 of the manifest (%s)", img.Registry, digest, computed)
	}
	var m struct {
		MediaType string `json:"mediaType"`
		Manifests []struct {
			Platform struct {
				OS, Architecture, Variant string
			} `json:"platform"`
		} `json:"manifests"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return Resolved{}, fmt.Errorf("%s: the manifest is not JSON: %v", img.Registry, err)
	}
	res := Resolved{Digest: digest, MediaType: m.MediaType}
	if res.MediaType == "" {
		res.MediaType = resp.Header.Get("Content-Type")
	}
	for _, e := range m.Manifests {
		p := e.Platform
		if p.OS == "" || p.OS == "unknown" { // attestations are listed as unknown/unknown
			continue
		}
		s := p.OS + "/" + p.Architecture
		if p.Variant != "" {
			s += "/" + p.Variant
		}
		res.Platforms = append(res.Platforms, s)
	}
	return res, nil
}
