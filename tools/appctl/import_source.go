package main

// The first half of `appctl import`: where the Compose file comes from and how
// it is read. Nothing here runs the file, and nothing of it is fetched except
// the one address the person gave (docs/app-import.md, "What goes in").
//
// Which address is accepted. The design wants "a tag or a commit, never a
// branch name". An address does not say which of the three its ref is, and
// asking the host (the GitHub API) needs a token and is refused for many
// callers, so the importer decides from the address alone, and the rule is
// narrow on purpose:
//
//   - only raw.githubusercontent.com/<owner>/<repo>/<ref>/<path> and
//     github.com/<owner>/<repo>/raw/<ref>/<path> are understood (both may also
//     spell the ref refs/tags/<tag>); any other host is refused, because the
//     importer could not tell a branch from a tag there;
//   - a ref of 40 (or 64) hexadecimal digits is a commit;
//   - a ref that starts with a digit, or with "v" and a digit, and contains
//     only letters, digits and . _ + - is taken as a tag (v2.38.3, 1.34.3,
//     2024.12.0-rc1);
//   - refs/heads/..., main, master, latest, develop and every other name is a
//     branch name and is refused; an abbreviated commit (7 to 39 hexadecimal
//     digits) is refused too, because it cannot be told from a branch.
//
// So a branch named like a version (1.x, 2.0-dev) is accepted as a tag and a
// tag named like a word (stable) is refused. That is the price of not asking
// the host; the person who reviews the draft sees the ref in the first line
// of the draft and in the report.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// maxComposeBytes is the size limit of the file: the one of a manifest.
const maxComposeBytes = maxManifest

// maxExpandedNodes bounds the file after anchors and aliases are expanded, so
// a small file cannot grow into a large one (the "billion laughs" file).
const maxExpandedNodes = 20000

// Source fetches the bytes behind an address. The real one is httpSource; the
// tests use a fake, so `make test` needs no network.
type Source interface {
	Fetch(ctx context.Context, rawURL string) ([]byte, error)
}

// httpSource reads one https address: no other scheme, at most 256 KiB, and a
// redirect only inside the same host.
type httpSource struct{ client *http.Client }

func newHTTPSource(c *http.Client) *httpSource {
	if c == nil {
		c = &http.Client{Timeout: 30 * time.Second}
	}
	cc := *c
	cc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "https" || req.URL.Host != via[0].URL.Host {
			return fmt.Errorf("the address redirects to %s: a redirect to another host is refused", req.URL.Host)
		}
		return nil
	}
	return &httpSource{client: &cc}
}

func (s *httpSource) Fetch(ctx context.Context, rawURL string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return nil, fmt.Errorf("%q is not an https address", rawURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "appctl-import")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", u.Host, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxComposeBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxComposeBytes {
		return nil, fmt.Errorf("the file is larger than %d KiB", maxComposeBytes>>10)
	}
	return data, nil
}

// sourceAddr is what an address says about where the file is.
type sourceAddr struct {
	Owner, Repo, Ref, Kind, Path string // Kind is "tag" or "commit"
}

var (
	commitRE = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	shortRE  = regexp.MustCompile(`^[0-9a-f]{7,39}$`)
	refTagRE = regexp.MustCompile(`^v?[0-9][0-9A-Za-z._+-]*$`)
)

// parseSourceAddr applies the rule written at the top of this file.
func parseSourceAddr(raw string) (sourceAddr, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return sourceAddr{}, fmt.Errorf("%q is not an https address", raw)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return sourceAddr{}, errors.New("the address must not have a query or a fragment")
	}
	seg := strings.Split(strings.Trim(u.Path, "/"), "/")
	var a sourceAddr
	switch u.Host {
	case "raw.githubusercontent.com":
		if len(seg) < 4 {
			return a, errors.New("expected https://raw.githubusercontent.com/<owner>/<repo>/<tag or commit>/<path>")
		}
		a.Owner, a.Repo, seg = seg[0], seg[1], seg[2:]
	case "github.com":
		if len(seg) < 5 || seg[2] != "raw" {
			return a, errors.New("expected https://github.com/<owner>/<repo>/raw/<tag or commit>/<path>")
		}
		a.Owner, a.Repo, seg = seg[0], seg[1], seg[3:]
	default:
		return a, fmt.Errorf("%s is not understood: the importer cannot tell a tag from a branch there; use raw.githubusercontent.com/<owner>/<repo>/<tag or commit>/<path>", u.Host)
	}
	if seg[0] == "refs" {
		if len(seg) < 4 || seg[1] != "tags" {
			return a, fmt.Errorf("%q is a branch or another ref: use a tag or a commit", strings.Join(seg[:min(len(seg), 3)], "/"))
		}
		seg = seg[2:]
	}
	if len(seg) < 2 {
		return a, errors.New("the address names no file")
	}
	a.Ref, a.Path = seg[0], strings.Join(seg[1:], "/")
	for _, p := range seg {
		if p == ".." || p == "." || p == "" {
			return a, errors.New("the path of the address is not clean")
		}
	}
	switch {
	case commitRE.MatchString(a.Ref):
		a.Kind = "commit"
	case shortRE.MatchString(a.Ref):
		return a, fmt.Errorf("%q looks like an abbreviated commit: use the whole 40-character commit or a tag", a.Ref)
	case refTagRE.MatchString(a.Ref):
		a.Kind = "tag"
	default:
		return a, fmt.Errorf("%q looks like a branch name: use a tag (v1.2.3) or a commit (40 hexadecimal digits)", a.Ref)
	}
	return a, nil
}

