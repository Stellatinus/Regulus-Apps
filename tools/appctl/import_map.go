package main

// The mapping of `appctl import`: the table of docs/app-import.md, one function
// per row. A Compose key that is in no row is a question or a refusal and is
// never dropped without a word. Nothing here reads the network except
// mapImage, which asks the registry, and nothing here runs or follows anything
// the file names. A secret's value is never copied: not into the draft, not into
// a question, not into the report. Only a SHA-256 of it is kept in memory, to
// notice that two variables hold the same secret.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Note is one line of the report: where it is (the service and the key, either
// may be empty) and what happened.
type Note struct {
	Service string `json:"service,omitempty"`
	Key     string `json:"key,omitempty"`
	Text    string `json:"text"`
}

// Question is what the importer could not know. Default is what the draft took.
type Question struct {
	ID      string   `json:"id"`
	Service string   `json:"service,omitempty"`
	Key     string   `json:"key,omitempty"`
	Text    string   `json:"text"`
	Options []string `json:"options,omitempty"`
	Default string   `json:"default,omitempty"`
}

// ImageEntry is one image of the report: what the file said, which tag the
// digest was read from, the digest of the index, its platforms and when.
type ImageEntry struct {
	Service   string   `json:"service"`
	In        string   `json:"in"`
	Tag       string   `json:"tag,omitempty"`
	Digest    string   `json:"digest,omitempty"`
	Pinned    string   `json:"pinned,omitempty"`
	MediaType string   `json:"media_type,omitempty"`
	Platforms []string `json:"platforms,omitempty"`
	ReadAt    string   `json:"read_at,omitempty"`
}

// qstr is a string the draft writes in double quotes (ports, volumes).
type qstr string

type volDecl struct{ name, role string }
type secretDecl struct {
	name   string
	length int
}

// mapper holds what the mapping has found so far.
type mapper struct {
	rep  *Report
	reg  Registry
	now  func() time.Time
	svcs map[string]bool // every service of the file
	// vols are the volumes of the draft's x-regulus, in order.
	vols        []volDecl
	volNames    map[string]bool
	named       map[string]string // a named volume of the file → its name in the draft
	declared    map[string]bool   // top-level volumes of the file
	nets        map[string]bool   // top-level networks of the file
	secrets     []secretDecl
	secNames    map[string]bool
	secByVal    map[string]string // sha256 of a secret's value → its name
	askedVol    map[string]bool
	askedSvc    map[string]bool
	comments    map[string][]string // a service → comments for the draft
	published   bool                // some port is published
	lan         bool                // some port is published on every address, so on the LAN
	limitsAsked  map[string]bool     // a service whose limits were asked
	candidates   []settingCandidate
	candidateIdx map[string]int // variable name → index in candidates
}

type settingCandidate struct {
	svc        string
	name       string
	hasDefault bool
	def        string
	isSecret   bool
}

func newMapper(rep *Report, reg Registry, now func() time.Time) *mapper {
	return &mapper{
		rep: rep, reg: reg, now: now,
		svcs: map[string]bool{}, volNames: map[string]bool{}, named: map[string]string{},
		declared: map[string]bool{}, nets: map[string]bool{}, secNames: map[string]bool{},
		secByVal: map[string]string{}, askedVol: map[string]bool{}, askedSvc: map[string]bool{}, limitsAsked: map[string]bool{},
		comments: map[string][]string{}, candidateIdx: map[string]int{},
	}
}

func (m *mapper) mapped(svc, key, text string) {
	m.rep.Mapped = append(m.rep.Mapped, Note{svc, key, text})
}
func (m *mapper) dropped(svc, key, text string) {
	m.rep.Dropped = append(m.rep.Dropped, Note{svc, key, text})
}
func (m *mapper) refuse(svc, key, text string) {
	m.rep.Refused = append(m.rep.Refused, Note{svc, key, text})
}
func (m *mapper) ask(svc, key, text string, options []string, def string) {
	m.rep.Questions = append(m.rep.Questions, Question{Service: svc, Key: key, Text: text, Options: options, Default: def})
}
func (m *mapper) comment(svc, text string) { m.comments[svc] = append(m.comments[svc], text) }

// ---- variables ----

type varRef struct {
	Name, Default string
	HasDefault    bool
}

// interpolate replaces the variables of a Compose string by their default (or
// by nothing) and lists them. "$$" is a literal dollar and stays as it is: the
// draft is Compose too, and writes it the same way. A form with more than a
// default (${V:?error}, ${V:+alt}) is an error: it is not guessed.
func interpolate(s string) (string, []varRef, error) {
	var out strings.Builder
	var vars []varRef
	for i := 0; i < len(s); {
		c := s[i]
		if c != '$' {
			out.WriteByte(c)
			i++
			continue
		}
		if i+1 < len(s) && s[i+1] == '$' {
			out.WriteString("$$")
			i += 2
			continue
		}
		if i+1 < len(s) && s[i+1] == '{' {
			end := strings.IndexByte(s[i:], '}')
			if end < 0 {
				return "", nil, fmt.Errorf("%q: an unclosed ${", s)
			}
			inner := s[i+2 : i+end]
			v, err := parseVarInner(inner)
			if err != nil {
				return "", nil, fmt.Errorf("%q: %v", s, err)
			}
			vars = append(vars, v)
			out.WriteString(v.Default)
			i += end + 1
			continue
		}
		j := i + 1
		for j < len(s) && (s[j] == '_' || s[j] >= 'A' && s[j] <= 'Z' || s[j] >= 'a' && s[j] <= 'z' || (j > i+1 && s[j] >= '0' && s[j] <= '9')) {
			j++
		}
		if j == i+1 {
			out.WriteByte(c)
			i++
			continue
		}
		vars = append(vars, varRef{Name: s[i+1 : j]})
		i = j
	}
	return out.String(), vars, nil
}

var varNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func parseVarInner(inner string) (varRef, error) {
	name := inner
	var v varRef
	for _, sep := range []string{":-", "-"} {
		if i := strings.Index(inner, sep); i > 0 {
			name, v.Default, v.HasDefault = inner[:i], inner[i+len(sep):], true
			break
		}
	}
	if !varNameRE.MatchString(name) {
		return v, fmt.Errorf("the variable form ${%s} is not one the importer reads (only ${V}, ${V:-default} and ${V-default})", inner)
	}
	v.Name = name
	return v, nil
}

