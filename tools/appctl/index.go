package main

// The app index: index.json, built from the app releases of this repository and
// signed by publish-index.yml. Its shape follows the plugin index ("The index"
// in docs/plugins/store.md of Regulus) with what an app has instead of what a
// plugin has: one package for every architecture (a manifest is text, the image
// is pulled by digest) and the store's category. It is a PROPOSAL until Regulus
// has a client that reads it (Stellatinus/Regulus#475): the format number is 1
// and changes with that design.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const indexFormat = 1

type index struct {
	Format   int        `json:"format"`
	Source   string     `json:"source"`
	IssuedAt string     `json:"issued_at"`
	Expires  string     `json:"expires"`
	Apps     []indexApp `json:"apps"`
}

type indexApp struct {
	ID          string `json:"id"`
	Title       text   `json:"title"`
	Description text   `json:"description"`
	Category    string `json:"category"`
	Suggested   bool   `json:"suggested"`
	Upstream    string `json:"upstream"`
	Homepage    string `json:"homepage"`
	// The sheet, from the newest version (docs/app-sheet.md): the store page of
	// the app is drawn from these and nothing else.
	Integrated   bool           `json:"integrated"`
	Sheet        *sheet         `json:"sheet,omitempty"`
	Internet     *internet      `json:"internet,omitempty"`
	Access       *access        `json:"access,omitempty"`
	Requirements *requirements  `json:"requirements,omitempty"`
	Versions     []indexVersion `json:"versions"`
}

type indexVersion struct {
	Version     string   `json:"version"`
	Channel     string   `json:"channel"`
	ReleasedAt  string   `json:"released_at"`
	Regulus     string   `json:"regulus"`
	Images      []string `json:"images"`
	Permissions []string `json:"permissions"`
	Artifact    artifact `json:"artifact"`
	Yanked      bool     `json:"yanked"`
	YankReason  string   `json:"yank_reason,omitempty"`

	// What the author of THIS release says (the manifest of the new version
	// decides, docs/companion-apps.md).
	Instructions []text        `json:"instructions,omitempty"`
	Update       *updatePolicy `json:"update,omitempty"`
	Companions   []companion   `json:"companions,omitempty"`
	// Settings are carried whole: the dialog works with no second download
	// (docs/app-settings.md). Tested is all the index keeps of the test records.
	Settings       *settingsFile `json:"settings,omitempty"`
	Tested         string        `json:"tested"`
	TestedOn       string        `json:"tested_on,omitempty"`
	QuickDeploy    bool          `json:"quick_deploy"`
	RequiredInputs []string      `json:"required_inputs"`
}

type artifact struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// release is what `gh api repos/<repo>/releases` returns, as far as the index
// needs it.
type release struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Published  string  `json:"published_at"`
	Assets     []asset `json:"assets"`
}

