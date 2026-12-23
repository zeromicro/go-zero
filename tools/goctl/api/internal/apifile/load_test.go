package apifile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
)

func TestLoad(t *testing.T) {
	_, err := Load("", true)
	require.EqualError(t, err, "missing -api")

	for _, mode := range []string{env.ExperimentalOn, env.ExperimentalOff} {
		t.Run(mode, func(t *testing.T) {
			env.Set(t, env.GoctlExperimental, mode)
			file := filepath.Join(t.TempDir(), "demo.api")
			_, err := Load(file, true)
			require.Error(t, err)

			require.NoError(t, os.WriteFile(file, []byte("service {"), 0644))
			_, err = Load(file, true)
			require.Error(t, err)

			require.NoError(t, os.WriteFile(file, []byte("type User {}\n"), 0644))
			_, err = Load(file, true)
			require.ErrorIs(t, err, spec.ErrMissingService)

			// Only the Go generator should reject colliding handler filenames.
			const source = `service demo-api {
 @handler GetUser
 get /user
 @handler GetUserHandler
 get /profile
}
`
			require.NoError(t, os.WriteFile(file, []byte(source), 0644))
			for _, quiet := range []bool{false, true} {
				api, err := Load(file, quiet)
				require.NoError(t, err)
				require.Len(t, api.Service.Routes(), 2)
			}
		})
	}
}
