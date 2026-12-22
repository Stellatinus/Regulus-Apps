package main

// catalog.yaml: the app's sheet. Everything the store needs to describe an app
// and nothing that Regulus runs, so a key added here never makes Regulus refuse
// the manifest (docs/decisions.md, "Store-only data lives in catalog.yaml").
//
// The sheet is data, not code: the store page of an app, the install dialog and
// a quick deploy on a new machine are all drawn from this file as the index
// carries it (docs/app-sheet.md, Regulus-Apps#32). Every optional section is
// strict: a key that is not in this file is an error, and a text that a person
// reads must exist in English and in Italian and must not be a TODO.
//
// What stays out: screenshots are only addresses on the upstream project's own
// site; nothing here is ever downloaded to a machine that installs the app.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// catalog is catalog.yaml.
type catalog struct {
	// Regulus is the range of Regulus versions the app works with. It is here
	// and not in x-regulus because the validator of Regulus (internal/apps)
	// refuses an x-regulus key it does not know and has no such key.
	Regulus   string `yaml:"regulus"`
	Category  string `yaml:"category"`
	Suggested bool   `yaml:"suggested"`
	Upstream  string `yaml:"upstream"`

	// Integrated marks an app with a high level of integration with Regulus
	// (Regulus-Apps#31): a badge in the store. Instructions are the steps the
	// install shows when Regulus cannot configure the integration itself.
	Integrated   bool   `yaml:"integrated,omitempty" json:"integrated"`
	Instructions []text `yaml:"instructions,omitempty" json:"instructions,omitempty"`

	// Update is the author's default about updating (Regulus-Apps#30).
	Update *updatePolicy `yaml:"update,omitempty" json:"update,omitempty"`

	// Companions are the parts that must be updated together (Regulus-Apps#18).
	Companions []companion `yaml:"companions,omitempty" json:"companions,omitempty"`

	// The sheet proper (Regulus-Apps#32).
	Sheet        *sheet        `yaml:"sheet,omitempty" json:"sheet,omitempty"`
	Internet     *internet     `yaml:"internet,omitempty" json:"internet,omitempty"`
	Access       *access       `yaml:"access,omitempty" json:"access,omitempty"`
	Requirements *requirements `yaml:"requirements,omitempty" json:"requirements,omitempty"`
}

type updatePolicy struct {
	Confirm bool `yaml:"confirm" json:"confirm"`
}

type companion struct {
	Name  text   `yaml:"name" json:"name"`
	Kind  string `yaml:"kind" json:"kind"`
	App   string `yaml:"app,omitempty" json:"app,omitempty"`
	Link  string `yaml:"link,omitempty" json:"link,omitempty"`
	Rule  string `yaml:"rule" json:"rule"`
	Range string `yaml:"range,omitempty" json:"range,omitempty"`
	Note  text   `yaml:"note" json:"note"`
}

type sheet struct {
	Tagline     text   `yaml:"tagline" json:"tagline"`
	Description text   `yaml:"description" json:"description"`
	License     string `yaml:"license" json:"license"`
	Links       links  `yaml:"links" json:"links"`
	Logo        *logo  `yaml:"logo,omitempty" json:"logo,omitempty"`
	// Screenshots are addresses on the upstream project's own site. They are
	// shown by the browser of the person looking at the store page; they are
	// never copied into this repository, never packaged and never downloaded
	// to a hub or a node.
	Screenshots []screenshot `yaml:"screenshots,omitempty" json:"screenshots,omitempty"`
}

type links struct {
	Home      string `yaml:"home" json:"home"`
	Source    string `yaml:"source,omitempty" json:"source,omitempty"`
	Docs      string `yaml:"docs,omitempty" json:"docs,omitempty"`
	Support   string `yaml:"support,omitempty" json:"support,omitempty"`
	Changelog string `yaml:"changelog,omitempty" json:"changelog,omitempty"`
}

type logo struct {
	File string `yaml:"file,omitempty" json:"file,omitempty"`
	URL  string `yaml:"url,omitempty" json:"url,omitempty"`
}

type screenshot struct {
	URL     string `yaml:"url" json:"url"`
	Source  string `yaml:"source" json:"source"`
	Caption text   `yaml:"caption" json:"caption"`
	Alt     text   `yaml:"alt" json:"alt"`
}

