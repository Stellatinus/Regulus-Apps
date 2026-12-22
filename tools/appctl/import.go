package main

// `appctl import`: reads one upstream Compose file at a tag or a commit, maps it
// with the table of docs/app-import.md (import_map.go), pins every image by the
// digest of its index, and writes a DRAFT apps/<id>/app.yaml and catalog.yaml
// plus a report of what it did and what it could not know (Regulus-Apps#16,
// #19). It never runs the file, never follows include, extends or env_file,
// writes nothing outside apps/<id>/, publishes nothing, and writes nothing at
// all when anything is refused (exit 1).
//
// The manifest rules are not copied here: after writing, the importer runs
// checkApp and, with -regulus, the validator of Regulus, and puts what they say
// in the report. The draft is expected to fail them until a person has chosen
// the Regulus range and the category (both are TODO) and added the documents.

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ReportSource says where the file came from and when it was read.
type ReportSource struct {
	URL    string `json:"url"`
	Ref    string `json:"ref"`
	Kind   string `json:"ref_kind"`
	SHA256 string `json:"sha256"` // of what was fetched: the whole page for a Markdown page
	Block  string `json:"block,omitempty"`
	ReadAt string `json:"read_at"`
}

// Report is what the importer says, in Markdown and, with -json, as this value.
type Report struct {
	ID        string       `json:"id"`
	Source    ReportSource `json:"source"`
	Images    []ImageEntry `json:"images"`
	Mapped    []Note       `json:"mapped"`
	Dropped   []Note       `json:"dropped"`
	Refused   []Note       `json:"refused"`
	Questions []Question   `json:"questions"`
	// Checks is what appctl check (and the validator of Regulus, with -regulus)
	// say about the draft that was written.
	Checks []string `json:"checks"`
	// Written lists the files written; Diff is set instead when apps/<id> exists
	// already, and then nothing is written.
	Written []string `json:"written"`
	Diff    string   `json:"diff,omitempty"`
}

// importEnv is what the command reads from outside: the file, the registry, the
// clock. Tests give fakes.
type importEnv struct {
	Source   Source
	Registry Registry
	Now      func() time.Time
}

func liveImportEnv() importEnv {
	return importEnv{Source: newHTTPSource(nil), Registry: newHTTPRegistry(nil), Now: time.Now}
}

type importOptions struct {
	URL, ID, Out, RegulusBin string
	Block                    int // the Compose block of a Markdown page; 0 when the page has one
}

// draftFiles is the text of what would be written.
type draftFiles struct{ App, Catalog, Settings []byte }

func runImport(args []string, stdout, stderr io.Writer, env importEnv) int {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	fs.SetOutput(stderr)
	id := fs.String("id", "", "the app id (default: the Compose name or the repository's name, asked as Q1)")
	out := fs.String("o", "apps", "the apps directory: the draft is written to DIR/<id>/")
	timeout := fs.Duration("registry-timeout", 30*time.Second, "the time each question to a registry may take")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	reg := fs.String("regulus", "", "a `regulus` executable: also run its validator on the draft")
	block := fs.Int("block", 0, "for a Markdown page: the number of the fenced Compose block (needed when the page has more than one)")
	if fs.Parse(args) != nil || fs.NArg() != 1 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if env.Now == nil {
		env.Now = time.Now
	}
	env.Registry = timeoutRegistry{env.Registry, *timeout}
	rep, _, err := doImport(context.Background(), importOptions{URL: fs.Arg(0), ID: *id, Out: *out, RegulusBin: *reg, Block: *block}, env)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	if *asJSON {
		data, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Fprintln(stdout, string(data))
	} else {
		fmt.Fprint(stdout, rep.Markdown())
	}
	if len(rep.Refused) > 0 {
		fmt.Fprintln(stderr, "refused: nothing was written")
		return 1
	}
	return 0
}

// timeoutRegistry gives every question to the registry its own deadline.
type timeoutRegistry struct {
	r Registry
	d time.Duration
}

