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
	"path"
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
	Host, Owner, Repo, Ref, Kind, Path string // Kind is "tag" or "commit"; Host is where the project lives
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
		a.Host, a.Owner, a.Repo, seg = "github.com", seg[0], seg[1], seg[2:]
	case "github.com":
		if len(seg) < 5 || seg[2] != "raw" {
			return a, errors.New("expected https://github.com/<owner>/<repo>/raw/<tag or commit>/<path>")
		}
		a.Host, a.Owner, a.Repo, seg = "github.com", seg[0], seg[1], seg[3:]
	case "codeberg.org":
		// Forgejo says in the address what the ref is (raw/tag, raw/commit,
		// raw/branch), so nothing is guessed: the strictest of the hosts.
		if len(seg) < 6 || seg[2] != "raw" {
			return a, errors.New("expected https://codeberg.org/<owner>/<repo>/raw/tag/<tag>/<path> or .../raw/commit/<commit>/<path>")
		}
		a.Host, a.Owner, a.Repo = "codeberg.org", seg[0], seg[1]
		switch seg[3] {
		case "tag":
			if !refTagRE.MatchString(seg[4]) {
				return a, fmt.Errorf("%q does not look like a version tag (v1.2.3, 1.2.3)", seg[4])
			}
			a.Kind = "tag"
		case "commit":
			if !commitRE.MatchString(seg[4]) {
				return a, fmt.Errorf("%q is not a whole commit (40 hexadecimal digits)", seg[4])
			}
			a.Kind = "commit"
		default:
			return a, fmt.Errorf("raw/%s is a branch or another ref: use raw/tag/<tag> or raw/commit/<commit>", seg[3])
		}
		a.Ref, a.Path = seg[4], strings.Join(seg[5:], "/")
		return checkPath(a, seg[5:])
	case "gitlab.com":
		// <group>/<subgroup>/<repo>/-/raw/<ref>/<path>: the "-" separates the
		// project from the view. The ref is told from a branch as on GitHub.
		dash := -1
		for i, p := range seg {
			if p == "-" {
				dash = i
				break
			}
		}
		if dash < 2 || len(seg) < dash+4 || seg[dash+1] != "raw" {
			return a, errors.New("expected https://gitlab.com/<group>/<repo>/-/raw/<tag or commit>/<path>")
		}
		a.Host, a.Owner, a.Repo = "gitlab.com", strings.Join(seg[:dash-1], "/"), seg[dash-1]
		seg = seg[dash+2:]
	default:
		return a, fmt.Errorf("%s is not understood: the importer reads github.com, codeberg.org and gitlab.com, where it can tell a tag from a branch; use raw.githubusercontent.com/<owner>/<repo>/<tag or commit>/<path>", u.Host)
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
	if _, err := checkPath(a, seg); err != nil {
		return a, err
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

// checkPath refuses a path that is not clean.
func checkPath(a sourceAddr, seg []string) (sourceAddr, error) {
	for _, p := range seg {
		if p == ".." || p == "." || p == "" {
			return a, errors.New("the path of the address is not clean")
		}
	}
	return a, nil
}

// ---- a page that holds a Compose file ----

// isMarkdown says the address is a documentation page, not a Compose file.
func isMarkdown(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".md", ".markdown", ".mdx":
		return true
	}
	return false
}

// pageBlock is one fenced block of a page that looks like a Compose file.
type pageBlock struct {
	N          int    // 1-based, among the Compose blocks of the page
	Start, End int    // first and last line of the block's content
	Lang       string // the fence's info string
	Body       []byte
}

// composeBlocks finds the fenced blocks of a Markdown page whose content is
// YAML with a top-level services: key. Only ``` and ~~~ fences are read, and
// only blocks with no language or yaml, yml or compose: a block is a candidate,
// never run. Real pages hold several (a basic one and a variant), so a page is
// imported only with the number of the block, or when exactly one fits.
func composeBlocks(page []byte) []pageBlock {
	var out []pageBlock
	lines := strings.Split(string(page), "\n")
	for i := 0; i < len(lines); i++ {
		t := strings.TrimLeft(lines[i], " ")
		if len(lines[i])-len(t) > 3 {
			continue
		}
		var fence string
		switch {
		case strings.HasPrefix(t, "```"):
			fence = strings.Repeat("`", len(t)-len(strings.TrimLeft(t, "`")))
		case strings.HasPrefix(t, "~~~"):
			fence = strings.Repeat("~", len(t)-len(strings.TrimLeft(t, "~")))
		default:
			continue
		}
		lang := strings.ToLower(strings.TrimSpace(strings.TrimLeft(t, fence[:1])))
		if f := strings.Fields(lang); len(f) > 0 {
			lang = f[0]
		}
		end := -1
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(strings.TrimSpace(lines[j]), fence) && strings.Trim(strings.TrimSpace(lines[j]), fence[:1]) == "" {
				end = j
				break
			}
		}
		if end < 0 {
			break // an unclosed fence: the rest of the page is not read
		}
		body := strings.Join(lines[i+1:end], "\n")
		start, stop := i+2, end // 1-based lines of the content
		i = end
		switch lang {
		case "", "yaml", "yml", "compose", "docker-compose":
		default:
			continue
		}
		if !regexp.MustCompile(`(?m)^services:\s*$`).MatchString(body) {
			continue
		}
		out = append(out, pageBlock{N: len(out) + 1, Start: start, End: stop, Lang: lang, Body: []byte(body + "\n")})
	}
	return out
}

// pickBlock chooses the block to import. n is 0 when the person gave none.
func pickBlock(page []byte, n int) (pageBlock, error) {
	blocks := composeBlocks(page)
	switch {
	case len(blocks) == 0:
		return pageBlock{}, errors.New("the page has no fenced block with a Compose file (a block with a top-level services: key); put the file at a tag in a repository and give that address")
	case n == 0 && len(blocks) == 1:
		return blocks[0], nil
	case n == 0:
		var list []string
		for _, b := range blocks {
			list = append(list, fmt.Sprintf("block %d (lines %d-%d)", b.N, b.Start, b.End))
		}
		return pageBlock{}, fmt.Errorf("the page has %d Compose blocks: %s; choose one with -block N", len(blocks), strings.Join(list, ", "))
	case n < 0 || n > len(blocks):
		return pageBlock{}, fmt.Errorf("-block %d: the page has %d Compose blocks", n, len(blocks))
	}
	return blocks[n-1], nil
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