type internet struct {
	// Runtime: does the running app need the internet? Installing always needs
	// the registry, so that is not asked here.
	Runtime string `yaml:"runtime" json:"runtime"`
	Why     text   `yaml:"why,omitempty" json:"why,omitempty"`
}

type access struct {
	Interfaces []iface `yaml:"interfaces" json:"interfaces"`
}

type iface struct {
	Kind       string `yaml:"kind" json:"kind"`
	Name       text   `yaml:"name" json:"name"`
	Docs       string `yaml:"docs,omitempty" json:"docs,omitempty"`
	Auth       string `yaml:"auth,omitempty" json:"auth,omitempty"`
	ProvidedBy string `yaml:"provided_by" json:"provided_by"`
	Note       text   `yaml:"note,omitempty" json:"note,omitempty"`
}

type requirements struct {
	Architectures []string `yaml:"architectures,omitempty" json:"architectures,omitempty"`
	MemoryMiB     int      `yaml:"memory_mib,omitempty" json:"memory_mib,omitempty"`
	DiskMiB       int      `yaml:"disk_mib,omitempty" json:"disk_mib,omitempty"`
}

var (
	companionKinds   = []string{"server", "desktop", "mobile", "cli", "other"}
	companionRules   = []string{"same-version", "same-minor", "compatible-range"}
	internetLevels   = []string{"none", "optional", "required"}
	ifaceKinds       = []string{"web", "rest-api", "graphql", "grpc", "websocket", "webhook", "mqtt", "cli", "custom"}
	ifaceAuths       = []string{"none", "token", "user", "session"}
	ifaceProviders   = []string{"upstream", "regulus"}
	architecturesSet = []string{"amd64", "arm64", "armv7", "armv6", "386", "riscv64", "ppc64le", "s390x"}

	// licenseRE is the shape of an SPDX expression; the list of licences is not
	// kept here.
	licenseRE = regexp.MustCompile(`^[A-Za-z0-9.+-]+( (AND|OR|WITH) [A-Za-z0-9.+-]+)*$`)
	// rangeTextRE is what a partner's version range may look like: for people,
	// not parsed.
	rangeTextRE = regexp.MustCompile(`^[0-9A-Za-z.<>=!~^, *|-]{1,80}$`)
	maxScreens  = 10
)

