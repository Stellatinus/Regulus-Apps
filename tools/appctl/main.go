// Command appctl is the tooling of the regulus-apps repository: it
// checks app directories, prints the release notes of a version, writes the
// app index and checks it before it is signed. It is not an app, and it does
// not run on a server.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usage = `usage:
  appctl check [-release VERSION] [-regulus BIN] DIR...   check app directories; with -regulus also run "BIN app check" (the validator of Regulus) on each
  appctl notes DIR VERSION                    print the CHANGELOG.md notes of a version
  appctl version DIR                          print the version app.yaml says
  appctl index -releases FILE -assets DIR -repo OWNER/NAME [-yanked FILE] [-now TIME] [-valid-days N] [-regulus BIN] -o FILE
  appctl verify-index [-max-age DURATION] FILE
  appctl check-yanked FILE
  appctl import [-id ID] [-o DIR] [-registry-timeout D] [-json] [-regulus BIN] URL   write a DRAFT apps/ID/ from an upstream Compose file at a tag or commit (docs/app-import.md)`

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	switch args[0] {
	case "check":
		fs := flag.NewFlagSet("check", flag.ContinueOnError)
		fs.SetOutput(stderr)
		rel := fs.String("release", "", "the version a release is being made for")
		reg := fs.String("regulus", "", "a `regulus` executable: also run its validator (`regulus app check`) on each app; CI always does")
		if fs.Parse(args[1:]) != nil || fs.NArg() == 0 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		bad := 0
		for _, dir := range fs.Args() {
			problems := checkApp(dir, *rel)
			if *reg != "" {
				p, w := regulusValidate(*reg, dir)
				problems = append(problems, p...)
				for _, m := range w {
					fmt.Fprintln(stderr, "warning:", m)
				}
			}
			if len(problems) > 0 {
				for _, p := range problems {
					fmt.Fprintln(stderr, "error:", p)
				}
				bad++
			} else {
				fmt.Fprintln(stdout, "ok:", dir)
			}
		}
		if *reg == "" {
			fmt.Fprintln(stderr, "note: the manifest rules were NOT checked (no -regulus): they are the validator of Regulus, `regulus app check`")
		}
		if bad > 0 {
			return 1
		}
		return 0
	case "notes":
		if len(args) != 3 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		text, err := changelogSection(args[1]+"/CHANGELOG.md", args[2])
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(stdout, text)
		return 0
	case "version":
		if len(args) != 2 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		v, err := manifestVersion(args[1])
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(stdout, v)
		return 0
	case "import":
		return runImport(args[1:], stdout, stderr, liveImportEnv())
	case "index":
		return runIndex(args[1:], stdout, stderr)
	case "verify-index":
		fs := flag.NewFlagSet("verify-index", flag.ContinueOnError)
		fs.SetOutput(stderr)
		maxAge := fs.Duration("max-age", time.Hour, "the oldest issued_at accepted")
		if fs.Parse(args[1:]) != nil || fs.NArg() != 1 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		data, err := os.ReadFile(fs.Arg(0))
		if err == nil {
			err = verifyIndex(data, time.Now(), *maxAge)
		}
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(stdout, "ok: the index can be signed")
		return 0
	case "check-yanked":
		if len(args) != 2 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		if _, err := readYanked(args[1]); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(stdout, "ok:", args[1])
		return 0
	}
	fmt.Fprintln(stderr, usage)
	return 2
}

func runIndex(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("index", flag.ContinueOnError)
	fs.SetOutput(stderr)
	releases := fs.String("releases", "", "JSON of the releases (gh api repos/OWNER/NAME/releases --paginate --slurp, flattened)")
	assets := fs.String("assets", "", "directory of the downloaded manifests and checksums")
	repo := fs.String("repo", "", "OWNER/NAME")
	yanked := fs.String("yanked", "", "yanked.txt")
	nowText := fs.String("now", "", "the time to issue the index at (RFC 3339; default: now)")
	days := fs.Int("valid-days", 21, "days the index is valid")
	outFile := fs.String("o", "", "file to write")
	reg := fs.String("regulus", "", "a regulus executable: run its validator on every manifest that goes into the index (CI always does)")
	if fs.Parse(args) != nil || *releases == "" || *assets == "" || *repo == "" || *outFile == "" {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(stderr, "error:", err); return 1 }

	raw, err := os.ReadFile(*releases)
	if err != nil {
		return fail(err)
	}
	var rels []release
	if err := json.Unmarshal(raw, &rels); err != nil {
		return fail(fmt.Errorf("%s: %v", *releases, err))
	}
	y := map[string]string{}
	if *yanked != "" {
		if y, err = readYanked(*yanked); err != nil {
			return fail(err)
		}
	}
	now := time.Now()
	if *nowText != "" {
		if now, err = time.Parse(time.RFC3339, *nowText); err != nil {
			return fail(err)
		}
	}
	ix, err := buildIndex(buildOptions{releases: rels, assets: *assets, yanked: y, repo: *repo, now: now, validFor: time.Duration(*days) * 24 * time.Hour, regulus: *reg})
	if err != nil {
		return fail(err)
	}
	data, err := json.MarshalIndent(ix, "", "  ")
	if err != nil {
		return fail(err)
	}
	if err := os.WriteFile(*outFile, append(data, '\n'), 0o644); err != nil {
		return fail(err)
	}
	fmt.Fprintf(stdout, "wrote %s: %d apps\n", *outFile, len(ix.Apps))
	return 0
}
