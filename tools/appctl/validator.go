package main

// The validator of Regulus, called as a program. `regulus app check` runs
// internal/apps (the code a hub runs before it installs an app) and this file
// only runs it and turns its answer into problems, so the rules of a manifest
// are written once (Regulus-Apps#21). appctl does not import it: the package is
// internal to another module, which is why Regulus offers a command.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
)

// finding is one entry of the `findings` of `regulus app check --json`.
type finding struct {
	Level   string `json:"level"`
	Code    string `json:"code"`
	Service string `json:"service"`
	Message string `json:"message"`
}

type validatorResult struct {
	OK       bool      `json:"ok"`
	Findings []finding `json:"findings"`
}

// regulusValidate runs `<bin> app check --json <dir>` and returns the errors it
// found as problems (warnings are returned apart). A binary that cannot run, or
// that does not answer with the JSON, is a problem too: an app is never accepted
// because the validator was missing.
func regulusValidate(bin, dir string) (problems, warnings []string) {
	var out, errb bytes.Buffer
	cmd := exec.Command(bin, "app", "check", "--json", dir)
	cmd.Stdout, cmd.Stderr = &out, &errb
	runErr := cmd.Run() // exit 1 is a refusal: the JSON says why
	var res validatorResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		return []string{fmt.Sprintf("%s: the validator of Regulus (%s app check) gave no result: %v %s", dir, filepath.Base(bin), runErr, errb.String())}, nil
	}
	for _, f := range res.Findings {
		msg := fmt.Sprintf("%s: [%s] %s", dir, f.Code, f.Message)
		switch f.Level {
		case "error":
			problems = append(problems, msg)
		default:
			warnings = append(warnings, msg)
		}
	}
	if !res.OK && len(problems) == 0 {
		problems = append(problems, fmt.Sprintf("%s: the validator of Regulus refused the manifest", dir))
	}
	return problems, warnings
}