// value copies a value of a kept key, replacing variables by their defaults and
// asking a "possible setting" question for each. A secret never goes through it.
func (m *mapper) value(svc, key string, v any) any {
	switch x := v.(type) {
	case string:
		out, vars, err := interpolate(x)
		if err != nil {
			m.refuse(svc, key, err.Error())
			return x
		}
		for _, r := range vars {
			m.settingCandidate(svc, key, r)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = m.value(svc, key, e)
		}
		return out
	case *omap:
		out := newOmap()
		for _, k := range x.keys {
			out.set(k, m.value(svc, key, x.m[k]))
		}
		return out
	}
	return v
}

func (m *mapper) addSettingCandidate(svc string, r varRef) {
	isSecret := secretNameRE.MatchString(r.Name)
	if idx, ok := m.candidateIdx[r.Name]; ok {
		if !m.candidates[idx].hasDefault && r.HasDefault && !isSecret {
			m.candidates[idx].hasDefault = true
			m.candidates[idx].def = r.Default
		}
		return
	}
	m.candidateIdx[r.Name] = len(m.candidates)
	m.candidates = append(m.candidates, settingCandidate{
		svc:        svc,
		name:       r.Name,
		hasDefault: r.HasDefault && !isSecret,
		def:        r.Default,
		isSecret:   isSecret,
	})
}

func (m *mapper) settingCandidate(svc, key string, r varRef) {
	m.addSettingCandidate(svc, r)
	def := "empty"
	if r.HasDefault {
		if secretNameRE.MatchString(r.Name) {
			def = "secret (not copied)"
		} else {
			def = fmt.Sprintf("%q", r.Default)
		}
	}
	m.ask(svc, key, fmt.Sprintf("Possible setting: the file uses the variable %s here (default %s). A draft settings.yaml was written with TODO labels and help.", r.Name, def), []string{"fixed value", "setting"}, "setting")
}

// ---- the top level ----

// dropTopLevel is the row "container_name, version (top level) ... dropped, and
// reported", with the x- keys of the upstream file.
func (m *mapper) dropTopLevel(key string) bool {
	switch {
	case key == "version":
		m.dropped("", key, "the obsolete Compose version key; Regulus accepts and ignores it")
	case key == "name":
		m.dropped("", key, "the Compose project name; the draft's name is the app id")
	case strings.HasPrefix(key, "x-"):
		m.dropped("", key, "an extension of the upstream file")
	default:
		return false
	}
	return true
}

// mapTopVolumes reads the top-level volumes: only a name (a null or empty body)
// is accepted, because a driver, a driver option or an external volume could
// reach a host path or a volume the app does not own.
func (m *mapper) mapTopVolumes(v any) {
	om, ok := v.(*omap)
	if !ok && v != nil {
		m.refuse("", "volumes", "the top-level volumes must be a mapping")
		return
	}
	if om == nil {
		return
	}
	for _, k := range om.keys {
		m.declared[k] = true
		switch b := om.m[k].(type) {
		case nil:
		case *omap:
			for _, bk := range b.keys {
				m.refuse("", "volumes."+k+"."+bk, "a volume with options is not accepted: Regulus creates and owns the volumes")
			}
		default:
			m.refuse("", "volumes."+k, "the body of a volume must be empty")
		}
	}
}

// refuseNetworks is the row "networks with driver, external, ipam: refused",
// and also its quiet exception: `external: false` is what Compose does anyway,
// so it is dropped and reported, and the network stays (a name only).
func (m *mapper) refuseNetworks(v any) *omap {
	out := newOmap()
	om, ok := v.(*omap)
	if !ok && v != nil {
		m.refuse("", "networks", "the top-level networks must be a mapping")
		return out
	}
	if om == nil {
		return out
	}
	for _, k := range om.keys {
		m.nets[k] = true
		body := newOmap()
		switch b := om.m[k].(type) {
		case nil:
		case *omap:
			for _, bk := range b.keys {
				if bk == "external" && b.m[bk] == false {
					m.dropped("", "networks."+k+".external", "external: false is the Compose default")
					continue
				}
				m.refuse("", "networks."+k+"."+bk, "a network with this key is not accepted: networks between apps are made by Regulus (Regulus#744)")
			}
		default:
			m.refuse("", "networks."+k, "the body of a network must be empty")
		}
		out.set(k, body)
	}
	return out
}

// ---- the rows of a service ----

var keptKeys = map[string]bool{
	"command": true, "entrypoint": true, "working_dir": true, "init": true, "stop_signal": true,
	"stop_grace_period": true, "read_only": true, "tmpfs": true, "labels": true, "hostname": true,
	"extra_hosts": true, "dns": true, "ulimits": true, "logging": true, "platform": true, "pull_policy": true,
}

// mapKept is the row "command, entrypoint, working_dir, ... kept as written".
func (m *mapper) mapKept(svc, key string, v any, out *omap) {
	out.set(key, m.value(svc, key, v))
	m.mapped(svc, key, "kept as written")
}

// mapRestartHealthcheck is the row "restart, healthcheck": kept, and a missing
// restart becomes unless-stopped (done by finishRestart, once the keys are read).
func (m *mapper) mapRestartHealthcheck(svc, key string, v any, out *omap) {
	out.set(key, m.value(svc, key, v))
	m.mapped(svc, key, "kept as written")
}

// finishRestart adds the restart policy the file did not name.
func (m *mapper) finishRestart(svc string, out *omap) {
	if !out.has("restart") {
		out.set("restart", "unless-stopped")
		m.mapped(svc, "restart", "the file has none: unless-stopped was added")
	}
}

var userPlaceholderRE = regexp.MustCompile(`^(?:\$\{[^}]*\}|\$[A-Za-z_]\w*|[A-Z_][A-Z0-9_]*)(?::(?:\$\{[^}]*\}|\$[A-Za-z_]\w*|[A-Z_][A-Z0-9_]*))?$`)

