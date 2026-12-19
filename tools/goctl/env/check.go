package env

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/protoc"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/protocgengo"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/protocgengogrpc"
	"github.com/zeromicro/go-zero/tools/goctl/util/console"
)

type bin struct {
	name   string
	exists bool
	get    func(cacheDir string) (string, error)
}

var bins = []bin{
	{
		name:   "protoc",
		exists: protoc.Exists(),
		get:    protoc.Install,
	},
	{
		name:   "protoc-gen-go",
		exists: protocgengo.Exists(),
		get:    protocgengo.Install,
	},
	{
		name:   "protoc-gen-go-grpc",
		exists: protocgengogrpc.Exists(),
		get:    protocgengogrpc.Install,
	},
}

func check(cmd *cobra.Command, _ []string) error {
	cmd.SilenceUsage = true
	return Prepare(boolVarInstall, boolVarForce, boolVarVerbose)
}

// Prepare checks the protobuf tools and optionally installs missing ones.
func Prepare(install, force, verbose bool) (err error) {
	log := console.NewColorConsole(verbose)
	log.Info("[goctl-env]: preparing to check env")
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("checking goctl environment: %v", p)
		}
	}()

	var missing []string
	var failures []error
	for _, e := range bins {
		time.Sleep(200 * time.Millisecond)
		log.Info("")
		log.Info("[goctl-env]: looking up %q", e.name)
		if e.exists {
			log.Success("[goctl-env]: %q is installed", e.name)
			continue
		}
		log.Warning("[goctl-env]: %q is not found in PATH", e.name)
		if install {
			install := func() {
				log.Info("[goctl-env]: preparing to install %q", e.name)
				path, err := e.get(env.Get(env.GoctlCache))
				if err != nil {
					failures = append(failures, fmt.Errorf("install %s: %w", e.name, err))
				} else {
					log.Success("[goctl-env]: %q is already installed in %q", e.name, path)
				}
			}
			if force {
				install()
				continue
			}
			console.Info("[goctl-env]: do you want to install %q [y: YES, n: No]", e.name)
			for {
				var in string
				if _, err := fmt.Scanln(&in); errors.Is(err, io.EOF) {
					return fmt.Errorf("install %s: %w", e.name, err)
				}
				var brk bool
				switch {
				case strings.EqualFold(in, "y"):
					install()
					brk = true
				case strings.EqualFold(in, "n"):
					missing = append(missing, e.name)
					console.Info("[goctl-env]: %q installation is ignored", e.name)
					brk = true
				default:
					console.Error("[goctl-env]: invalid input, input 'y' for yes, 'n' for no")
				}
				if brk {
					break
				}
			}
		} else {
			missing = append(missing, e.name)
		}
	}
	if len(missing) > 0 {
		failures = append(failures, fmt.Errorf("missing dependencies: %s. Run 'goctl env check --install' to install them", strings.Join(missing, ", ")))
	}
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	log.Success("\n[goctl-env]: congratulations! your goctl environment is ready!")
	return nil
}
