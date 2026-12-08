package main

// What appctl reads of app.yaml and catalog.yaml, and the rules that are only
// of this repository.
//
// The rules of the manifest itself (which keys, which images, what a container
// may ask for) are NOT here: they are the validator of Regulus (internal/apps),
// which `regulus app check` runs and which `appctl check -regulus` calls
// (validator.go). A copy of them drifted from it in both directions
// (Regulus-Apps#21). What stays here is what only the store needs: the id and
// the directory, the version, the catalog entry, the documents, the icon, and
// the fields the index copies out of the manifest.
//
// catalog.yaml is NOT part of the manifest Regulus reads: it holds what only
// the store needs (category, whether the app is suggested, where upstream is),
// so a key added here never makes Regulus refuse the manifest.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const maxManifest = 256 << 10

// categories is the list of store categories. Adding one is a pull request
// that changes this list and docs/decisions.md.
var categories = []string{
	"backup", "development", "files", "home", "media", "monitoring",
	"network", "productivity", "security", "tools",
}

type text struct {
	EN string `yaml:"en" json:"en"`
	IT string `yaml:"it" json:"it"`
}

// xRegulus is the part of x-regulus the index and the checks of this repository
// read. It is read loosely on purpose: which keys exist is the validator of
// Regulus' decision, not ours.
type xRegulus struct {
	ID          string   `yaml:"id"`
	Version     string   `yaml:"version"`
	Title       text     `yaml:"title"`
	Description text     `yaml:"description"`
	Icon        string   `yaml:"icon"`
	Permissions []string `yaml:"permissions"`
}

// manifest is a parsed app.yaml: the Compose part is kept loosely (Compose is
// large and both runtimes read it), the x-regulus part strictly.
type manifest struct {
	Name     string
	Services map[string]map[string]any
	X        xRegulus
	Images   []string // every image, for the index
	raw      []byte
}

// catalog is catalog.yaml.
type catalog struct {
	// Regulus is the range of Regulus versions the app works with. It is here
	// and not in x-regulus because the validator of Regulus (internal/apps)
	// refuses an x-regulus key it does not know and has no such key.
	Regulus   string `yaml:"regulus"`
	Category  string `yaml:"category"`
	Suggested bool   `yaml:"suggested"`
	Upstream  string `yaml:"upstream"`
}

var digestRE = regexp.MustCompile(`@sha256:[0-9a-f]{64}$`)