// mapUser is the row "user": always Regulus' own user. A placeholder is only
// reported as a question; a fixed user is asked, because a fixed uid may own
// files in the image.
func (m *mapper) mapUser(svc string, v any, out *omap) {
	out.set("user", qstr("{{ app.uid }}:{{ app.gid }}"))
	m.mapped(svc, "user", "became {{ app.uid }}:{{ app.gid }}")
	s := fmt.Sprint(v)
	if userPlaceholderRE.MatchString(s) {
		m.ask(svc, "user", "The image runs as root by default and the file asks for a user (a placeholder, "+s+"). Regulus gives the app its own user and owns the volumes with it. Check that the program works as a non-root user.", []string{"the app's own user", "keep as written"}, "the app's own user")
		return
	}
	m.ask(svc, "user", fmt.Sprintf("The file names a fixed user (%s). A fixed uid may own files in the image; the draft uses the app's own user instead.", s), []string{"the app's own user", "keep " + s}, "the app's own user")
}

// mapPorts is the row "ports": kept, and each published host port is asked.
func (m *mapper) mapPorts(svc string, v any, out *omap) {
	list, ok := v.([]any)
	if !ok {
		m.refuse(svc, "ports", "ports must be a list")
		return
	}
	var res []any
	for _, e := range list {
		switch p := e.(type) {
		case int:
			res = append(res, p)
			m.mapped(svc, "ports", fmt.Sprintf("kept: container port %d, no host port", p))
		case string:
			s := m.value(svc, "ports", p).(string)
			host, bind, note := splitShortPort(s)
			res = append(res, qstr(s))
			m.mapped(svc, "ports", "kept: "+s+note)
			if host != "" {
				m.askPort(svc, s, host, bind)
			}
		case *omap:
			ok := true
			for _, k := range p.keys {
				switch k {
				case "target", "published", "protocol", "host_ip":
				default:
					m.refuse(svc, "ports."+k, "this key of a long port is not accepted (only target, published, protocol and host_ip)")
					ok = false
				}
			}
			if !ok {
				continue
			}
			np := newOmap()
			for _, k := range p.keys {
				np.set(k, m.value(svc, "ports."+k, p.m[k]))
			}
			res = append(res, np)
			pub := ""
			if x, has := p.m["published"]; has {
				pub = fmt.Sprint(x)
			}
			bind := ""
			if x, has := p.m["host_ip"]; has {
				bind = fmt.Sprint(x)
			}
			m.mapped(svc, "ports", fmt.Sprintf("kept: long port to container port %v", p.m["target"]))
			if pub != "" {
				m.askPort(svc, fmt.Sprintf("%s:%v", pub, p.m["target"]), pub, bind)
			}
		default:
			m.refuse(svc, "ports", "a port that is not a string, a number or a mapping")
		}
	}
	out.set("ports", res)
}

// isLoopback is true for a bind address that only the machine itself reaches.
func isLoopback(bind string) bool {
	b := strings.Trim(bind, "[]")
	return b == "127.0.0.1" || b == "::1" || b == "localhost"
}

// splitShortPort returns the host port (without a range's end), the bind
// address and a note for the report.
func splitShortPort(s string) (host, bind, note string) {
	core := s
	if i := strings.LastIndexByte(core, '/'); i >= 0 {
		core = core[:i]
	}
	parts := strings.Split(core, ":")
	switch len(parts) {
	case 2:
		host = parts[0]
	case 3:
		bind, host = parts[0], parts[1]
	}
	if bind != "" {
		note = " (bound to " + bind + ")"
	}
	return host, bind, note
}

func (m *mapper) askPort(svc, port, host, bind string) {
	m.published = true
	if !isLoopback(bind) {
		m.lan = true
	}
	text := fmt.Sprintf("Host port of %s: the upstream host port %s is kept; it may be taken by another app, or the machine's service (Regulus#745).", port, host)
	if n, err := strconv.Atoi(strings.SplitN(host, "-", 2)[0]); err == nil && n < 1024 {
		text += " It is below 1024: a non-root user cannot bind it unless the runtime allows it (Regulus#745)."
	}
	if bind != "" {
		text += " The bind address " + bind + " is kept."
	}
	m.ask(svc, "ports", text, []string{"keep " + host, "another port"}, "keep "+host)
}

// bindSource reports whether a volume source is a path (a bind mount) and not a
// named volume.
func bindSource(src string) bool {
	return strings.HasPrefix(src, "/") || strings.HasPrefix(src, ".") || strings.HasPrefix(src, "~") || strings.Contains(src, "/")
}

// mapNamedVolume is the row "named volume": a volume of the draft, whose role is
// asked once (the default is data: losing data is worse than backing up a cache).
func (m *mapper) mapNamedVolume(svc, name, target, opts string) (string, bool) {
	if !m.declared[name] {
		m.refuse(svc, "volumes", fmt.Sprintf("the volume %q is not declared under the top-level volumes", name))
		return "", false
	}
	vn := m.named[name]
	if vn == "" {
		vn = m.addVolume(sanitizeName(name))
		m.named[name] = vn
	}
	m.mapped(svc, "volumes", fmt.Sprintf("named volume %s at %s became {{ volume.%s }}", name, target, vn))
	m.askRole(svc, vn, name)
	return volumeString(vn, target, opts), true
}

func (m *mapper) askRole(svc, vn, from string) {
	if m.askedVol[vn] {
		return
	}
	m.askedVol[vn] = true
	m.ask(svc, "x-regulus.volumes."+vn, fmt.Sprintf("Role of the volume %s (from %s): configuration and data are backed up, a cache is not. The default is data: losing data is worse than backing up a cache.", vn, from), []string{"configuration", "data", "cache"}, "data")
}

func volumeString(vn, target, opts string) string {
	s := "{{ volume." + vn + " }}:" + target
	if opts != "" {
		s += ":" + opts
	}
	return s
}

// addVolume declares a volume of the draft with the role data, under a name
// that is not taken.
func (m *mapper) addVolume(name string) string {
	base, n := name, 2
	for m.volNames[name] {
		name = fmt.Sprintf("%s-%d", base, n)
		n++
	}
	m.volNames[name] = true
	m.vols = append(m.vols, volDecl{name: name, role: "data"})
	return name
}

