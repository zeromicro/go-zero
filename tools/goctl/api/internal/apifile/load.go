// Package apifile loads API specifications for goctl commands.
package apifile

import (
	"errors"
	"os"

	"github.com/zeromicro/go-zero/tools/goctl/api/parser"
	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
)

// Load parses and validates a service specification. Quiet mode keeps legacy
// parser diagnostics off stdout for commands with machine-readable output.
func Load(filename string, quiet bool) (*spec.ApiSpec, error) {
	if filename == "" {
		return nil, errors.New("missing -api")
	}

	var api *spec.ApiSpec
	var err error
	if quiet && !env.UseExperimental() {
		data, readErr := os.ReadFile(filename)
		if readErr != nil {
			return nil, readErr
		}
		api, err = parser.ParseContent(string(data), filename)
	} else {
		api, err = parser.Parse(filename)
	}
	if err != nil {
		return nil, err
	}
	if err := api.Validate(); err != nil {
		return nil, err
	}
	return api, nil
}
