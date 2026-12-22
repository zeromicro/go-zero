package util

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

func TestPrepareTemplates(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}
	home := t.TempDir()
	t.Cleanup(func() { pathx.RegisterGoctlHome("") })
	require.NoError(t, PrepareTemplates(home, "", ""))
	current, err := pathx.GetGoctlHome()
	require.NoError(t, err)
	require.Equal(t, home, current)

	repo := filepath.Join(t.TempDir(), "templates")
	require.NoError(t, exec.Command("git", "init", "-q", repo).Run())
	err = PrepareTemplates(home, repo, "missing-branch")
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	current, err = pathx.GetGoctlHome()
	require.NoError(t, err)
	require.Equal(t, home, current)

	require.NoError(t, PrepareTemplates(home, repo, ""))
	current, err = pathx.GetGoctlHome()
	require.NoError(t, err)
	require.NotEqual(t, home, current)
	require.DirExists(t, filepath.Join(current, ".git"))
}