// omap is a YAML mapping that keeps the order of its keys: the draft follows
// the order of the upstream file.
type omap struct {
	keys []string
	m    map[string]any
}

func newOmap() *omap { return &omap{m: map[string]any{}} }

func (o *omap) get(k string) (any, bool) { v, ok := o.m[k]; return v, ok }

func (o *omap) set(k string, v any) {
	if _, ok := o.m[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.m[k] = v
}

func (o *omap) has(k string) bool { _, ok := o.m[k]; return ok }

// parseCompose reads one YAML document into ordered maps, lists and scalars,
// expanding anchors, aliases and merge keys within maxExpandedNodes. A second
// document, a duplicate key and a document that is not a mapping are errors.
func parseCompose(data []byte) (*omap, error) {
	if len(data) > maxComposeBytes {
		return nil, fmt.Errorf("the file is larger than %d KiB", maxComposeBytes>>10)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var root yaml.Node
	if err := dec.Decode(&root); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("the file is empty")
		}
		return nil, fmt.Errorf("the file is not valid YAML: %v", firstLineOf(err.Error()))
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("the file must hold one YAML document")
	}
	budget := maxExpandedNodes
	v, err := expandNode(&root, &budget, 0)
	if err != nil {
		return nil, err
	}
	om, ok := v.(*omap)
	if !ok {
		return nil, errors.New("the file is not a mapping")
	}
	return om, nil
}

func firstLineOf(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

func expandNode(n *yaml.Node, budget *int, depth int) (any, error) {
	if *budget--; *budget < 0 {
		return nil, fmt.Errorf("the file is larger than %d nodes once anchors and aliases are expanded", maxExpandedNodes)
	}
	if depth > 64 {
		return nil, errors.New("the file is nested too deeply")
	}
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) != 1 {
			return nil, errors.New("the file is empty")
		}
		return expandNode(n.Content[0], budget, depth+1)
	case yaml.AliasNode:
		return expandNode(n.Alias, budget, depth+1)
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			v, err := expandNode(c, budget, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case yaml.MappingNode:
		out := newOmap()
		var merges []*yaml.Node
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Tag == "!!merge" {
				merges = append(merges, v)
				continue
			}
			kv, err := expandNode(k, budget, depth+1)
			if err != nil {
				return nil, err
			}
			ks, ok := kv.(string)
			if !ok {
				ks = fmt.Sprint(kv)
			}
			if out.has(ks) {
				return nil, fmt.Errorf("the key %q is repeated", ks)
			}
			val, err := expandNode(v, budget, depth+1)
			if err != nil {
				return nil, err
			}
			out.set(ks, val)
		}
		// Merge keys fill in what the mapping does not say itself.
		for _, mv := range merges {
			srcs := []*yaml.Node{mv}
			if mv.Kind == yaml.SequenceNode {
				srcs = mv.Content
			}
			for _, s := range srcs {
				v, err := expandNode(s, budget, depth+1)
				if err != nil {
					return nil, err
				}
				m, ok := v.(*omap)
				if !ok {
					return nil, errors.New("a merge key (<<) must name a mapping")
				}
				for _, k := range m.keys {
					if !out.has(k) {
						out.set(k, m.m[k])
					}
				}
			}
		}
		return out, nil
	case yaml.ScalarNode:
		switch n.ShortTag() {
		case "!!str":
			return n.Value, nil
		case "!!int", "!!float", "!!bool", "!!null":
			var v any
			if err := n.Decode(&v); err != nil {
				return n.Value, nil
			}
			return v, nil
		}
		return n.Value, nil
	}
	return nil, errors.New("the file holds a YAML node the importer does not know")
}

// fileDigest is the SHA-256 of the file, for the report.
func fileDigest(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