var nameCleanRE = regexp.MustCompile(`[^a-z0-9_-]+`)

func sanitizeName(s string) string {
	s = nameCleanRE.ReplaceAllString(strings.ToLower(s), "-")
	s = strings.Trim(s, "-_")
	if s == "" {
		return "data"
	}
	return s
}

// bindVolumeName names the volume made for a bind mount: the last part of its
// source, or the part before it when that is the service's own name (so
// /var/cache/ntfy and /etc/ntfy of the service ntfy become cache and etc).
func bindVolumeName(svc, src, target string) string {
	var parts []string
	for _, p := range strings.Split(src, "/") {
		if p != "" && p != "." && p != ".." && p != "~" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		for _, p := range strings.Split(target, "/") {
			if p != "" {
				parts = append(parts, p)
			}
		}
	}
	if len(parts) == 0 {
		return "data"
	}
	last := parts[len(parts)-1]
	if len(parts) > 1 && strings.EqualFold(last, svc) {
		last = parts[len(parts)-2]
	}
	return sanitizeName(last)
}

// refuseHostMount is the row "bind mount of docker.sock, /var/run, /run, /proc,
// /sys, /dev: refused". It returns the reason, or "".
func refuseHostMount(src string) string {
	l := strings.ToLower(src)
	for _, s := range []string{"docker.sock", "podman.sock", "containerd.sock", "crio.sock"} {
		if strings.Contains(l, s) {
			return "the container runtime's socket is never given to an app"
		}
	}
	clean := strings.TrimRight(l, "/")
	for _, d := range []string{"/var/run", "/run", "/proc", "/sys", "/dev"} {
		if clean == d || strings.HasPrefix(clean, d+"/") {
			return d + " is the machine's own, never given to an app"
		}
	}
	return ""
}

// mapBindMount is the row "bind mount": a volume made for it, and two questions:
// is this a directory of the app's own or of the machine, and its role. A
// directory of the machine is a resource, which Regulus does not accept yet
// (Regulus#739): the draft says so and writes a volume.
func (m *mapper) mapBindMount(svc, src, target, opts string) (string, bool) {
	if why := refuseHostMount(src); why != "" {
		m.refuse(svc, "volumes", fmt.Sprintf("the bind mount of %s: %s", src, why))
		return "", false
	}
	if src == "/etc/localtime" || src == "/etc/timezone" {
		m.dropped(svc, "volumes", fmt.Sprintf("the bind mount of %s (the machine's time zone)", src))
		m.ask(svc, "volumes", fmt.Sprintf("The file mounts %s to give the container the machine's time zone. A file of the machine cannot be mounted (Regulus#739); the mount was left out.", src), []string{"set TZ as a fixed value", "set TZ as a setting (#17)", "leave UTC"}, "leave UTC")
		return "", false
	}
	vn := m.addVolume(bindVolumeName(svc, src, target))
	m.mapped(svc, "volumes", fmt.Sprintf("bind mount %s at %s became {{ volume.%s }}", src, target, vn))
	m.ask(svc, "volumes", fmt.Sprintf("Is %s a directory of the app's own, or of the machine (a media library, say)? The first is a volume. A directory of the machine is a resource, which Regulus does not accept yet (Regulus#739); the draft writes a volume either way.", src), []string{"the app's own (volume)", "of the machine (resource, not accepted yet)"}, "the app's own (volume)")
	m.askRole(svc, vn, src)
	return volumeString(vn, target, opts), true
}

// mapVolumes reads every entry of a service's volumes and sends it to the row it
// belongs to.
func (m *mapper) mapVolumes(svc string, v any, out *omap) {
	list, ok := v.([]any)
	if !ok {
		m.refuse(svc, "volumes", "volumes must be a list")
		return
	}
	var res []any
	var tmpfs []any
	for _, e := range list {
		src, target, opts, kind, good := m.volumeEntry(svc, e)
		if !good {
			continue
		}
		if kind == "tmpfs" {
			tmpfs = append(tmpfs, target)
			m.mapped(svc, "volumes", "tmpfs mount at "+target+" became an entry of tmpfs")
			continue
		}
		var s string
		var made bool
		if bindSource(src) || kind == "bind" {
			s, made = m.mapBindMount(svc, src, target, opts)
		} else {
			s, made = m.mapNamedVolume(svc, src, target, opts)
		}
		if made {
			res = append(res, qstr(s))
		}
	}
	if len(res) > 0 {
		out.set("volumes", res)
	}
	if len(tmpfs) > 0 {
		var all []any
		if old, ok := out.get("tmpfs"); ok {
			all, _ = old.([]any)
		}
		out.set("tmpfs", append(all, tmpfs...))
	}
}

// volumeEntry reads the short and the long syntax of a volume into its parts.
func (m *mapper) volumeEntry(svc string, e any) (src, target, opts, kind string, ok bool) {
	switch x := e.(type) {
	case string:
		s, vars, err := interpolate(x)
		if err != nil {
			m.refuse(svc, "volumes", err.Error())
			return
		}
		for _, r := range vars {
			m.settingCandidate(svc, "volumes", r)
		}
		parts := strings.Split(s, ":")
		if len(parts) < 2 || len(parts) > 3 {
			m.refuse(svc, "volumes", fmt.Sprintf("%q is not source:target[:mode] (an anonymous volume is not accepted: name it)", x))
			return
		}
		src, target = parts[0], parts[1]
		if len(parts) == 3 {
			opts, ok = m.mountOptions(svc, parts[2])
			if !ok {
				return
			}
		}
	case *omap:
		for _, k := range x.keys {
			switch k {
			case "type", "source", "target", "read_only":
			default:
				m.refuse(svc, "volumes."+k, "this key of a long volume is not accepted (only type, source, target and read_only)")
				return
			}
		}
		kind, _ = x.m["type"].(string)
		switch kind {
		case "volume", "bind", "tmpfs":
		default:
			m.refuse(svc, "volumes.type", fmt.Sprintf("the mount type %q is not accepted", kind))
			return
		}
		src, _ = x.m["source"].(string)
		src, _, _ = interpolate(src)
		target, _ = x.m["target"].(string)
		if ro, _ := x.m["read_only"].(bool); ro {
			opts = "ro"
		}
		if kind == "tmpfs" {
			ok = strings.HasPrefix(target, "/")
			if !ok {
				m.refuse(svc, "volumes", "the target of a mount must be an absolute path")
			}
			return
		}
	default:
		m.refuse(svc, "volumes", "a volume that is not a string or a mapping")
		return
	}
	if src == "" || !strings.HasPrefix(target, "/") {
		m.refuse(svc, "volumes", fmt.Sprintf("the mount %q has no source, or its target is not an absolute path", src+":"+target))
		return "", "", "", "", false
	}
	return src, target, opts, kind, true
}

