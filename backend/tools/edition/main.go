// Command edition stages the production entry points with a versioned provider selection.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tools/edition/selection"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var workloads = []string{"serverfull", "datamaintain", "maildeliveryops", "videoindexops", "videoindexworker", "minimal"}

func run(root, out, edition, replacement, operation, targetOS, targetArch string) error {
	if out == "" || (edition != "mongo" && edition != "sqlite") {
		return errors.New("use -out NEW_DIRECTORY and -edition mongo or sqlite")
	}
	dir, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(abs, dir)
	if err != nil {
		return err
	}
	part, _, _ := strings.Cut(filepath.ToSlash(relative), "/")
	switch part {
	case "cmd", "contracts", "extensions", "kernel", "tools", "tests":
		return errors.New("staging destination is inside a copied source directory")
	}
	var swap selection.Replacement
	if replacement != "" {
		choices, err := selection.Load(abs)
		if err != nil {
			return err
		}
		var ok bool
		if swap, ok = choices[replacement]; !ok {
			return fmt.Errorf("unknown provider replacement %q", replacement)
		}
	}
	var operationPath string
	if operation != "" {
		operationPath, err = selection.OperationProfile(abs, edition, operation)
		if err != nil {
			return err
		}
	}
	if err = os.Mkdir(dir, 0755); err != nil {
		return err
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(dir)
		}
	}()
	for _, part := range []string{"cmd", "contracts", "extensions", "kernel", "tools", "tests"} {
		if err = os.CopyFS(filepath.Join(dir, part), os.DirFS(filepath.Join(root, part))); err != nil {
			return err
		}
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(dir, name), b, 0644); err != nil {
			return err
		}
	}
	command := func(work string, args ...string) error {
		goCmd := os.Getenv("GO")
		if goCmd == "" {
			goCmd = "go"
		}
		cmd := exec.Command(goCmd, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH, "GOWORK="+work, "GOFLAGS=", "CGO_ENABLED=0")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}
	if err = command("off", "run", "./tools/workspace/main.go"); err != nil {
		return err
	}
	work := filepath.Join(dir, ".cache", "go.work")
	for _, profile := range workloads {
		base := filepath.Join(dir, "extensions", "catalog", profile)
		source := ""
		if edition == "sqlite" && profile != "minimal" {
			source = filepath.Join(base, "relational.profile.json")
		}
		if profile == "datamaintain" && operationPath != "" {
			source = operationPath
		}
		if source != "" {
			b, err := os.ReadFile(source)
			if err != nil {
				return err
			}
			if err = os.WriteFile(filepath.Join(base, "profile.json"), b, 0644); err != nil {
				return err
			}
		}
		if replacement != "" && (profile != "datamaintain" || operationPath == "") {
			file := filepath.Join(base, "profile.json")
			var p spi.Profile
			if err = manifestfile.Read(file, &p); err != nil {
				return err
			}
			changed, err := swap.Apply(&p)
			if err != nil {
				return err
			}
			if profile == "serverfull" && !changed {
				return fmt.Errorf("%s missing original provider %s", profile, swap.Original)
			}
			if changed {
				data, err := json.MarshalIndent(p, "", "  ")
				if err != nil {
					return err
				}
				if err = os.WriteFile(file, append(data, '\n'), 0644); err != nil {
					return err
				}
			}
		}
		for _, mode := range []string{"generate", "check"} {
			args := []string{"run", "-mod=readonly", "./tools/extcatalog", mode, "-profile", profile, "-goos", targetOS, "-goarch", targetArch}
			if mode == "check" {
				args = append(args, "-reverse")
			}
			if err = command(work, args...); err != nil {
				return fmt.Errorf("%s %s: %w", mode, profile, err)
			}
		}
	}
	if err = os.WriteFile(filepath.Join(dir, ".cache", "edition"), []byte(edition+"\n"), 0644); err != nil {
		return err
	}
	complete = true
	return nil
}
func main() {
	root := flag.String("root", ".", "source backend directory")
	out := flag.String("out", "", "new isolated backend directory")
	edition := flag.String("edition", "", "mongo or sqlite")
	replacement := flag.String("replace", "", "single provider replacement declared by serverfull")
	operation := flag.String("operation", "", "single-purpose data-maintenance selection (verify-upload)")
	targetOS := flag.String("goos", runtime.GOOS, "target operating system")
	targetArch := flag.String("goarch", runtime.GOARCH, "target architecture")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*root, *out, *edition, *replacement, *operation, *targetOS, *targetArch); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