type asset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"browser_download_url"`
}

var tagRE = regexp.MustCompile(`^app/([a-z0-9][a-z0-9_-]{1,38})/v(.+)$`)

// assetDir is where the workflow downloaded the small files of a release: the
// tag with its slashes replaced.
func assetDir(root, tag string) string {
	return filepath.Join(root, strings.ReplaceAll(tag, "/", "__"))
}

type buildOptions struct {
	releases []release
	assets   string // directory of downloaded manifests and checksums
	yanked   map[string]string
	repo     string
	now      time.Time
	validFor time.Duration
	// regulus is a `regulus` executable. When set, every manifest that goes into the
	// index is also run through its validator: the index is signed, and an app that
	// Regulus refuses must never reach it (Regulus-Apps#21).
	regulus string
}

func buildIndex(o buildOptions) (index, error) {
	type key struct{ id, ver string }
	byApp := map[string][]indexVersion{}
	info := map[string]indexApp{}
	best := map[string]version{}
	seen := map[key]bool{}
	var rels []release
	for _, r := range o.releases {
		if r.Draft || !tagRE.MatchString(r.Tag) {
			continue
		}
		rels = append(rels, r)
	}
	sort.Slice(rels, func(i, j int) bool { return rels[i].Tag < rels[j].Tag })

	for _, r := range rels {
		m := tagRE.FindStringSubmatch(r.Tag)
		id, verText := m[1], m[2]
		v, err := parseVersion(verText)
		if err != nil || strings.HasPrefix(verText, "v") || strings.Contains(verText, "+") {
			return index{}, fmt.Errorf("%s: %q is not a version", r.Tag, verText)
		}
		if (len(v.pre) > 0) != r.Prerelease {
			return index{}, fmt.Errorf("%s: the release is marked prerelease=%v but the version is %s", r.Tag, r.Prerelease, verText)
		}
		if seen[key{id, verText}] {
			return index{}, fmt.Errorf("%s: two releases for one version", r.Tag)
		}
		seen[key{id, verText}] = true

		dir := assetDir(o.assets, r.Tag)
		raw, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("%s_%s_app.yaml", id, verText)))
		if err != nil {
			return index{}, fmt.Errorf("%s: the release has no %s_%s_app.yaml: %v", r.Tag, id, verText, err)
		}
		mf, err := parseManifest(strings.NewReader(string(raw)))
		if err != nil {
			return index{}, fmt.Errorf("%s: %v", r.Tag, err)
		}
		if o.regulus != "" {
			if p, _ := regulusValidate(o.regulus, filepath.Join(dir, fmt.Sprintf("%s_%s_app.yaml", id, verText))); len(p) > 0 {
				return index{}, fmt.Errorf("%s: Regulus refuses this manifest: %s", r.Tag, strings.Join(p, "; "))
			}
		}
		if mf.X.ID != id || mf.X.Version != verText {
			return index{}, fmt.Errorf("%s: app.yaml says %s %s", r.Tag, mf.X.ID, mf.X.Version)
		}
		craw, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("%s_%s_catalog.yaml", id, verText)))
		if err != nil {
			return index{}, fmt.Errorf("%s: the release has no %s_%s_catalog.yaml: %v", r.Tag, id, verText, err)
		}
		cat, err := parseCatalog(craw)
		if err != nil {
			return index{}, fmt.Errorf("%s: %v", r.Tag, err)
		}

		pkg := fmt.Sprintf("%s_%s.tar.gz", id, verText)
		var art *artifact
		for _, a := range r.Assets {
			if a.Name != pkg {
				continue
			}
			sum, err := readChecksum(filepath.Join(dir, pkg+".sha256"), pkg)
			if err != nil {
				return index{}, fmt.Errorf("%s: %v", r.Tag, err)
			}
			art = &artifact{URL: a.URL, SHA256: sum, Size: a.Size}
		}
		if art == nil {
			return index{}, fmt.Errorf("%s: the release has no %s", r.Tag, pkg)
		}

		perms := mf.X.Permissions
		if perms == nil {
			perms = []string{}
		}
		sort.Strings(mf.Images)
		iv := indexVersion{
			Version: verText, Channel: v.channel(), ReleasedAt: r.Published,
			Regulus: cat.Regulus, Images: nonNil(mf.Images), Permissions: perms, Artifact: *art,
			Instructions: cat.Instructions, Update: cat.effectiveUpdate(), Companions: cat.Companions,
		}
		var sf *settingsFile
		if sraw, err := readOptionalFile(filepath.Join(dir, fmt.Sprintf("%s_%s_settings.yaml", id, verText))); err != nil {
			return index{}, fmt.Errorf("%s: %v", r.Tag, err)
		} else if sraw != nil {
			parsed, err := parseSettings(sraw)
			if err != nil {
				return index{}, fmt.Errorf("%s: %v", r.Tag, err)
			}
			if p := checkSettingsAgainst(parsed, mf, mf.secretNames()); len(p) > 0 {
				return index{}, fmt.Errorf("%s: %s", r.Tag, strings.Join(p, "; "))
			}
			sf = &parsed
			iv.Settings = sf
		}
		var rf *recordFile
		if rraw, err := readOptionalFile(filepath.Join(dir, fmt.Sprintf("%s_%s_test-record.yaml", id, verText))); err != nil {
			return index{}, fmt.Errorf("%s: %v", r.Tag, err)
		} else if rraw != nil {
			parsed, err := parseRecords(rraw)
			if err != nil {
				return index{}, fmt.Errorf("%s: %v", r.Tag, err)
			}
			rf = &parsed
		}
		ts := summarize(rf, verText)
		iv.Tested, iv.TestedOn = ts.Result, ts.Date
		qd := quickDeployOf(sf)
		iv.QuickDeploy, iv.RequiredInputs = qd.Possible, qd.RequiredInputs
		if reason, ok := o.yanked[id+" "+verText]; ok {
			iv.Yanked, iv.YankReason = true, reason
			delete(o.yanked, id+" "+verText)
		}
		byApp[id] = append(byApp[id], iv)

		// The app's own fields come from its newest version, any channel.
		if cur, ok := best[id]; !ok || v.compare(cur) > 0 {
			best[id] = v
			info[id] = indexApp{
				ID: id, Title: mf.X.Title, Description: mf.X.Description,
				Category: cat.Category, Suggested: cat.Suggested, Upstream: cat.Upstream,
				Homepage:   fmt.Sprintf("https://github.com/%s/tree/main/apps/%s", o.repo, id),
				Integrated: cat.Integrated, Sheet: cat.Sheet, Internet: cat.Internet,
				Access: cat.Access, Requirements: cat.Requirements,
			}
		}
	}
	if len(o.yanked) > 0 {
		var left []string
		for k := range o.yanked {
			left = append(left, k)
		}
		sort.Strings(left)
		return index{}, fmt.Errorf("yanked.txt names a release that does not exist: %s", strings.Join(left, ", "))
	}

	out := index{
		Format: indexFormat, Source: "regulus-apps",
		IssuedAt: o.now.UTC().Format(time.RFC3339),
		Expires:  o.now.Add(o.validFor).UTC().Format(time.RFC3339),
		Apps:     []indexApp{},
	}
	ids := make([]string, 0, len(byApp))
	for id := range byApp {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		vs := byApp[id]
		sort.Slice(vs, func(i, j int) bool {
			a, _ := parseVersion(vs[i].Version)
			b, _ := parseVersion(vs[j].Version)
			return a.compare(b) > 0 // newest first
		})
		a := info[id]
		a.Versions = vs
		out.Apps = append(out.Apps, a)
	}
	return out, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

var sumRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// readChecksum reads "<sha256>  <file name>" and checks the name.
func readChecksum(file, name string) (string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("no checksum for %s: %v", name, err)
	}
	f := strings.Fields(string(data))
	if len(f) != 2 || !sumRE.MatchString(f[0]) || strings.TrimPrefix(f[1], "*") != name {
		return "", fmt.Errorf("%s.sha256 is not \"<sha256>  %s\"", name, name)
	}
	return f[0], nil
}

// readYanked reads yanked.txt: "<id> <version> [reason]" per line, "#" starts
// a comment. The key is "<id> <version>".
func readYanked(file string) (map[string]string, error) {
	out := map[string]string{}
	f, err := os.Open(file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return out, nil
		}
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || !idRE.MatchString(fields[0]) {
			return nil, fmt.Errorf("%s:%d: want \"<id> <version> [reason]\"", file, n)
		}
		if _, err := parseVersion(fields[1]); err != nil || strings.HasPrefix(fields[1], "v") {
			return nil, fmt.Errorf("%s:%d: %q is not a version without a leading v", file, n, fields[1])
		}
		k := fields[0] + " " + fields[1]
		if _, dup := out[k]; dup {
			return nil, fmt.Errorf("%s:%d: %s is listed twice", file, n, k)
		}
		out[k] = strings.Join(fields[2:], " ")
	}
	return out, sc.Err()
}

// verifyIndex checks a built index before it is signed: it is what the
// workflow's signing job refuses to sign if it is wrong.
func verifyIndex(data []byte, now time.Time, maxAge time.Duration) error {
	var ix index
	if err := json.Unmarshal(data, &ix); err != nil {
		return fmt.Errorf("index.json: %v", err)
	}
	if ix.Format != indexFormat || ix.Source == "" {
		return fmt.Errorf("index.json: format %d, source %q", ix.Format, ix.Source)
	}
	issued, err1 := time.Parse(time.RFC3339, ix.IssuedAt)
	expires, err2 := time.Parse(time.RFC3339, ix.Expires)
	if err1 != nil || err2 != nil {
		return errors.New("index.json: issued_at or expires is not a time")
	}
	if issued.After(now.Add(5 * time.Minute)) {
		return errors.New("index.json: issued in the future")
	}
	if now.Sub(issued) > maxAge {
		return fmt.Errorf("index.json: issued %s ago, more than %s", now.Sub(issued).Round(time.Second), maxAge)
	}
	if !expires.After(now) || expires.Sub(issued) > 90*24*time.Hour {
		return errors.New("index.json: it has expired, or it is valid for more than 90 days")
	}
	for _, p := range ix.Apps {
		if len(p.Versions) == 0 {
			return fmt.Errorf("index.json: %s has no version", p.ID)
		}
		for _, v := range p.Versions {
			a := v.Artifact
			if !sumRE.MatchString(a.SHA256) || !strings.HasPrefix(a.URL, "https://") {
				return fmt.Errorf("index.json: %s %s has a bad package (%s)", p.ID, v.Version, a.URL)
			}
		}
	}
	return nil
}