func (m *mapper) mountOptions(svc, s string) (string, bool) {
	var keep []string
	for _, o := range strings.Split(s, ",") {
		switch o {
		case "ro", "rw":
			keep = append(keep, o)
		default:
			m.refuse(svc, "volumes", fmt.Sprintf("the mount option %q is not accepted (only ro and rw)", o))
			return "", false
		}
	}
	return strings.Join(keep, ","), true
}

// envEntry is one variable of an environment, in either of its two forms.
type envEntry struct {
	key    string
	val    any
	hasVal bool // false: passed from the machine's environment
}

func envEntries(v any) ([]envEntry, error) {
	var out []envEntry
	switch e := v.(type) {
	case *omap:
		for _, k := range e.keys {
			val := e.m[k]
			out = append(out, envEntry{key: k, val: val, hasVal: val != nil})
		}
	case []any:
		for _, x := range e {
			s, ok := x.(string)
			if !ok {
				return nil, fmt.Errorf("an entry of environment is not a string: %v", x)
			}
			k, val, has := strings.Cut(s, "=")
			out = append(out, envEntry{key: k, val: val, hasVal: has})
		}
	default:
		return nil, fmt.Errorf("environment must be a mapping or a list")
	}
	return out, nil
}

var secretNameRE = regexp.MustCompile(`(?i)(PASSWORD|PASSWD|SECRET|TOKEN|API_?KEY|PRIVATE_?KEY|CREDENTIAL)`)

// mapEnvironment sends each variable to the row it belongs to: a secret, a
// variable of the machine, or a fixed value.
func (m *mapper) mapEnvironment(svc string, v any, out *omap) {
	entries, err := envEntries(v)
	if err != nil {
		m.refuse(svc, "environment", err.Error())
		return
	}
	env := newOmap()
	for _, e := range entries {
		key := "environment." + e.key
		switch {
		case !e.hasVal:
			m.addSettingCandidate(svc, varRef{Name: e.key})
			m.ask(svc, key, fmt.Sprintf("Possible setting: the file passes %s from the machine's environment, with no value. A draft settings.yaml entry was written for it.", e.key), []string{"leave out", "setting"}, "setting")
			m.mapped(svc, key, "no value in the file: left out (see the question)")
		case secretNameRE.MatchString(e.key) && fmt.Sprint(e.val) != "":
			m.mapEnvSecret(svc, e, env)
		default:
			if s, ok := e.val.(string); ok && hasVariable(s) {
				m.mapEnvVariable(svc, e, env)
			} else {
				m.mapEnvFixed(svc, e, env)
			}
		}
	}
	if len(env.keys) > 0 {
		out.set("environment", env)
	}
}

func hasVariable(s string) bool {
	_, vars, err := interpolate(s)
	return err != nil || len(vars) > 0
}

// mapEnvFixed is the row "environment → a fixed value": kept, as a map.
func (m *mapper) mapEnvFixed(svc string, e envEntry, env *omap) {
	env.set(e.key, e.val)
	m.mapped(svc, "environment."+e.key, "kept as a fixed value")
}

// mapEnvVariable is the row "environment with ${VAR}": the default (or empty) as
// a fixed value, and a "possible setting" question.
func (m *mapper) mapEnvVariable(svc string, e envEntry, env *omap) {
	s := e.val.(string)
	out, vars, err := interpolate(s)
	if err != nil {
		m.refuse(svc, "environment."+e.key, err.Error())
		return
	}
	for _, r := range vars {
		m.settingCandidate(svc, "environment."+e.key, r)
	}
	env.set(e.key, out)
	m.mapped(svc, "environment."+e.key, "the default of the variable was written as a fixed value")
}

// mapEnvSecret is the row "environment with a name that looks like a secret":
// {{ secret.<name> }}, a generated secret in x-regulus, and a question. The
// value is not copied anywhere. Two variables with the same value become one
// secret (a database password the program and the database must share).
func (m *mapper) mapEnvSecret(svc string, e envEntry, env *omap) {
	key := "environment." + e.key
	if strings.HasSuffix(strings.ToUpper(e.key), "_FILE") {
		m.refuse(svc, key, "a secret read from a file: Regulus has no way to give the container that file")
		return
	}
	raw := fmt.Sprint(e.val)
	var name string
	shared := false
	if hasVariable(raw) {
		name = m.addSecret(e.key) // a variable of the machine: never shared by value
	} else {
		sum := sha256.Sum256([]byte(raw))
		fp := hex.EncodeToString(sum[:])
		if n, ok := m.secByVal[fp]; ok {
			name, shared = n, true
		} else {
			name = m.addSecret(e.key)
			m.secByVal[fp] = name
		}
	}
	env.set(e.key, qstr("{{ secret."+name+" }}"))
	if shared {
		m.mapped(svc, key, fmt.Sprintf("looks like a secret and holds the same value as another variable: became {{ secret.%s }}, shared (the value was not copied)", name))
		return
	}
	m.mapped(svc, key, fmt.Sprintf("looks like a secret: became {{ secret.%s }}, generated (the value was not copied)", name))
	m.ask(svc, key, fmt.Sprintf("Secret %s: generated by Regulus or typed by the administrator? A typed secret is not accepted by Regulus yet (Regulus#760). The value in the file was not copied.", name), []string{"generated", "typed (not accepted yet)"}, "generated")
}

