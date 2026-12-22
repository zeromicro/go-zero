package kube

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

func TestDeploymentCommandRemoteTemplates(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}

	oldOutput, oldTargetPort := varStringO, varIntTargetPort
	pathx.RegisterGoctlHome(t.TempDir())
	oldHome, oldRemote, oldBranch := varStringHome, varStringRemote, varStringBranch
	t.Cleanup(func() {
		pathx.RegisterGoctlHome("")
		varStringO, varIntTargetPort = oldOutput, oldTargetPort
		varStringHome, varStringRemote, varStringBranch = oldHome, oldRemote, oldBranch
	})

	varStringO = filepath.Join(t.TempDir(), "deployment.yaml")
	varStringHome = t.TempDir()
	repo := filepath.Join(t.TempDir(), "templates")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	require.NoError(t, os.MkdirAll(filepath.Join(repo, category), 0755))
	const custom = "name: custom\n"
	require.NoError(t, os.WriteFile(filepath.Join(repo, category, deployTemplateFile), []byte(custom), 0644))
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", out)
	}
	git("init", "-q", "-b", "custom")
	git("add", category)
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")

	for _, tc := range []struct{ remote, branch string }{
		{repo + ".missing", ""},
		{repo, "missing"},
	} {
		varStringRemote, varStringBranch = tc.remote, tc.branch
		err := deploymentCommand(nil, nil)
		require.ErrorContains(t, err, "clone kube templates")
		var exit *exec.ExitError
		require.ErrorAs(t, err, &exit)
		require.NoFileExists(t, varStringO)
	}

	varStringRemote, varStringBranch = repo, "custom"
	require.NoError(t, deploymentCommand(nil, nil))
	data, err := os.ReadFile(varStringO)
	require.NoError(t, err)
	require.Equal(t, custom, string(data))
}
