package main

// settings.yaml and test-record.yaml: the options an app can be configured
// with, and the evidence that its defaults work (docs/app-settings.md,
// Regulus-Apps#17).
//
// Both files are outside x-regulus for the reason catalog.yaml is: Regulus reads
// x-regulus strictly. appctl checks the SHAPE of both and copies them into the
// index; what Regulus does with the answers (draw the form, apply them, render a
// file) is Regulus', and the day `regulus app check` reads settings.yaml the
// rules move there (docs/decisions.md). Until then this is the only reader, so
// it refuses the things that must never reach a signed index: the value of a
// secret, a host path, a setting that points at a service that does not exist.
//
// A quick deploy (docs/quick-deploy.md, Regulus-Apps#33) needs no question when
// every setting has an answer in this file; quickDeploy computes that.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const settingsFormat = 1

type settingsFile struct {
	Format   int       `yaml:"format" json:"format"`
	Settings []setting `yaml:"settings" json:"settings"`
}

type setting struct {
	ID       string    `yaml:"id" json:"id"`
	Type     string    `yaml:"type" json:"type"`
	Level    string    `yaml:"level" json:"level"`
	Label    text      `yaml:"label" json:"label"`
	Help     text      `yaml:"help,omitempty" json:"help,omitempty"`
	Default  any       `yaml:"default,omitempty" json:"default,omitempty"`
	Required bool      `yaml:"required,omitempty" json:"required,omitempty"`
	Validate *validate `yaml:"validate,omitempty" json:"validate,omitempty"`
	Choices  []choice  `yaml:"choices,omitempty" json:"choices,omitempty"`
	Target   *target   `yaml:"target,omitempty" json:"target,omitempty"`
	Since    string    `yaml:"since" json:"since"`
	Derived  string    `yaml:"derived,omitempty" json:"derived,omitempty"`
	// Secret says how a setting of type secret gets its value.
	Secret        string `yaml:"secret,omitempty" json:"secret,omitempty"`
	ApplyOnUpdate bool   `yaml:"apply_on_update,omitempty" json:"apply_on_update,omitempty"`
}

type validate struct {
	Pattern   string   `yaml:"pattern,omitempty" json:"pattern,omitempty"`
	MaxLength int      `yaml:"max_length,omitempty" json:"max_length,omitempty"`
	Min       *float64 `yaml:"min,omitempty" json:"min,omitempty"`
	Max       *float64 `yaml:"max,omitempty" json:"max,omitempty"`
}

type choice struct {
	Value string `yaml:"value" json:"value"`
	Label text   `yaml:"label" json:"label"`
}

// target is where the answer goes: exactly one of the four.
type target struct {
	Env    *envTarget  `yaml:"env,omitempty" json:"env,omitempty"`
	File   *fileTarget `yaml:"file,omitempty" json:"file,omitempty"`
	Label  *envTarget  `yaml:"label,omitempty" json:"label,omitempty"`
	Port   *portTarget `yaml:"port,omitempty" json:"port,omitempty"`
	Format string      `yaml:"format,omitempty" json:"format,omitempty"` // for bool: "true/false", "1/0", "yes/no", "on/off"
}

type envTarget struct {
	Service string `yaml:"service" json:"service"`
	Name    string `yaml:"name" json:"name"`
}

type fileTarget struct {
	Path string `yaml:"path" json:"path"`
	Key  string `yaml:"key" json:"key"`
}

type portTarget struct {
	Service   string `yaml:"service" json:"service"`
	Container int    `yaml:"container" json:"container"`
}