func (m *mapper) addSecret(envName string) string {
	base := strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(envName), "_"), "_")
	if base == "" {
		base = "secret"
	}
	name, n := base, 2
	for m.secNames[name] {
		name = fmt.Sprintf("%s_%d", base, n)
		n++
	}
	m.secNames[name] = true
	m.secrets = append(m.secrets, secretDecl{name: name, length: 32})
	return name
}

// mapLinks is the row "depends_on, networks (a name only), profiles, expose":
// kept. depends_on on a service that is not in the file is refused; so is a
// network option and a network the file does not declare; profiles are asked.
func (m *mapper) mapLinks(svc, key string, v any, out *omap) {
	switch key {
	case "depends_on":
		var names []string
		switch d := v.(type) {
		case []any:
			for _, x := range d {
				names = append(names, fmt.Sprint(x))
			}
		case *omap:
			names = d.keys
			for _, n := range d.keys {
				if b, ok := d.m[n].(*omap); ok {
					for _, bk := range b.keys {
						switch bk {
						case "condition", "required", "restart":
						default:
							m.refuse(svc, "depends_on."+n+"."+bk, "this key of depends_on is not accepted")
						}
					}
				}
			}
		default:
			m.refuse(svc, key, "depends_on must be a list or a mapping")
			return
		}
		for _, n := range names {
			if !m.svcs[n] {
				m.refuse(svc, key, fmt.Sprintf("depends_on names %q, which is not a service of the file", n))
			}
		}
	case "networks":
		var names []string
		switch d := v.(type) {
		case []any:
			for _, x := range d {
				names = append(names, fmt.Sprint(x))
			}
		case *omap:
			names = d.keys
			for _, n := range d.keys {
				switch b := d.m[n].(type) {
				case nil:
				case *omap:
					for _, bk := range b.keys {
						m.refuse(svc, "networks."+n+"."+bk, "this network option is not accepted: a network is a name only")
					}
				default:
					m.refuse(svc, "networks."+n, "a network is a name only")
				}
			}
		default:
			m.refuse(svc, key, "networks must be a list or a mapping")
			return
		}
		for _, n := range names {
			if n != "default" && !m.nets[n] {
				m.refuse(svc, key, fmt.Sprintf("the network %q is not declared under the top-level networks", n))
			}
		}
	case "profiles":
		if !m.askedSvc[svc] {
			m.askedSvc[svc] = true
			m.ask(svc, "profiles", fmt.Sprintf("The service %s has profiles: is it part of the app, or optional?", svc), []string{"part of the app", "leave it out"}, "part of the app")
		}
	}
	out.set(key, m.value(svc, key, v))
	m.mapped(svc, key, "kept as written")
}

// mapDeployLimits is the row "deploy.resources.limits": not written (Regulus
// refuses limits today, Regulus#760); the numbers go into a comment, and a
// question is asked. Anything else under deploy is refused.
func (m *mapper) mapDeployLimits(svc string, v any) {
	d, ok := v.(*omap)
	if !ok {
		m.refuse(svc, "deploy", "deploy must be a mapping")
		return
	}
	var nums []string
	for _, k := range d.keys {
		res, isMap := d.m[k].(*omap)
		if k != "resources" || !isMap {
			m.refuse(svc, "deploy."+k, "only deploy.resources.limits is read; orchestrator settings are not used")
			continue
		}
		for _, rk := range res.keys {
			lim, isMap := res.m[rk].(*omap)
			if rk != "limits" || !isMap {
				m.refuse(svc, "deploy.resources."+rk, "only deploy.resources.limits is read")
				continue
			}
			for _, lk := range lim.keys {
				switch lk {
				case "cpus", "memory", "pids":
					nums = append(nums, fmt.Sprintf("%s %v", lk, lim.m[lk]))
				default:
					m.refuse(svc, "deploy.resources.limits."+lk, "this limit is not read (only cpus, memory and pids)")
				}
			}
		}
	}
	if len(nums) == 0 {
		return
	}
	m.comment(svc, "limits in the upstream file: "+strings.Join(nums, ", ")+" (not written: Regulus refuses limits today, Regulus#760)")
	m.mapped(svc, "deploy.resources.limits", "not written; the numbers are in a comment ("+strings.Join(nums, ", ")+")")
	m.ask(svc, "deploy.resources.limits", "The file limits the service ("+strings.Join(nums, ", ")+"). Regulus does not accept limits yet (Regulus#760): which limits should the app declare when it does?", []string{"as upstream", "other"}, "as upstream")
}

// mapFlag is the row "tty, stdin_open": kept when it is a boolean. They change
// how a program reads its input and cost nothing; a value that is not true or
// false is refused rather than guessed.
func (m *mapper) mapFlag(svc, key string, v any, out *omap) {
	b, ok := v.(bool)
	if !ok {
		m.refuse(svc, key, key+" must be true or false")
		return
	}
	out.set(key, b)
	m.mapped(svc, key, "kept as written")
}

var memSizeRE = regexp.MustCompile(`(?i)^\d+(\.\d+)?\s*(b|k|kb|kib|m|mb|mib|g|gb|gib)?$`)

// mapLimitKey is the row "mem_limit, mem_reservation, cpus, pids_limit": kept
// when the value has the shape Compose reads (a size, a positive number, a
// positive count or -1), and asked once per service, because a limit that
// suits the upstream author's machine may not suit the administrator's.
func (m *mapper) mapLimitKey(svc, key string, v any, out *omap) {
	ok := false
	switch key {
	case "mem_limit", "mem_reservation":
		switch x := v.(type) {
		case int:
			ok = x > 0
		case string:
			ok = memSizeRE.MatchString(strings.TrimSpace(x)) && !strings.HasPrefix(strings.TrimSpace(x), "0")
		}
	case "cpus":
		switch x := v.(type) {
		case int:
			ok = x > 0
		case float64:
			ok = x > 0
		case string:
			f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
			ok = err == nil && f > 0
		}
	case "pids_limit":
		x, isInt := v.(int)
		ok = isInt && (x > 0 || x == -1)
	}
	if !ok {
		m.refuse(svc, key, "the value is not one Compose reads for "+key+" (a size such as 512m, a positive number of cpus, a positive count of processes or -1)")
		return
	}
	out.set(key, v)
	m.mapped(svc, key, fmt.Sprintf("kept as written (%v)", v))
	if !m.limitsAsked[svc] {
		m.limitsAsked[svc] = true
		m.ask(svc, key, "The file limits the service ("+key+" "+fmt.Sprint(v)+", and perhaps more). The limits are kept as written: are they right for the machines that will run the app?", []string{"as upstream", "remove", "other"}, "as upstream")
	}
}