func (t timeoutRegistry) Tags(ctx context.Context, img ImageRef) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, t.d)
	defer cancel()
	return t.r.Tags(ctx, img)
}

func (t timeoutRegistry) Resolve(ctx context.Context, img ImageRef, ref string) (Resolved, error) {
	ctx, cancel := context.WithTimeout(ctx, t.d)
	defer cancel()
	return t.r.Resolve(ctx, img, ref)
}

var appIDRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,38}$`)

// doImport does the whole import. A non-nil error is a failure before there was
// anything to report (a bad address, a file that cannot be read or parsed); a
// refusal is in the report.
func doImport(ctx context.Context, o importOptions, env importEnv) (*Report, *draftFiles, error) {
	addr, err := parseSourceAddr(o.URL)
	if err != nil {
		return nil, nil, err
	}
	data, err := env.Source.Fetch(ctx, o.URL)
	if err != nil {
		return nil, nil, err
	}
	pageSHA, blockNote := fileDigest(data), ""
	if isMarkdown(addr.Path) {
		b, err := pickBlock(data, o.Block)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %v", o.URL, err)
		}
		blockNote = fmt.Sprintf("block %d, lines %d-%d of the page", b.N, b.Start, b.End)
		data = b.Body
	} else if o.Block != 0 {
		return nil, nil, errors.New("-block is for a Markdown page; this address is a file")
	}
	doc, err := parseCompose(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %v", o.URL, err)
	}
	now := env.Now()
	rep := &Report{
		Source: ReportSource{URL: o.URL, Ref: addr.Ref, Kind: addr.Kind, SHA256: pageSHA, Block: blockNote, ReadAt: now.UTC().Format(time.RFC3339)},
		Images: []ImageEntry{}, Mapped: []Note{}, Dropped: []Note{}, Refused: []Note{}, Questions: []Question{}, Checks: []string{}, Written: []string{},
	}
	m := newMapper(rep, env.Registry, env.Now)

	// The app id.
	composeName, _ := doc.get("name")
	cn, _ := composeName.(string)
	appID, idQuestion := o.ID, false
	if appID == "" {
		idQuestion = true
		appID = sanitizeName(cn)
		if cn == "" {
			appID = sanitizeName(addr.Repo)
		}
	}
	rep.ID = appID
	if !appIDRE.MatchString(appID) {
		m.refuse("", "id", fmt.Sprintf("%q cannot be an app id (2 to 39 lowercase letters, digits, - or _): give one with -id", appID))
	}
	if idQuestion {
		src := "the repository's name " + addr.Repo
		if cn != "" {
			src = "the Compose name " + cn
		}
		m.ask("", "id", "The app id: no -id was given, so "+src+" was proposed. It is the directory, the Compose project name and the id in the index.", []string{appID, "another (use -id)"}, appID)
	}

	// The top level, in two passes: the volumes and networks the services use
	// must be known before the services are read.
	var services *omap
	for _, k := range doc.keys {
		v := doc.m[k]
		switch {
		case k == "services":
			s, ok := v.(*omap)
			if !ok || len(s.keys) == 0 {
				m.refuse("", "services", "the file has no services")
			} else {
				services = s
			}
		case k == "volumes":
			m.mapTopVolumes(v)
		case k == "include":
			m.refuse("", "include", "a file the importer would have to fetch and trust is never followed")
		case k == "configs" || k == "secrets":
			m.refuse("", k, "host files and Compose secrets are not accepted: secrets are declared in x-regulus")
		case k == "networks":
		case m.dropTopLevel(k):
		default:
			m.refuse("", k, "this top-level key is not in the mapping table: a new Compose key must never let something through by being new")
		}
	}
	nets := newOmap()
	if v, ok := doc.get("networks"); ok {
		nets = m.refuseNetworks(v)
	}
	var names []string
	var outs []*omap
	if services != nil {
		for _, sn := range services.keys {
			m.svcs[sn] = true
		}
		for _, sn := range services.keys {
			in, ok := services.m[sn].(*omap)
			if !ok {
				m.refuse(sn, "", "a service must be a mapping")
				continue
			}
			names = append(names, sn)
			outs = append(outs, m.mapService(sn, in))
		}
		// The images come last, and only when nothing is refused: a draft that
		// will not be written needs no digest, and the registry is not asked.
		if len(rep.Refused) == 0 {
			for i, sn := range names {
				in := services.m[sn].(*omap)
				if img, ok := in.get("image"); ok {
					m.mapImage(ctx, sn, img, outs[i])
				}
			}
		}
	}
	for _, n := range sortedSet(m.declared) {
		if _, used := m.named[n]; !used {
			m.dropped("", "volumes."+n, "declared but used by no service")
		}
	}
	m.ask("", "x-regulus.description", "Title and description: the draft has the id as the title and a TODO as the description, in English and in Italian. A person who speaks Italian must write the Italian text; the importer never invents it.", nil, "TODO")
	if m.lan {
		m.ask("", "x-regulus.permissions", "The draft asks for the permission network.lan, because a port is published on every address of the machine. It is a request: the administrator approves it at install. Remove it if the port is only meant for the machine itself.", []string{"network.lan", "none"}, "network.lan")
	}
	for i := range rep.Questions {
		rep.Questions[i].ID = fmt.Sprintf("Q%d", i+1)
	}
	if len(rep.Refused) > 0 {
		return rep, nil, nil
	}

	files, err := buildDraft(appID, o.URL, addr, m, names, outs, nets)
	if err != nil {
		return nil, nil, err
	}
	dir := filepath.Join(o.Out, appID)
	appPath, catPath, setPath := filepath.Join(dir, "app.yaml"), filepath.Join(dir, "catalog.yaml"), filepath.Join(dir, "settings.yaml")
	if old, err := os.ReadFile(appPath); err == nil {
		// An app that exists: say what would change, write nothing.
		rep.Diff = lineDiff(string(old), string(files.App))
		return rep, files, nil
	}
	if _, err := os.Stat(catPath); err == nil {
		return nil, nil, fmt.Errorf("%s exists: nothing was written", catPath)
	}
	if len(files.Settings) > 0 {
		if _, err := os.Stat(setPath); err == nil {
			return nil, nil, fmt.Errorf("%s exists: nothing was written", setPath)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, err
	}
	toWrite := []struct {
		p string
		b []byte
	}{{appPath, files.App}, {catPath, files.Catalog}}
	if len(files.Settings) > 0 {
		toWrite = append(toWrite, struct {
			p string
			b []byte
		}{setPath, files.Settings})
	}
	for _, f := range toWrite {
		fh, err := os.OpenFile(f.p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return nil, nil, err
		}
		_, werr := fh.Write(f.b)
		if cerr := fh.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			return nil, nil, werr
		}
		rep.Written = append(rep.Written, f.p)
	}
	rep.Checks = append(rep.Checks, checkApp(dir, "")...)
	if o.RegulusBin != "" {
		p, w := regulusValidate(o.RegulusBin, dir)
		rep.Checks = append(rep.Checks, p...)
		for _, x := range w {
			rep.Checks = append(rep.Checks, "warning: "+x)
		}
	} else {
		rep.Checks = append(rep.Checks, "the manifest rules were NOT checked (no -regulus): they are the validator of Regulus, `regulus app check`")
	}
	return rep, files, nil
}

// ---- the draft ----

func scalar(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v} }

// toNode turns an ordered value into a YAML node.
func toNode(v any) *yaml.Node {
	switch x := v.(type) {
	case *omap:
		n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		if len(x.keys) == 0 {
			n.Style = yaml.FlowStyle
		}
		for _, k := range x.keys {
			n.Content = append(n.Content, scalar(k), toNode(x.m[k]))
		}
		return n
	case []any:
		n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, e := range x {
			n.Content = append(n.Content, toNode(e))
		}
		return n
	case qstr:
		s := scalar(string(x))
		s.Style = yaml.DoubleQuotedStyle
		return s
	case string:
		return scalar(x)
	case nil:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	}
	n := &yaml.Node{}
	if err := n.Encode(v); err != nil {
		return scalar(fmt.Sprint(v))
	}
	return n
}

func mapOf(kv ...any) *omap {
	o := newOmap()
	for i := 0; i+1 < len(kv); i += 2 {
		o.set(kv[i].(string), kv[i+1])
	}
	return o
}

// buildDraft assembles app.yaml and catalog.yaml.
func buildDraft(id, rawURL string, addr sourceAddr, m *mapper, names []string, outs []*omap, nets *omap) (*draftFiles, error) {
	svcs := newOmap()
	for i, n := range names {
		svcs.set(n, outs[i])
	}
	top := newOmap()
	top.set("name", id)
	top.set("services", svcs)
	if len(nets.keys) > 0 {
		top.set("networks", nets)
	}
	xr := newOmap()
	xr.set("id", id)
	xr.set("version", "0.1.0-alpha.1")
	xr.set("title", mapOf("en", id, "it", id))
	desc := "TODO: one sentence about " + id
	xr.set("description", mapOf("en", desc, "it", desc))
	if len(m.vols) > 0 {
		vols := newOmap()
		for _, v := range m.vols {
			vols.set(v.name, mapOf("role", v.role))
		}
		xr.set("volumes", vols)
	}
	if m.lan {
		xr.set("permissions", []any{"network.lan"})
	}
	if len(m.secrets) > 0 {
		sec := newOmap()
		for _, s := range m.secrets {
			sec.set(s.name, mapOf("generate", s.length))
		}
		xr.set("secrets", sec)
	}
	top.set("x-regulus", xr)

	root := toNode(top)
	root.Content[0].HeadComment = fmt.Sprintf("imported from %s at %s (appctl import: a draft, to be reviewed; remove this line in the review)", rawURL, addr.Ref)
	// Comments of a service sit above its key.
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != "services" {
			continue
		}
		sv := root.Content[i+1]
		for j := 0; j+1 < len(sv.Content); j += 2 {
			if c := m.comments[sv.Content[j].Value]; len(c) > 0 {
				sv.Content[j].HeadComment = strings.Join(c, "\n")
			}
		}
	}
	var buf strings.Builder
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, err
	}
	enc.Close()

	upstream := "https://" + addr.Host + "/" + addr.Owner + "/" + addr.Repo
	if _, err := url.Parse(upstream); err != nil {
		return nil, err
	}
	cat, err := buildDraftCatalog(rawURL, addr.Ref, upstream, m.rep.Images)
	if err != nil {
		return nil, err
	}
	var setBytes []byte
	if len(m.candidates) > 0 {
		var err error
		setBytes, err = buildDraftSettings(m.candidates)
		if err != nil {
			return nil, err
		}
	}
	return &draftFiles{App: []byte(buf.String()), Catalog: cat, Settings: setBytes}, nil
}

func platformArch(p string) string {
	switch p {
	case "linux/amd64":
		return "amd64"
	case "linux/arm64", "linux/arm64/v8":
		return "arm64"
	case "linux/arm/v7", "linux/armv7":
		return "armv7"
	case "linux/arm/v6", "linux/armv6":
		return "armv6"
	case "linux/386":
		return "386"
	case "linux/riscv64":
		return "riscv64"
	case "linux/ppc64le":
		return "ppc64le"
	case "linux/s390x":
		return "s390x"
	default:
		return ""
	}
}

func architecturesFromImages(images []ImageEntry) []string {
	var common map[string]bool
	for _, img := range images {
		if len(img.Platforms) == 0 {
			continue
		}
		cur := map[string]bool{}
		for _, p := range img.Platforms {
			if a := platformArch(p); a != "" {
				cur[a] = true
			}
		}
		if len(cur) == 0 {
			continue
		}
		if common == nil {
			common = cur
		} else {
			for a := range common {
				if !cur[a] {
					delete(common, a)
				}
			}
		}
	}
	if len(common) == 0 {
		return nil
	}
	var out []string
	for _, a := range architecturesSet {
		if common[a] {
			out = append(out, a)
		}
	}
	return out
}

func buildDraftCatalog(rawURL, ref, upstream string, images []ImageEntry) ([]byte, error) {
	c := catalog{
		Regulus:   "TODO",
		Category:  "TODO",
		Suggested: false,
		Upstream:  upstream,
		Sheet: &sheet{
			Tagline:     text{EN: "TODO", IT: "TODO"},
			Description: text{EN: "TODO", IT: "TODO"},
			License:     "TODO",
			Links: links{
				Home:   upstream,
				Source: upstream,
			},
		},
		Internet: &internet{
			Runtime: "optional",
			Why:     text{EN: "TODO", IT: "TODO"},
		},
		Access: &access{
			Interfaces: []iface{
				{
					Kind:       "web",
					Name:       text{EN: "TODO", IT: "TODO"},
					ProvidedBy: "upstream",
				},
			},
		},
	}
	if archs := architecturesFromImages(images); len(archs) > 0 {
		c.Requirements = &requirements{Architectures: archs}
	}
	var buf strings.Builder
	fmt.Fprintf(&buf, "# imported from %s at %s: a draft.\n", rawURL, ref)
	buf.WriteString("# regulus, category and the TODO texts are on purpose: appctl check fails until a person fills them in.\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(c); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return []byte(buf.String()), nil
}

func settingIDFromVar(name string, used map[string]bool) string {
	s := strings.ToLower(name)
	s = regexp.MustCompile(`[^a-z0-9_]+`).ReplaceAllString(s, "_")
	s = strings.TrimLeft(s, "_")
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		s = "v_" + s
	}
	if len(s) > 40 {
		s = s[:40]
	}
	id := s
	for n := 2; used[id]; n++ {
		suf := fmt.Sprintf("_%d", n)
		base := s
		if len(base)+len(suf) > 40 {
			base = base[:40-len(suf)]
		}
		id = base + suf
	}
	used[id] = true
	return id
}

func buildDraftSettings(candidates []settingCandidate) ([]byte, error) {
	f := settingsFile{Format: settingsFormat}
	used := map[string]bool{}
	for _, c := range candidates {
		s := setting{
			ID:     settingIDFromVar(c.name, used),
			Level:  "basic",
			Label:  text{EN: "TODO: " + c.name, IT: "TODO: " + c.name},
			Help:   text{EN: "TODO: " + c.name, IT: "TODO: " + c.name},
			Target: &target{Env: &envTarget{Service: c.svc, Name: c.name}},
			Since:  "0.1.0",
		}
		if c.isSecret {
			s.Type = "secret"
			s.Secret = "typed"
			s.Required = true
		} else {
			s.Type = "string"
			if c.hasDefault {
				s.Default = c.def
			} else {
				s.Required = true
			}
		}
		f.Settings = append(f.Settings, s)
	}
	var buf strings.Builder
	buf.WriteString("# imported by appctl import: a draft, to be reviewed.\n")
	buf.WriteString("# label and help are TODO on purpose: appctl check fails until a person writes both languages.\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(f); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return []byte(buf.String()), nil
}

// lineDiff is a small unified-style diff of two texts (longest common
// subsequence of lines), enough to show a person what an import of an existing
// app would change.
func lineDiff(a, b string) string {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	lcs := make([][]int, len(x)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out []string
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			i++
			j++
		case j < len(y) && (i == len(x) || lcs[i][j+1] >= lcs[i+1][j]):
			out = append(out, "+ "+y[j])
			j++
		default:
			out = append(out, "- "+x[i])
			i++
		}
	}
	return strings.Join(out, "\n")
}

// ---- the report ----

// Markdown renders the report as docs/app-import.md describes.
func (r *Report) Markdown() string {
	var b strings.Builder
	date := r.Source.ReadAt
	if len(date) >= 10 {
		date = date[:10]
	}
	fmt.Fprintf(&b, "# Import of %s from %s (%s), %s\n\n", r.ID, r.Source.URL, r.Source.Ref, date)
	if r.Source.Block != "" {
		fmt.Fprintf(&b, "The page: %s %s, SHA-256 %s, read at %s. The Compose file is %s.\n\n", r.Source.Kind, r.Source.Ref, r.Source.SHA256, r.Source.ReadAt, r.Source.Block)
	} else {
		fmt.Fprintf(&b, "The file: %s %s, SHA-256 %s, read at %s.\n\n", r.Source.Kind, r.Source.Ref, r.Source.SHA256, r.Source.ReadAt)
	}

	b.WriteString("## Images\n\n")
	if len(r.Images) == 0 {
		b.WriteString("none\n\n")
	} else {
		b.WriteString("| Service | In the file | Tag read | Digest of the index | Platforms | Read at |\n|---|---|---|---|---|---|\n")
		for _, i := range r.Images {
			p := strings.Join(i.Platforms, ", ")
			if p == "" {
				p = "a single manifest, no platforms listed"
			}
			fmt.Fprintf(&b, "| %s | `%s` | %s | `%s` | %s | %s |\n", i.Service, i.In, i.Tag, i.Digest, p, i.ReadAt)
		}
		b.WriteString("\n")
	}
	notes := func(title string, ns []Note) {
		fmt.Fprintf(&b, "## %s\n\n", title)
		if len(ns) == 0 {
			b.WriteString("none\n\n")
			return
		}
		for _, n := range ns {
			where := ""
			switch {
			case n.Service != "" && n.Key != "":
				where = fmt.Sprintf("`%s` `%s`: ", n.Service, n.Key)
			case n.Service != "":
				where = fmt.Sprintf("`%s`: ", n.Service)
			case n.Key != "":
				where = fmt.Sprintf("`%s`: ", n.Key)
			}
			fmt.Fprintf(&b, "- %s%s\n", where, n.Text)
		}
		b.WriteString("\n")
	}
	notes("Mapped", r.Mapped)
	notes("Dropped", r.Dropped)
	notes("Refused", r.Refused)
	if len(r.Refused) > 0 {
		b.WriteString("Nothing was written.\n\n")
	}
	b.WriteString("## Questions\n\n")
	if len(r.Refused) > 0 {
		b.WriteString("Nothing was written, so no default was taken: these are what a draft of this file would ask.\n\n")
	}
	if len(r.Questions) == 0 {
		b.WriteString("none\n\n")
	}
	for _, q := range r.Questions {
		where := q.Key
		if q.Service != "" {
			where = q.Service + " " + q.Key
		}
		fmt.Fprintf(&b, "**%s** (%s) %s\n", q.ID, strings.TrimSpace(where), q.Text)
		if len(q.Options) > 0 {
			fmt.Fprintf(&b, "Options: %s. ", strings.Join(q.Options, "; "))
		}
		if q.Default != "" {
			fmt.Fprintf(&b, "Default taken: %s.", q.Default)
		}
		b.WriteString("\n\n")
	}
	if len(r.Written) > 0 || r.Diff != "" || len(r.Checks) > 0 {
		b.WriteString("## Written and checked\n\n")
		for _, w := range r.Written {
			fmt.Fprintf(&b, "- wrote %s\n", path.Clean(filepath.ToSlash(w)))
		}
		if r.Diff != "" {
			fmt.Fprintf(&b, "The app exists already: nothing was written. What the import would change:\n\n```diff\n%s\n```\n", r.Diff)
		}
		for _, c := range r.Checks {
			fmt.Fprintf(&b, "- check: %s\n", c)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
