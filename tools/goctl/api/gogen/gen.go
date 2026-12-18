package gogen

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gookit/color"
	"github.com/spf13/cobra"
	apiformat "github.com/zeromicro/go-zero/tools/goctl/api/format"
	"github.com/zeromicro/go-zero/tools/goctl/api/parser"
	apiutil "github.com/zeromicro/go-zero/tools/goctl/api/util"
	"github.com/zeromicro/go-zero/tools/goctl/config"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/golang"
	"github.com/zeromicro/go-zero/tools/goctl/util"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

const tmpFile = "%s-%d"

var (
	tmpDir = path.Join(os.TempDir(), "goctl")
	// VarStringDir describes the directory.
	VarStringDir string
	// VarStringAPI describes the API.
	VarStringAPI string
	// VarStringHome describes the go home.
	VarStringHome string
	// VarStringRemote describes the remote git repository.
	VarStringRemote string
	// VarStringBranch describes the branch.
	VarStringBranch string
	// VarStringStyle describes the style of output files.
	VarStringStyle  string
	VarBoolWithTest bool
	// VarBoolTypeGroup describes whether to group types.
	VarBoolTypeGroup bool
	// VarBoolDryRun previews scaffold files without writing them.
	VarBoolDryRun bool
	// VarBoolJSON selects JSON output for the preview.
	VarBoolJSON bool
)

// GoCommand gen go project files from command line
func GoCommand(cmd *cobra.Command, _ []string) error {
	apiFile := VarStringAPI
	dir := VarStringDir
	namingStyle := VarStringStyle
	home := VarStringHome
	remote := VarStringRemote
	branch := VarStringBranch
	withTest := VarBoolWithTest
	if len(apiFile) == 0 {
		return errors.New("missing -api")
	}
	if len(dir) == 0 {
		return errors.New("missing -dir")
	}

	if VarBoolJSON && !VarBoolDryRun {
		return errors.New("--json requires --dry-run")
	}
	if VarBoolDryRun {
		var plan preview
		out := generator{dir: dir, preview: &plan}
		if err := out.generate(apiFile, "", namingStyle, withTest); err != nil {
			return err
		}
		return plan.write(cmd.OutOrStdout(), VarBoolJSON)
	}
	if len(remote) > 0 {
		repo, _ := util.CloneIntoGitHome(remote, branch)
		if len(repo) > 0 {
			home = repo
		}
	}

	if len(home) > 0 {
		pathx.RegisterGoctlHome(home)
	}
	return DoGenProject(apiFile, dir, namingStyle, withTest)
}

// DoGenProject gen go project files with api file
func DoGenProject(apiFile, dir, style string, withTest bool) error {
	return DoGenProjectWithModule(apiFile, dir, "", style, withTest)
}

// DoGenProjectWithModule gen go project files with api file using custom module name
func DoGenProjectWithModule(apiFile, dir, moduleName, style string, withTest bool) error {
	out := generator{dir: dir}
	return out.generate(apiFile, moduleName, style, withTest)
}

func (out *generator) generate(apiFile, moduleName, style string, withTest bool) error {
	api, err := parser.Parse(apiFile)
	if err != nil {
		return err
	}

	if err := api.Validate(); err != nil {
		return err
	}

	cfg, err := config.NewConfig(style)
	if err != nil {
		return err
	}

	var rootPkg, projectPkg string
	if out.preview == nil {
		if err := pathx.MkdirIfNotExist(out.dir); err != nil {
			return err
		}
		rootPkg, projectPkg, err = golang.GetParentPackageWithModule(out.dir, moduleName)
		if err != nil {
			return err
		}
	}

	if err := out.genEtc(cfg, api); err != nil {
		return err
	}
	if err := out.genConfig(projectPkg, cfg, api); err != nil {
		return err
	}
	if err := out.genMain(rootPkg, projectPkg, cfg, api); err != nil {
		return err
	}
	if err := out.genServiceContext(rootPkg, projectPkg, cfg, api); err != nil {
		return err
	}
	if err := out.genTypes(cfg, api); err != nil {
		return err
	}
	if err := out.genRoutes(rootPkg, projectPkg, cfg, api); err != nil {
		return err
	}
	if err := out.genHandlers(rootPkg, projectPkg, cfg, api); err != nil {
		return err
	}
	if err := out.genLogic(rootPkg, projectPkg, cfg, api); err != nil {
		return err
	}
	if err := out.genMiddleware(cfg, api); err != nil {
		return err
	}
	if withTest {
		if err := out.genHandlersTest(rootPkg, projectPkg, cfg, api); err != nil {
			return err
		}
		if err := out.genLogicTest(rootPkg, projectPkg, cfg, api); err != nil {
			return err
		}
		if err := out.genServiceContextTest(rootPkg, projectPkg, cfg, api); err != nil {
			return err
		}
		if err := out.genIntegrationTest(rootPkg, projectPkg, cfg, api); err != nil {
			return err
		}
	}

	if out.preview != nil {
		return nil
	}

	if err := backupAndSweep(apiFile); err != nil {
		return err
	}

	if err := apiformat.ApiFormatByPath(apiFile, false); err != nil {
		return err
	}

	fmt.Println(color.Green.Render("Done."))
	return nil
}

func backupAndSweep(apiFile string) error {
	var err error
	var wg sync.WaitGroup

	wg.Add(2)
	_ = os.MkdirAll(tmpDir, os.ModePerm)

	go func() {
		_, fileName := filepath.Split(apiFile)
		_, e := apiutil.Copy(apiFile, fmt.Sprintf(path.Join(tmpDir, tmpFile), fileName, time.Now().Unix()))
		if e != nil {
			err = e
		}
		wg.Done()
	}()
	go func() {
		if e := sweep(); e != nil {
			err = e
		}
		wg.Done()
	}()
	wg.Wait()

	return err
}

func sweep() error {
	keepTime := time.Now().AddDate(0, 0, -7)
	return filepath.Walk(tmpDir, func(fpath string, info os.FileInfo, err error) error {
		if info.IsDir() {
			return nil
		}

		pos := strings.LastIndexByte(info.Name(), '-')
		if pos > 0 {
			timestamp := info.Name()[pos+1:]
			seconds, err := strconv.ParseInt(timestamp, 10, 64)
			if err != nil {
				// print error and ignore
				fmt.Println(color.Red.Sprintf("sweep ignored file: %s", fpath))
				return nil
			}

			tm := time.Unix(seconds, 0)
			if tm.Before(keepTime) {
				if err := os.RemoveAll(fpath); err != nil {
					fmt.Println(color.Red.Sprintf("failed to remove file: %s", fpath))
					return err
				}
			}
		}

		return nil
	})
}