// mapCaps is the row "cap_add NET_BIND_SERVICE; cap_drop, security_opt
// no-new-privileges": kept. Any other capability or security option is refused.
func (m *mapper) mapCaps(svc, key string, v any, out *omap) {
	list, ok := v.([]any)
	if !ok {
		m.refuse(svc, key, key+" must be a list")
		return
	}
	good := true
	for _, x := range list {
		s := fmt.Sprint(x)
		switch key {
		case "cap_add":
			if strings.TrimPrefix(strings.ToUpper(s), "CAP_") != "NET_BIND_SERVICE" {
				m.refuse(svc, key, fmt.Sprintf("the capability %s is refused (only NET_BIND_SERVICE is allowed)", s))
				good = false
			}
		case "security_opt":
			if s != "no-new-privileges" && s != "no-new-privileges:true" {
				m.refuse(svc, key, fmt.Sprintf("the security option %q is refused (only no-new-privileges)", s))
				good = false
			}
		}
	}
	if good {
		out.set(key, v)
		m.mapped(svc, key, "kept as written")
	}
}

// dropContainerName is the row "container_name: dropped, and reported".
func (m *mapper) dropContainerName(svc string, v any) {
	m.dropped(svc, "container_name", fmt.Sprintf("%v: Regulus chooses the names of the containers", v))
}

// refusedServiceKeys is the row of keys that are refused, each with its reason.
var refusedServiceKeys = map[string]string{
	"privileged":    "privileged mode gives the container the whole machine",
	"devices":       "a device is a declared resource, not a line in a file",
	"pid":           "the host's process namespace is not shared",
	"ipc":           "the host's IPC namespace is not shared",
	"uts":           "the host's UTS namespace is not shared",
	"userns_mode":   "user namespaces are chosen by Regulus",
	"cgroup":        "cgroups are managed by Regulus",
	"cgroup_parent": "cgroups are managed by Regulus",
	"sysctls":       "kernel settings are not changed by an app",
	"runtime":       "the runtime is chosen by Regulus",
	"group_add":     "groups of the host are not added",
	"volumes_from":  "volumes are shared by declaring them",
	"configs":       "host files are not mounted",
	"secrets":       "secrets are declared in x-regulus and never written in the file",
	"env_file":      "a file the importer would have to fetch and trust is never followed",
	"extends":       "a file the importer would have to fetch and trust is never followed",
}

// refuseKey is the row "privileged, devices, network_mode host|service:..., pid,
// ...: refused". privileged: false is the default and is only dropped and
// reported; network_mode: none is kept (Regulus accepts it).
func (m *mapper) refuseKey(svc, key string, v any, out *omap) {
	if key == "network_mode" {
		if s, _ := v.(string); s == "none" {
			out.set(key, v)
			m.mapped(svc, key, "kept: none keeps the container off the network")
			return
		}
		m.refuse(svc, key, fmt.Sprintf("network_mode %v is refused: host and shared network modes bypass the firewall", v))
		return
	}
	if key == "privileged" && v == false {
		m.dropped(svc, key, "privileged: false is the default")
		return
	}
	m.refuse(svc, key, refusedServiceKeys[key])
}

// refuseBuild is the row "build: refused".
func (m *mapper) refuseBuild(svc string) {
	m.refuse(svc, "build", "an app uses a published image; a build runs code from the file")
}

// dropExtension is the row "x-... keys: dropped, and reported".
func (m *mapper) dropExtension(svc, key string) {
	m.dropped(svc, key, "an extension of the upstream file")
}

// refuseUnknown is the row "any other key: refused, naming it".
func (m *mapper) refuseUnknown(svc, key string) {
	m.refuse(svc, key, "this key is not in the mapping table: a new Compose key must never let something through by being new")
}

// mapService maps every key of a service except the image (see mapImage).
func (m *mapper) mapService(svc string, in *omap) *omap {
	out := newOmap()
	for _, k := range in.keys {
		v := in.m[k]
		switch {
		case k == "image":
			out.set("image", "") // filled in by mapImage, in the file's order
		case k == "build":
			m.refuseBuild(svc)
		case keptKeys[k]:
			m.mapKept(svc, k, v, out)
		case k == "restart" || k == "healthcheck":
			m.mapRestartHealthcheck(svc, k, v, out)
		case k == "user":
			m.mapUser(svc, v, out)
		case k == "ports":
			m.mapPorts(svc, v, out)
		case k == "volumes":
			m.mapVolumes(svc, v, out)
		case k == "environment":
			m.mapEnvironment(svc, v, out)
		case k == "depends_on" || k == "networks" || k == "profiles" || k == "expose":
			m.mapLinks(svc, k, v, out)
		case k == "deploy":
			m.mapDeployLimits(svc, v)
		case k == "tty" || k == "stdin_open":
			m.mapFlag(svc, k, v, out)
		case k == "mem_limit" || k == "mem_reservation" || k == "cpus" || k == "pids_limit":
			m.mapLimitKey(svc, k, v, out)
		case k == "cap_add" || k == "cap_drop" || k == "security_opt":
			m.mapCaps(svc, k, v, out)
		case k == "container_name":
			m.dropContainerName(svc, v)
		case k == "network_mode" || refusedServiceKeys[k] != "" || k == "privileged":
			m.refuseKey(svc, k, v, out)
		case strings.HasPrefix(k, "x-"):
			m.dropExtension(svc, k)
		default:
			m.refuseUnknown(svc, k)
		}
	}
	if !in.has("image") {
		m.refuse(svc, "image", "the service has no image")
	}
	m.finishRestart(svc, out)
	return out
}

// ---- the image ----

var semverTagRE = regexp.MustCompile(`^(v?)(\d+)(?:\.(\d+))?(?:\.(\d+))?(-.*)?$`)

