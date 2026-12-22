// Package templates selects templates for model generation.
package templates

import (
	"fmt"

	"github.com/zeromicro/go-zero/tools/goctl/util"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

// Prepare gives an explicit remote precedence over local templates.
func Prepare(home, remote, branch string) error {
	if remote != "" {
		repo, err := util.CloneIntoGitHome(remote, branch)
		if err != nil {
			return fmt.Errorf("clone model templates: %w", err)
		}
		home = repo
	}
	if home != "" {
		pathx.RegisterGoctlHome(home)
	}
	return nil
}