// idRE is the shape of an app id in yanked.txt. It is the one of Regulus
// (ValidID in internal/apps); the validator decides for a manifest.
var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,38}$`)

func parseManifest(r io.Reader) (manifest, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxManifest+1))
	if err != nil {
		return manifest{}, err
	}
	if len(data) > maxManifest {
		return manifest{}, fmt.Errorf("app.yaml is larger than %d KiB", maxManifest>>10)
	}
	var top map[string]yaml.Node
	if err := yaml.Unmarshal(data, &top); err != nil {
		return manifest{}, fmt.Errorf("app.yaml: %v", err)
	}
	if len(top) == 0 {
		return manifest{}, errors.New("app.yaml is empty")
	}
	m := manifest{raw: data}
	if n, ok := top["name"]; !ok || n.Decode(&m.Name) != nil || m.Name == "" {
		return manifest{}, errors.New("app.yaml: name is missing: it is the Compose project name and the app id")
	}
	xn, ok := top["x-regulus"]
	if !ok {
		return manifest{}, errors.New("app.yaml: x-regulus is missing")
	}
	if err := xn.Decode(&m.X); err != nil {
		return manifest{}, fmt.Errorf("app.yaml: x-regulus: %v", err)
	}
	sn, ok := top["services"]
	if !ok || sn.Decode(&m.Services) != nil || len(m.Services) == 0 {
		return manifest{}, errors.New("app.yaml: services is missing or empty")
	}
	if m.Name != m.X.ID {
		return manifest{}, fmt.Errorf("name %q and x-regulus.id %q must be the same", m.Name, m.X.ID)
	}
	if _, err := parseVersion(m.X.Version); err != nil || strings.HasPrefix(m.X.Version, "v") {
		return manifest{}, fmt.Errorf("x-regulus.version %q must be a SemVer version without a leading v, such as 1.4.0", m.X.Version)
	}
	for name, svc := range m.Services {
		img, _ := svc["image"].(string)
		if img == "" || !digestRE.MatchString(img) {
			// The validator of Regulus says why (image_missing, image_not_pinned);
			// the index only lists what is pinned.
			return manifest{}, fmt.Errorf("service %s: image must be pinned by digest", name)
		}
		m.Images = append(m.Images, img)
	}
	return m, nil
}

func parseCatalog(data []byte) (catalog, error) {
	var c catalog
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		if errors.Is(err, io.EOF) {
			return c, errors.New("catalog.yaml is empty")
		}
		return c, fmt.Errorf("catalog.yaml: %v", err)
	}
	if strings.TrimSpace(c.Regulus) == "" {
		return c, errors.New("catalog.yaml: regulus must name the Regulus versions the app works with, such as \">=0.4.0\"")
	}
	if err := rangeOK(c.Regulus); err != nil {
		return c, fmt.Errorf("catalog.yaml: regulus: %w", err)
	}
	ok := false
	for _, k := range categories {
		ok = ok || k == c.Category
	}
	if !ok {
		return c, fmt.Errorf("catalog.yaml: category %q must be one of %s", c.Category, strings.Join(categories, ", "))
	}
	if !strings.HasPrefix(c.Upstream, "https://") {
		return c, errors.New("catalog.yaml: upstream must be an https:// address (the project's own page)")
	}
	return c, nil
}

func checkRelative(p string) error {
	switch {
	case p == "":
		return errors.New("must not be empty")
	case strings.HasPrefix(p, "/"):
		return fmt.Errorf("%q must be relative to the app directory", p)
	case strings.ContainsRune(p, '\\') || strings.ContainsRune(p, 0):
		return fmt.Errorf("%q is not a plain path", p)
	}
	clean := filepath.ToSlash(filepath.Clean(p))
	if clean != p || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("%q must be a clean path inside the app directory", p)
	}
	return nil
}

// checkApp checks one app directory and returns every problem found.
// release is the version a release is being made for ("" for a plain CI run).
func checkApp(dir, release string) []string {
	var problems []string
	add := func(format string, a ...any) {
		problems = append(problems, fmt.Sprintf("%s: %s", dir, fmt.Sprintf(format, a...)))
	}

	f, err := os.Open(filepath.Join(dir, "app.yaml"))
	if err != nil {
		add("no app.yaml")
		return problems
	}
	m, err := parseManifest(f)
	f.Close()
	if err != nil {
		add("%v", err)
		return problems
	}
	if m.X.ID != filepath.Base(filepath.Clean(dir)) {
		add("the directory is not named after the id %q", m.X.ID)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "catalog.yaml")); err != nil {
		add("catalog.yaml is missing")
	} else if _, err := parseCatalog(data); err != nil {
		add("%v", err)
	}
	for _, name := range []string{"README.md", "CHANGELOG.md", "decisions.md"} {
		if st, err := os.Stat(filepath.Join(dir, name)); err != nil || !st.Mode().IsRegular() {
			add("%s is missing", name)
		}
	}
	if m.X.Icon != "" {
		if st, err := os.Stat(filepath.Join(dir, m.X.Icon)); err != nil || !st.Mode().IsRegular() {
			add("x-regulus.icon names %s, which is not in the directory", m.X.Icon)
		}
	}
	if release != "" {
		if m.X.Version != release {
			add("app.yaml says version %s, the release is %s", m.X.Version, release)
		} else if _, err := changelogSection(filepath.Join(dir, "CHANGELOG.md"), release); err != nil {
			add("%v", err)
		}
	}
	return problems
}

// manifestVersion returns the version an app.yaml says (for the workflows).
func manifestVersion(dir string) (string, error) {
	f, err := os.Open(filepath.Join(dir, "app.yaml"))
	if err != nil {
		return "", err
	}
	defer f.Close()
	m, err := parseManifest(f)
	if err != nil {
		return "", err
	}
	return m.X.Version, nil
}

// changelogSection returns the text under the "## <version>" heading of a
// CHANGELOG.md, up to the next "## " heading. It fails when there is none or
// it is empty: a release without notes is refused.
func changelogSection(file, ver string) (string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("CHANGELOG.md is missing")
	}
	head := regexp.MustCompile(`^## \[?` + regexp.QuoteMeta(ver) + `\]?(\s.*)?$`)
	var out []string
	in := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case head.MatchString(line):
			in = true
		case in && strings.HasPrefix(line, "## "):
			in = false
		case in:
			out = append(out, line)
		}
	}
	text := strings.TrimSpace(strings.Join(out, "\n"))
	if text == "" {
		return "", fmt.Errorf("CHANGELOG.md has no notes under a \"## %s\" heading", ver)
	}
	return text, nil
}
