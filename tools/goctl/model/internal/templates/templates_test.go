package templates

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

func TestPrepare(t *testing.T) {
	home := t.TempDir()
	t.Cleanup(func() { pathx.RegisterGoctlHome("") })
	require.NoError(t, Prepare(home, "", ""))
	require.NoError(t, Prepare("", "", ""))
	current, err := pathx.GetGoctlHome()
	require.NoError(t, err)
	require.Equal(t, home, current)

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", output)
	}
	git("init", "-q")
	git("checkout", "-b", "custom")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "model.tpl"), []byte("custom"), 0644))
	git("add", "model.tpl")
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")

	err = Prepare(home, repo, "missing-branch")
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	current, err = pathx.GetGoctlHome()
	require.NoError(t, err)
	require.Equal(t, home, current)

	require.NoError(t, Prepare(home, repo, "custom"))
	current, err = pathx.GetGoctlHome()
	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(current, "model.tpl"))
	require.NoError(t, err)
	require.Equal(t, "custom", string(data))
}