var (
	settingTypes   = []string{"string", "number", "bool", "choice", "secret", "path"}
	settingLevels  = []string{"basic", "advanced"}
	secretModes    = []string{"generated", "typed", "optional"}
	boolFormats    = []string{"true/false", "1/0", "yes/no", "on/off"}
	settingIDRE    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	envNameRE      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,99}$`)
	dateRE         = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	secretLikeName = regexp.MustCompile(`(?i)(PASSWORD|PASSWD|SECRET|TOKEN|API_?KEY|PRIVATE_?KEY|CREDENTIAL)`)
)

func parseSettings(data []byte) (settingsFile, error) {
	var f settingsFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) {
			return f, errors.New("settings.yaml is empty")
		}
		return f, fmt.Errorf("settings.yaml: %v", err)
	}
	if f.Format != settingsFormat {
		return f, fmt.Errorf("settings.yaml: format must be %d", settingsFormat)
	}
	if len(f.Settings) == 0 || len(f.Settings) > 200 {
		return f, errors.New("settings.yaml: between 1 and 200 settings (an app with none has no settings.yaml)")
	}
	ids := map[string]bool{}
	for i := range f.Settings {
		s := &f.Settings[i]
		if err := s.validate(); err != nil {
			return f, fmt.Errorf("settings.yaml: %s: %v", s.ID, err)
		}
		if ids[s.ID] {
			return f, fmt.Errorf("settings.yaml: the id %q is used twice", s.ID)
		}
		ids[s.ID] = true
	}
	for _, s := range f.Settings {
		if s.Derived != "" {
			if !ids[s.Derived] || s.Derived == s.ID {
				return f, fmt.Errorf("settings.yaml: %s: derived %q is not another setting of this file", s.ID, s.Derived)
			}
		}
	}
	return f, nil
}

func (s *setting) validate() error {
	if !settingIDRE.MatchString(s.ID) {
		return fmt.Errorf("the id %q must be lowercase letters, digits and _, starting with a letter (answers are stored by id: it never changes)", s.ID)
	}
	if !inList(s.Type, settingTypes) {
		return fmt.Errorf("type %q must be one of %s", s.Type, strings.Join(settingTypes, ", "))
	}
	if !inList(s.Level, settingLevels) {
		return fmt.Errorf("level %q must be basic or advanced", s.Level)
	}
	if err := textOK("label", s.Label, true); err != nil {
		return err
	}
	// The first form is the basic one, and a person needs help there; an
	// advanced option may be explained by its label alone.
	if err := textOK("help", s.Help, s.Level == "basic"); err != nil {
		return err
	}
	if _, err := parseVersion(s.Since); err != nil || strings.HasPrefix(s.Since, "v") {
		return fmt.Errorf("since %q must be the app version that introduced it, such as 0.1.0", s.Since)
	}
	if s.Target == nil {
		return errors.New("target: where the answer goes (env, file, label or port)")
	}
	if err := s.Target.validate(s); err != nil {
		return err
	}
	if v := s.Validate; v != nil {
		if v.Pattern != "" {
			if s.Type != "string" {
				return errors.New("validate.pattern is for a string")
			}
			if _, err := regexp.Compile(v.Pattern); err != nil {
				return fmt.Errorf("validate.pattern: %v", err)
			}
		}
		if v.MaxLength < 0 || (v.MaxLength > 0 && s.Type != "string") {
			return errors.New("validate.max_length is a positive number for a string")
		}
		if (v.Min != nil || v.Max != nil) && s.Type != "number" {
			return errors.New("validate.min and validate.max are for a number")
		}
		if v.Min != nil && v.Max != nil && *v.Min > *v.Max {
			return errors.New("validate.min is greater than validate.max")
		}
	}
	if s.Type != "choice" && len(s.Choices) > 0 {
		return errors.New("choices are for the type choice")
	}
	if s.Type != "secret" && s.Secret != "" {
		return errors.New("secret is for the type secret")
	}
	if s.Target.Format != "" && s.Type != "bool" {
		return errors.New("target.format is for a bool")
	}
	switch s.Type {
	case "choice":
		if len(s.Choices) < 2 || len(s.Choices) > 50 {
			return errors.New("a choice has between 2 and 50 choices")
		}
		vals := map[string]bool{}
		for i, c := range s.Choices {
			if c.Value == "" || vals[c.Value] {
				return fmt.Errorf("choices[%d]: the value is empty or repeated", i)
			}
			vals[c.Value] = true
			if err := textOK(fmt.Sprintf("choices[%d].label", i), c.Label, true); err != nil {
				return err
			}
		}
		if s.Default != nil {
			d, ok := s.Default.(string)
			if !ok || !vals[d] {
				return fmt.Errorf("the default %v is not one of the choices", s.Default)
			}
		}
	case "bool":
		if s.Default != nil {
			if _, ok := s.Default.(bool); !ok {
				return errors.New("the default of a bool is true or false")
			}
		}
		if s.Target.Format != "" && !inList(s.Target.Format, boolFormats) {
			return fmt.Errorf("target.format %q must be one of %s", s.Target.Format, strings.Join(boolFormats, ", "))
		}
	case "number":
		if s.Default != nil {
			var n float64
			switch d := s.Default.(type) {
			case int:
				n = float64(d)
			case float64:
				n = d
			default:
				return errors.New("the default of a number is a number")
			}
			if s.Validate != nil && ((s.Validate.Min != nil && n < *s.Validate.Min) || (s.Validate.Max != nil && n > *s.Validate.Max)) {
				return errors.New("the default is outside validate.min and validate.max")
			}
		}
	case "string":
		if s.Default != nil {
			d, ok := s.Default.(string)
			if !ok {
				return errors.New("the default of a string is a string")
			}
			if s.Validate != nil {
				if s.Validate.MaxLength > 0 && len(d) > s.Validate.MaxLength {
					return errors.New("the default is longer than validate.max_length")
				}
				// An empty default means "not set" and is exempt from the pattern.
				if s.Validate.Pattern != "" && d != "" && !regexp.MustCompile(s.Validate.Pattern).MatchString(d) {
					return errors.New("the default does not match validate.pattern")
				}
			}
		}
	case "path":
		if s.Default != nil {
			d, ok := s.Default.(string)
			if !ok || !strings.HasPrefix(d, "/") || strings.Contains(d, "..") || strings.ContainsAny(d, "\x00\\") {
				return errors.New("the default of a path is an absolute path inside the container, with no ..: a path on the host is never a setting")
			}
		}
	case "secret":
		// The value of a secret is never in a file that is signed and published.
		if s.Default != nil {
			return errors.New("a secret has no default: its value is never written in settings.yaml, in the index or in a test record")
		}
		if !inList(s.Secret, secretModes) {
			return fmt.Errorf("secret %q must be one of %s (generated by Regulus, typed by the person, or typed and optional)", s.Secret, strings.Join(secretModes, ", "))
		}
		if s.Secret == "optional" && s.Required {
			return errors.New("an optional secret cannot be required")
		}
		if s.Secret == "generated" && s.Required {
			return errors.New("a generated secret is never asked, so it is not required")
		}
	}
	if s.Required && s.Default != nil {
		return errors.New("a setting with a default is not required: the person is never forced to answer it")
	}
	return nil
}

func (t *target) validate(s *setting) error {
	n := 0
	if t.Env != nil {
		n++
		if !envNameRE.MatchString(t.Env.Name) || t.Env.Service == "" {
			return errors.New("target.env needs a service and a variable name")
		}
	}
	if t.Label != nil {
		n++
		if t.Label.Name == "" || t.Label.Service == "" || strings.ContainsAny(t.Label.Name, " \t=") {
			return errors.New("target.label needs a service and a label name")
		}
	}
	if t.File != nil {
		n++
		if err := checkRelative(strings.TrimPrefix(t.File.Path, "/")); err != nil || t.File.Key == "" {
			return errors.New("target.file needs a path inside the configuration volume and a key")
		}
	}
	if t.Port != nil {
		n++
		if t.Port.Service == "" || t.Port.Container < 1 || t.Port.Container > 65535 {
			return errors.New("target.port needs a service and a container port")
		}
		if s.Type != "number" {
			return errors.New("target.port is for a number: the host port the person may change")
		}
	}
	if n != 1 {
		return errors.New("target: exactly one of env, file, label and port")
	}
	return nil
}

// services lists the services a setting points at.
func (t *target) services() []string {
	var out []string
	if t.Env != nil {
		out = append(out, t.Env.Service)
	}
	if t.Label != nil {
		out = append(out, t.Label.Service)
	}
	if t.Port != nil {
		out = append(out, t.Port.Service)
	}
	return out
}

// checkSettingsAgainst is what needs the manifest: the services a setting points
// at exist, a generated secret is declared, and an environment variable that the
// manifest already fixes is not also a setting (two sources for one answer).
func checkSettingsAgainst(f settingsFile, m manifest, secrets map[string]bool) []string {
	var p []string
	for _, s := range f.Settings {
		for _, sv := range s.Target.services() {
			if _, ok := m.Services[sv]; !ok {
				p = append(p, fmt.Sprintf("settings.yaml: %s: the service %q is not in app.yaml", s.ID, sv))
			}
		}
		if s.Target.Env != nil {
			if svc, ok := m.Services[s.Target.Env.Service]; ok {
				if fixed, ok := envNames(svc)[s.Target.Env.Name]; ok && fixed {
					p = append(p, fmt.Sprintf("settings.yaml: %s: %s is already fixed in app.yaml: a setting replaces it, so remove it from the manifest (one source for one answer)", s.ID, s.Target.Env.Name))
				}
			}
		}
		if s.Type == "secret" && s.Secret == "generated" && !secrets[s.ID] {
			p = append(p, fmt.Sprintf("settings.yaml: %s: a generated secret must be declared in x-regulus.secrets with the same name", s.ID))
		}
		if s.Type != "secret" && s.Target.Env != nil && secretLikeName.MatchString(s.Target.Env.Name) {
			p = append(p, fmt.Sprintf("settings.yaml: %s: %s looks like a secret: use the type secret, so its value is never published or shown again", s.ID, s.Target.Env.Name))
		}
	}
	return p
}

// envNames returns the names of the environment variables a service fixes.
func envNames(svc map[string]any) map[string]bool {
	out := map[string]bool{}
	switch e := svc["environment"].(type) {
	case map[string]any:
		for k := range e {
			out[k] = true
		}
	case []any:
		for _, it := range e {
			if s, ok := it.(string); ok {
				out[strings.SplitN(s, "=", 2)[0]] = true
			}
		}
	}
	return out
}

// quickDeploy says whether an app can be installed with no question, and which
// answers a person still has to give.
type quickDeploy struct {
	Possible       bool     `json:"quick_deploy"`
	RequiredInputs []string `json:"required_inputs"`
}

func quickDeployOf(f *settingsFile) quickDeploy {
	q := quickDeploy{RequiredInputs: []string{}}
	if f != nil {
		for _, s := range f.Settings {
			needs := s.Required
			if s.Type == "secret" && s.Secret == "typed" {
				needs = true
			}
			if needs && s.Default == nil {
				q.RequiredInputs = append(q.RequiredInputs, s.ID)
			}
		}
	}
	sort.Strings(q.RequiredInputs)
	q.Possible = len(q.RequiredInputs) == 0
	return q
}

// ---- test-record.yaml ----

type recordFile struct {
	Format  int      `yaml:"format"`
	Records []record `yaml:"records"`
}

type record struct {
	AppVersion string         `yaml:"app_version"`
	Date       string         `yaml:"date"`
	Tester     string         `yaml:"tester"`
	Where      recordWhere    `yaml:"where"`
	Tried      string         `yaml:"tried"`
	Settings   map[string]any `yaml:"settings"`
	Result     string         `yaml:"result"`
	Evidence   string         `yaml:"evidence"`
}

type recordWhere struct {
	Regulus string `yaml:"regulus"`
	Runtime string `yaml:"runtime"`
	OS      string `yaml:"os"`
	Arch    string `yaml:"arch"`
}

var recordResults = []string{"pass", "partial", "fail"}

func parseRecords(data []byte) (recordFile, error) {
	var f recordFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) {
			return f, errors.New("test-record.yaml is empty")
		}
		return f, fmt.Errorf("test-record.yaml: %v", err)
	}
	if f.Format != 1 {
		return f, errors.New("test-record.yaml: format must be 1")
	}
	if len(f.Records) == 0 {
		return f, errors.New("test-record.yaml: no record (an app that was never tried has no test-record.yaml)")
	}
	for i, r := range f.Records {
		w := fmt.Sprintf("test-record.yaml: records[%d]", i)
		if _, err := parseVersion(r.AppVersion); err != nil || strings.HasPrefix(r.AppVersion, "v") {
			return f, fmt.Errorf("%s.app_version %q is not an app version such as 0.1.0-alpha.1", w, r.AppVersion)
		}
		if _, err := time.Parse("2006-01-02", r.Date); err != nil || !dateRE.MatchString(r.Date) {
			return f, fmt.Errorf("%s.date %q must be YYYY-MM-DD", w, r.Date)
		}
		if strings.TrimSpace(r.Tester) == "" || strings.TrimSpace(r.Tried) == "" {
			return f, fmt.Errorf("%s: tester and tried are required: what was tried, and by whom", w)
		}
		if r.Where.Regulus == "" || r.Where.Runtime == "" || r.Where.OS == "" || r.Where.Arch == "" {
			return f, fmt.Errorf("%s.where needs regulus, runtime, os and arch", w)
		}
		if !inList(r.Result, recordResults) {
			return f, fmt.Errorf("%s.result %q must be one of %s", w, r.Result, strings.Join(recordResults, ", "))
		}
		if err := httpsOK(w+".evidence", r.Evidence, true); err != nil {
			return f, err
		}
		for k, v := range r.Settings {
			if secretLikeName.MatchString(k) {
				return f, fmt.Errorf("%s.settings.%s: a record never holds the value of a secret", w, k)
			}
			if s, ok := v.(string); ok && len(s) > 500 {
				return f, fmt.Errorf("%s.settings.%s: a value this long is not a setting", w, k)
			}
		}
	}
	return f, nil
}

// testSummary is all the index carries of the records of one app version.
type testSummary struct {
	Result string `json:"tested"`              // pass | partial | fail | none
	Date   string `json:"tested_on,omitempty"` // of the newest record of that version
}

// summarize reads the records of ONE version. A record covers the version it
// names and no other: a new digest is a new release and is tried again
// (docs/app-settings.md). The best result wins over a worse one of the same
// version (a later pass after a fail), the newest date within a result.
func summarize(f *recordFile, version string) testSummary {
	rank := map[string]int{"fail": 1, "partial": 2, "pass": 3}
	best := testSummary{Result: "none"}
	if f == nil {
		return best
	}
	for _, r := range f.Records {
		if r.AppVersion != version {
			continue
		}
		cur := rank[best.Result]
		if rank[r.Result] > cur || (rank[r.Result] == cur && r.Date > best.Date) {
			best = testSummary{Result: r.Result, Date: r.Date}
		}
	}
	return best
}

// readOptionalFile returns nil, nil when the file does not exist.
func readOptionalFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// checkExtraFiles checks settings.yaml and test-record.yaml of an app directory
// when they exist.
func checkExtraFiles(dir string, m manifest) []string {
	var p []string
	data, err := readOptionalFile(filepath.Join(dir, "settings.yaml"))
	if err != nil {
		return []string{"settings.yaml: " + err.Error()}
	}
	if data != nil {
		f, err := parseSettings(data)
		if err != nil {
			p = append(p, err.Error())
		} else {
			p = append(p, checkSettingsAgainst(f, m, m.secretNames())...)
		}
	}
	rdata, err := readOptionalFile(filepath.Join(dir, "test-record.yaml"))
	if err != nil {
		return append(p, "test-record.yaml: "+err.Error())
	}
	if rdata != nil {
		if _, err := parseRecords(rdata); err != nil {
			p = append(p, err.Error())
		}
	}
	return p
}
