package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeRegulus writes a script that answers like `regulus app check --json`.
func fakeRegulus(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "regulus")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

const refusal = `echo '{"ok": false, "findings": [{"level":"error","code":"refused_key","service":"a","message":"privileged is refused"},{"level":"warning","code":"x","message":"just a warning"}]}'; exit 1`

func TestRegulusValidateReadsFindings(t *testing.T) {
	p, w := regulusValidate(fakeRegulus(t, refusal), "apps/a")
	if len(p) != 1 || !strings.Contains(p[0], "[refused_key] privileged is refused") || len(w) != 1 {
		t.Fatalf("problems=%v warnings=%v", p, w)
	}
	ok := fakeRegulus(t, `echo '{"ok": true, "findings": []}'`)
	if p, w := regulusValidate(ok, "apps/a"); len(p) != 0 || len(w) != 0 {
		t.Fatalf("problems=%v warnings=%v", p, w)
	}
}

// An app is never accepted because the validator was missing or broken.
func TestRegulusValidateMissingBinary(t *testing.T) {
	for _, bin := range []string{filepath.Join(t.TempDir(), "nothing"), fakeRegulus(t, "echo not json")} {
		if p, _ := regulusValidate(bin, "apps/a"); len(p) != 1 || !strings.Contains(p[0], "no result") {
			t.Errorf("%s: %v", bin, p)
		}
	}
}

func TestCheckCommandWithRegulus(t *testing.T) {
	root := t.TempDir()
	dir := writeApp(t, root, "radarr", goodManifest, goodCatalog, map[string]string{"README.md": "x", "CHANGELOG.md": "## 1.4.0\n\nFirst.\n", "decisions.md": "x"})
	var out, errb strings.Builder
	if code := run([]string{"check", "-regulus", fakeRegulus(t, `echo '{"ok": true, "findings": []}'`), dir}, &out, &errb); code != 0 {
		t.Fatalf("code=%d err=%s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"check", "-regulus", fakeRegulus(t, refusal), dir}, &out, &errb); code != 1 || !strings.Contains(errb.String(), "refused_key") {
		t.Fatalf("code=%d err=%s", code, errb.String())
	}
	errb.Reset()
	if code := run([]string{"check", dir}, &out, &errb); code != 0 || !strings.Contains(errb.String(), "NOT checked") {
		t.Fatalf("without -regulus the run must say the rules were not checked: code=%d err=%s", code, errb.String())
	}
}

// TestAgainstRealRegulus runs the real validator on every app of the
// repository, when REGULUS_BIN names a built `regulus` (CI does; a clone
// without it skips). appctl and Regulus can no longer disagree about a
// manifest, because only one of them has the rules.
func TestAgainstRealRegulus(t *testing.T) {
	bin := os.Getenv("REGULUS_BIN")
	if bin == "" {
		t.Skip("REGULUS_BIN is not set")
	}
	if _, err := exec.LookPath(bin); err != nil {
		t.Fatalf("REGULUS_BIN=%s: %v", bin, err)
	}
	files, _ := filepath.Glob("../../apps/*/app.yaml")
	for _, f := range files {
		if p, _ := regulusValidate(bin, filepath.Dir(f)); len(p) != 0 {
			t.Errorf("%v", p)
		}
	}
}
