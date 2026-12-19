package gogen

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
	"golang.org/x/mod/modfile"
)

func (out *generator) check(cmd *cobra.Command, asJSON bool) error {
	cmd.SilenceUsage = true
	if asJSON || VarStringRemote != "" {
		return errors.New("--check cannot be used with --json or --remote")
	}
	if out.dir == "" {
		return errors.New("missing -dir")
	}
	if VarStringHome != "" {
		info, err := os.Stat(VarStringHome)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil && !info.IsDir() {
			return fmt.Errorf("%s is not a template directory", VarStringHome)
		}
		pathx.RegisterGoctlHome(VarStringHome)
	}
	api, cfg, err := loadAPI(VarStringAPI, VarStringStyle, true)
	if err != nil {
		return err
	}
	rootPkg, projectPkg, err := existingPackages(out.dir)
	if err != nil {
		return err
	}
	out.drift = []string{}
	if err := out.generateFiles(rootPkg, projectPkg, cfg, api, VarBoolWithTest); err != nil {
		return err
	}
	if len(out.drift) == 0 {
		return nil
	}
	slices.Sort(out.drift)
	for _, name := range out.drift {
		if _, err := fmt.Fprintln(cmd.OutOrStdout(), name); err != nil {
			return err
		}
	}
	cmd.SilenceErrors = true
	return errors.New("generated files are missing or outdated")
}

// Resolve the nearest existing module without initializing go.mod or updating go.work.
func existingPackages(dir string) (string, string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", "", err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return "", "", err
	}
	rel := ""
	for root := abs; ; root = filepath.Dir(root) {
		file := filepath.Join(root, "go.mod")
		data, err := os.ReadFile(file)
		if err == nil {
			module := modfile.ModulePath(data)
			if module == "" {
				return "", "", fmt.Errorf("missing module path in %s", file)
			}
			return path.Join(module, rel), module, nil
		}
		if !os.IsNotExist(err) {
			return "", "", err
		}
		if filepath.Dir(root) == root {
			return "", "", fmt.Errorf("--check requires an existing Go module for %s", dir)
		}
		rel = path.Join(filepath.Base(root), rel)
	}
}

func (out *generator) checkFile(name, filename string, info os.FileInfo, c fileGenConfig) error {
	if info == nil {
		out.drift = append(out.drift, name)
		return nil
	}
	if !c.overwrite {
		return nil
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", filename)
	}
	want, err := renderFile(c)
	if err != nil {
		return err
	}
	got, err := os.ReadFile(filename)
	if err != nil {
		return err
	}
	if string(got) != want {
		out.drift = append(out.drift, name)
	}
	return nil
}