type semTag struct {
	tag, v, suffix string
	n              [3]int
	parts          int // how many of the numbers the tag has: 1, 2 or 3
}

func parseSemTag(t string) (semTag, bool) {
	m := semverTagRE.FindStringSubmatch(t)
	if m == nil {
		return semTag{}, false
	}
	s := semTag{tag: t, v: m[1], suffix: m[5]}
	for i := 0; i < 3; i++ {
		if m[2+i] == "" {
			continue
		}
		n, err := strconv.Atoi(m[2+i])
		if err != nil {
			return semTag{}, false
		}
		s.n[i], s.parts = n, s.parts+1
	}
	return s, true
}

// chooseTag decides which tag the digest is read from. A tag that names a whole
// version (three numbers: 1.34.3, v2.38.3, 17.2.1-alpine) is kept and not asked.
// No tag, latest, or a floating tag (2, stable, 14, 14.19, 14-alpine) is asked,
// and the highest version is proposed: among the tags that start with the file's
// numbers and end with its suffix (so postgres:14 proposes a 14.x and never a new
// major), or among all of them for no tag, latest and a word. Tags with fewer
// than two numbers (a bare major) are never proposed, and at the same version the
// tag with more numbers wins. It returns the file's own tag when nothing can be
// proposed; ask is true whenever the file did not pin a whole version.
func chooseTag(fileTag string, tags []string) (chosen string, ask bool) {
	file, isVersion := parseSemTag(fileTag)
	if isVersion && file.parts == 3 {
		return fileTag, false
	}
	var best *semTag
	for _, t := range tags {
		c, ok := parseSemTag(t)
		if !ok || c.parts < 2 || c.parts < file.parts {
			continue
		}
		if isVersion {
			if c.suffix != file.suffix || c.v != file.v {
				continue
			}
			match := true
			for i := 0; i < file.parts; i++ {
				match = match && c.n[i] == file.n[i]
			}
			if !match {
				continue
			}
		} else if c.suffix != "" {
			continue
		}
		if best == nil || semLess(*best, c) {
			cc := c
			best = &cc
		}
	}
	if best == nil {
		return fileTag, true
	}
	return best.tag, true
}

func semLess(a, b semTag) bool {
	for i := 0; i < 3; i++ {
		if a.n[i] != b.n[i] {
			return a.n[i] < b.n[i]
		}
	}
	if a.parts != b.parts {
		return a.parts < b.parts
	}
	return a.v != "" && b.v == "" // the same version with and without a v: prefer the plain one
}

// mapImage is the row "image": name@sha256:<digest of the index>. The tag, the
// time and the platforms are in the report. A digest already in the file is kept
// and checked. Another registry than the four is refused.
func (m *mapper) mapImage(ctx context.Context, svc string, v any, out *omap) {
	s, ok := v.(string)
	if !ok {
		m.refuse(svc, "image", "the image must be a string")
		return
	}
	if strings.Contains(s, "$") {
		m.refuse(svc, "image", "the image is built from a variable: the importer pins a name it can read")
		return
	}
	ref, err := parseImageRef(s)
	if err != nil {
		m.refuse(svc, "image", err.Error())
		return
	}
	if !supportedRegistry(ref.Registry) {
		m.refuse(svc, "image", fmt.Sprintf("%s is not a registry the importer reads (Docker Hub, ghcr.io, lscr.io, quay.io): not guessed", ref.Registry))
		return
	}
	entry := ImageEntry{Service: svc, In: s, Tag: ref.Tag}
	if ref.Digest != "" {
		res, err := m.reg.Resolve(ctx, ref, ref.Digest)
		if err != nil {
			m.refuse(svc, "image", fmt.Sprintf("the digest in the file could not be checked: %v", err))
			return
		}
		if res.Digest != ref.Digest {
			m.refuse(svc, "image", fmt.Sprintf("the registry answered %s for the digest %s", res.Digest, ref.Digest))
			return
		}
		entry.Digest, entry.MediaType, entry.Platforms, entry.ReadAt = res.Digest, res.MediaType, res.Platforms, m.now().UTC().Format(time.RFC3339)
		entry.Pinned = ref.Name + "@" + res.Digest
		out.set("image", entry.Pinned)
		m.rep.Images = append(m.rep.Images, entry)
		m.mapped(svc, "image", "the digest in the file was kept and checked at the registry")
		return
	}
	chosen, ask := ref.Tag, false
	if st, isVer := parseSemTag(ref.Tag); !isVer || st.parts != 3 {
		// Only a tag that does not name a whole version needs the list of tags.
		tags, err := m.reg.Tags(ctx, ref)
		if err != nil {
			m.refuse(svc, "image", fmt.Sprintf("the tags of %s could not be read: %v", ref.Name, err))
			return
		}
		chosen, ask = chooseTag(ref.Tag, tags)
	}
	if chosen == "" {
		chosen = "latest"
	}
	res, err := m.reg.Resolve(ctx, ref, chosen)
	if err != nil {
		m.refuse(svc, "image", fmt.Sprintf("the tag %s of %s could not be read: %v", chosen, ref.Name, err))
		return
	}
	entry.Tag, entry.Digest, entry.MediaType, entry.Platforms = chosen, res.Digest, res.MediaType, res.Platforms
	entry.ReadAt = m.now().UTC().Format(time.RFC3339)
	entry.Pinned = ref.Name + "@" + res.Digest
	out.set("image", entry.Pinned)
	m.rep.Images = append(m.rep.Images, entry)
	m.mapped(svc, "image", fmt.Sprintf("%s became %s@%s (the index of the tag %s)", s, ref.Name, res.Digest, chosen))
	if ask {
		var opts []string
		opts = append(opts, chosen)
		if ref.Tag != "" && ref.Tag != chosen {
			opts = append(opts, ref.Tag+" (the tag in the file, a floating tag)")
		}
		what := "names no tag, so it means latest, which moves"
		if ref.Tag != "" {
			what = "has the floating tag " + ref.Tag + ", which moves"
		}
		m.ask(svc, "image", fmt.Sprintf("Which tag? The file %s. The highest version found at the registry, %s, was pinned.", what, chosen), opts, chosen)
	}
}
