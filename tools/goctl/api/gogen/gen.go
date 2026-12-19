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
	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	apiutil "github.com/zeromicro/go-zero/tools/goctl/api/util"
	"github.com/zeromicro/go-zero/tools/goctl/config"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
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
)

// GoCommand generates Go project files and optionally reports the results as JSON.
func GoCommand(cmd *cobra.Command, _ []string) error {
	out := generator{dir: VarStringDir}
	asJSON, _ := cmd.Flags().GetBool("json")
	if check, _ := cmd.Flags().GetBool("check"); check {
		return out.check(cmd, asJSON)
	}
	if asJSON {
		out.report = &generationReport{
			Created:     []string{},
			Regenerated: []string{},
			Preserved:   []string{},
		}
	}
	err := out.run()
	if !asJSON {
		return err
	}
	cmd.SilenceUsage = true
	if writeErr := out.report.write(cmd.OutOrStdout(), err); writeErr != nil {
		return writeErr
	}
	cmd.SilenceErrors = true
	return err
}

func (out *generator) run() error {
	if VarStringAPI == "" {
		return errors.New("missing -api")
	}
	if out.dir == "" {
		return errors.New("missing -dir")
	}
	home := VarStringHome
	if VarStringRemote != "" {
		repo, err := util.CloneIntoGitHome(VarStringRemote, VarStringBranch)
		if err != nil && out.report != nil {
			return err
		}
		if repo != "" {
			home = repo
		}
	}
	if home != "" {
		pathx.RegisterGoctlHome(home)
	}
	return out.generate(VarStringAPI, "", VarStringStyle, VarBoolWithTest)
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

func loadAPI(apiFile, style string, quiet bool) (*spec.ApiSpec, *config.Config, error) {
	if apiFile == "" {
		return nil, nil, errors.New("missing -api")
	}
	var api *spec.ApiSpec
	var err error
	if quiet && !env.UseExperimental() {
		// Avoid the legacy file parser's debug output on stdout.
		data, readErr := os.ReadFile(apiFile)
		if readErr != nil {
			return nil, nil, readErr
		}
		api, err = parser.ParseContent(string(data), apiFile)
	} else {
		api, err = parser.Parse(apiFile)
	}
	if err != nil {
		return nil, nil, err
	}

	if err := api.Validate(); err != nil {
		return nil, nil, err
	}

	cfg, err := config.NewConfig(style)
	if err != nil {
		return nil, nil, err
	}

	if err := checkHandlerFiles(cfg.NamingFormat, api); err != nil {
		return nil, nil, err
	}

	return api, cfg, nil
}

func (out *generator) generate(apiFile, moduleName, style string, withTest bool) error {
	api, cfg, err := loadAPI(apiFile, style, out.report != nil)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(out.dir, os.ModePerm); err != nil {
		return err
	}
	rootPkg, projectPkg, err := golang.GetParentPackageWithModule(out.dir, moduleName)
	if err != nil {
		return err
	}

	if err := out.generateFiles(rootPkg, projectPkg, cfg, api, withTest); err != nil {
		return err
	}

	if err := backupAndSweep(apiFile); err != nil {
		return err
	}

	if err := apiformat.ApiFormatByPath(apiFile, false); err != nil {
		return err
	}

	if out.report == nil {
		fmt.Println(color.Green.Render("Done."))
	}
	return nil
}

func (out *generator) generateFiles(rootPkg, projectPkg string, cfg *config.Config, api *spec.ApiSpec, withTest bool) error {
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

	return nil
}

func backupAndSweep(apiFile string) error {
	if err := os.MkdirAll(tmpDir, os.ModePerm); err != nil {
		return err
	}
	var wg sync.WaitGroup
	var sweepErr error
	wg.Go(func() { sweepErr = sweep() })
	name := fmt.Sprintf(tmpFile, filepath.Base(apiFile), time.Now().Unix())
	_, copyErr := apiutil.Copy(apiFile, path.Join(tmpDir, name))
	wg.Wait()
	return errors.Join(copyErr, sweepErr)
}

func sweep() error {
	keepTime := time.Now().AddDate(0, 0, -7)
	return filepath.Walk(tmpDir, func(fpath string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}

		pos := strings.LastIndexByte(info.Name(), '-')
		if pos > 0 {
			timestamp := info.Name()[pos+1:]
			seconds, err := strconv.ParseInt(timestamp, 10, 64)
			if err != nil {
				// print error and ignore
				fmt.Fprintln(os.Stderr, color.Red.Sprintf("sweep ignored file: %s", fpath))
				return nil
			}

			tm := time.Unix(seconds, 0)
			if tm.Before(keepTime) {
				if err := os.RemoveAll(fpath); err != nil {
					fmt.Fprintln(os.Stderr, color.Red.Sprintf("failed to remove file: %s", fpath))
					return err
				}
			}
		}

		return nil
	})
}