func inList(s string, list []string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// textOK checks a text a person reads: both languages, not a TODO.
func textOK(where string, t text, required bool) error {
	en, it := strings.TrimSpace(t.EN), strings.TrimSpace(t.IT)
	if en == "" && it == "" {
		if required {
			return fmt.Errorf("%s: write it in English (en) and in Italian (it)", where)
		}
		return nil
	}
	if en == "" || it == "" {
		return fmt.Errorf("%s: it needs both en and it", where)
	}
	if hasTODO(en) || hasTODO(it) {
		return fmt.Errorf("%s: it still says TODO", where)
	}
	if len(en) > 4000 || len(it) > 4000 {
		return fmt.Errorf("%s: a text is at most 4000 characters", where)
	}
	return nil
}

func hasTODO(s string) bool {
	return strings.HasPrefix(strings.TrimSpace(s), "TODO")
}

// httpsOK checks an address a person will click or a browser will load.
func httpsOK(where, raw string, required bool) error {
	if raw == "" {
		if required {
			return fmt.Errorf("%s: an https:// address is required", where)
		}
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || strings.ContainsAny(raw, " \t\n\r") {
		return fmt.Errorf("%s: %q must be an https:// address with no user and no spaces", where, raw)
	}
	if len(raw) > 2000 {
		return fmt.Errorf("%s: the address is longer than 2000 characters", where)
	}
	return nil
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
	if err := c.validate(); err != nil {
		return c, fmt.Errorf("catalog.yaml: %v", err)
	}
	return c, nil
}

func (c *catalog) validate() error {
	if strings.TrimSpace(c.Regulus) == "" {
		return errors.New("regulus must name the Regulus versions the app works with, such as \">=0.4.0\"")
	}
	if err := rangeOK(c.Regulus); err != nil {
		return fmt.Errorf("regulus: %w", err)
	}
	if !inList(c.Category, categories) {
		return fmt.Errorf("category %q must be one of %s", c.Category, strings.Join(categories, ", "))
	}
	if !strings.HasPrefix(c.Upstream, "https://") {
		return errors.New("upstream must be an https:// address (the project's own page)")
	}
	if err := httpsOK("upstream", c.Upstream, true); err != nil {
		return err
	}
	for i, t := range c.Instructions {
		if err := textOK(fmt.Sprintf("instructions[%d]", i), t, true); err != nil {
			return err
		}
	}
	if len(c.Instructions) > 20 {
		return errors.New("instructions: at most 20 steps")
	}
	if len(c.Companions) > 10 {
		return errors.New("companions: at most 10")
	}
	seen := map[string]bool{}
	for i, p := range c.Companions {
		w := fmt.Sprintf("companions[%d]", i)
		if err := textOK(w+".name", p.Name, true); err != nil {
			return err
		}
		if !inList(p.Kind, companionKinds) {
			return fmt.Errorf("%s.kind %q must be one of %s", w, p.Kind, strings.Join(companionKinds, ", "))
		}
		if (p.App == "") == (p.Link == "") {
			return fmt.Errorf("%s: exactly one of app (an app of this store) and link (a program outside Regulus)", w)
		}
		if p.App != "" && !idRE.MatchString(p.App) {
			return fmt.Errorf("%s.app %q is not an app id", w, p.App)
		}
		if err := httpsOK(w+".link", p.Link, false); err != nil {
			return err
		}
		if !inList(p.Rule, companionRules) {
			return fmt.Errorf("%s.rule %q must be one of %s", w, p.Rule, strings.Join(companionRules, ", "))
		}
		if (p.Rule == "compatible-range") != (p.Range != "") {
			return fmt.Errorf("%s: range is for the rule compatible-range, and that rule needs it", w)
		}
		if p.Range != "" && !rangeTextRE.MatchString(p.Range) {
			return fmt.Errorf("%s.range %q is not a version range a person can read", w, p.Range)
		}
		if err := textOK(w+".note", p.Note, true); err != nil {
			return err
		}
		key := p.Kind + "/" + p.App + p.Link
		if seen[key] {
			return fmt.Errorf("%s repeats another companion", w)
		}
		seen[key] = true
	}
	if c.Sheet != nil {
		if err := c.Sheet.validate(); err != nil {
			return err
		}
	}
	if c.Internet != nil {
		if !inList(c.Internet.Runtime, internetLevels) {
			return fmt.Errorf("internet.runtime %q must be one of %s", c.Internet.Runtime, strings.Join(internetLevels, ", "))
		}
		if err := textOK("internet.why", c.Internet.Why, c.Internet.Runtime != "none"); err != nil {
			return err
		}
	}
	if c.Access != nil {
		if len(c.Access.Interfaces) == 0 || len(c.Access.Interfaces) > 20 {
			return errors.New("access.interfaces: between 1 and 20")
		}
		for i, f := range c.Access.Interfaces {
			w := fmt.Sprintf("access.interfaces[%d]", i)
			if !inList(f.Kind, ifaceKinds) {
				return fmt.Errorf("%s.kind %q must be one of %s", w, f.Kind, strings.Join(ifaceKinds, ", "))
			}
			if err := textOK(w+".name", f.Name, true); err != nil {
				return err
			}
			if err := httpsOK(w+".docs", f.Docs, false); err != nil {
				return err
			}
			if f.Auth != "" && !inList(f.Auth, ifaceAuths) {
				return fmt.Errorf("%s.auth %q must be one of %s", w, f.Auth, strings.Join(ifaceAuths, ", "))
			}
			if !inList(f.ProvidedBy, ifaceProviders) {
				return fmt.Errorf("%s.provided_by %q must be one of %s (what the upstream project gives, or what Regulus adds that upstream does not)", w, f.ProvidedBy, strings.Join(ifaceProviders, ", "))
			}
			if f.Kind == "custom" {
				if err := textOK(w+".note", f.Note, true); err != nil {
					return err
				}
			} else if err := textOK(w+".note", f.Note, false); err != nil {
				return err
			}
		}
	}
	if r := c.Requirements; r != nil {
		for _, a := range r.Architectures {
			if !inList(a, architecturesSet) {
				return fmt.Errorf("requirements.architectures: %q must be one of %s", a, strings.Join(architecturesSet, ", "))
			}
		}
		if r.MemoryMiB < 0 || r.MemoryMiB > 1<<20 || r.DiskMiB < 0 || r.DiskMiB > 1<<24 {
			return errors.New("requirements: memory_mib and disk_mib are positive sizes in MiB")
		}
	}
	return nil
}

func (s *sheet) validate() error {
	if err := textOK("sheet.tagline", s.Tagline, true); err != nil {
		return err
	}
	if len(s.Tagline.EN) > 120 || len(s.Tagline.IT) > 120 {
		return errors.New("sheet.tagline: at most 120 characters, it is one line")
	}
	if err := textOK("sheet.description", s.Description, true); err != nil {
		return err
	}
	if !licenseRE.MatchString(s.License) {
		return fmt.Errorf("sheet.license %q must be an SPDX identifier or expression, such as Apache-2.0 OR GPL-2.0-only", s.License)
	}
	for _, l := range []struct{ name, v string }{{"home", s.Links.Home}, {"source", s.Links.Source}, {"docs", s.Links.Docs}, {"support", s.Links.Support}, {"changelog", s.Links.Changelog}} {
		if err := httpsOK("sheet.links."+l.name, l.v, l.name == "home"); err != nil {
			return err
		}
	}
	if s.Logo != nil {
		if (s.Logo.File == "") == (s.Logo.URL == "") {
			return errors.New("sheet.logo: exactly one of file (the icon of the app directory, x-regulus.icon) and url")
		}
		if s.Logo.File != "" {
			if err := checkRelative(s.Logo.File); err != nil {
				return fmt.Errorf("sheet.logo.file: %w", err)
			}
		}
		if err := httpsOK("sheet.logo.url", s.Logo.URL, false); err != nil {
			return err
		}
	}
	if len(s.Screenshots) > maxScreens {
		return fmt.Errorf("sheet.screenshots: at most %d", maxScreens)
	}
	for i, sc := range s.Screenshots {
		w := fmt.Sprintf("sheet.screenshots[%d]", i)
		if err := httpsOK(w+".url", sc.URL, true); err != nil {
			return err
		}
		if err := httpsOK(w+".source", sc.Source, true); err != nil {
			return err
		}
		if err := textOK(w+".caption", sc.Caption, true); err != nil {
			return err
		}
		if err := textOK(w+".alt", sc.Alt, true); err != nil {
			return err
		}
	}
	return nil
}

// checkCatalogFiles is what needs the app directory and the manifest, not only
// the file: a logo that is a file must be the icon the package carries, and a
// companion that is an app of this store must have a directory.
func checkCatalogFiles(dir string, c catalog, m manifest) []string {
	var p []string
	if c.Sheet != nil && c.Sheet.Logo != nil && c.Sheet.Logo.File != "" {
		if c.Sheet.Logo.File != m.X.Icon {
			p = append(p, fmt.Sprintf("catalog.yaml: sheet.logo.file %q must be the icon of the manifest (x-regulus.icon is %q): only that file is packaged", c.Sheet.Logo.File, m.X.Icon))
		}
	}
	for i, comp := range c.Companions {
		if comp.App == "" {
			continue
		}
		if comp.App == m.X.ID {
			p = append(p, fmt.Sprintf("catalog.yaml: companions[%d] is the app itself", i))
			continue
		}
		parent := filepath.Dir(filepath.Clean(dir))
		if st, err := os.Stat(filepath.Join(parent, comp.App, "app.yaml")); err != nil || !st.Mode().IsRegular() {
			p = append(p, fmt.Sprintf("catalog.yaml: companions[%d].app %q has no directory next to this one", i, comp.App))
		}
	}
	return p
}

// effectiveUpdate is the author's default as the index publishes it: an app with
// companions asks for confirmation unless its author wrote otherwise
// (Regulus-Apps#30, #18).
func (c catalog) effectiveUpdate() *updatePolicy {
	if c.Update != nil {
		u := *c.Update
		return &u
	}
	if len(c.Companions) > 0 {
		return &updatePolicy{Confirm: true}
	}
	return nil
}
