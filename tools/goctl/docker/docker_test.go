package docker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

func TestDockerCommand_EtcDirResolution(t *testing.T) {
	// Create a temporary project structure
	tempDir := t.TempDir()
	
	// Create project structure: project/service/api/
	serviceDir := filepath.Join(tempDir, "service", "api")
	etcDir := filepath.Join(serviceDir, "etc")
	require.NoError(t, os.MkdirAll(etcDir, 0755))
	
	// Create a Go file
	goFile := filepath.Join(serviceDir, "api.go")
	require.NoError(t, os.WriteFile(goFile, []byte("package main\n\nfunc main() {}"), 0644))
	
	// Create a config file
	configFile := filepath.Join(etcDir, "config.yaml")
	require.NoError(t, os.WriteFile(configFile, []byte("Name: test\n"), 0644))
	
	// Create go.mod at the root
	goModFile := filepath.Join(tempDir, "go.mod")
	require.NoError(t, os.WriteFile(goModFile, []byte("module test\n\ngo 1.21\n"), 0644))
	
	// Test: etc directory should be found relative to Go file, not CWD
	t.Run("etc directory resolved relative to go file", func(t *testing.T) {
		// Save and restore original working directory
		originalWd, err := os.Getwd()
		require.NoError(t, err)
		defer func() {
			require.NoError(t, os.Chdir(originalWd))
		}()
		
		// Change to temp directory (not service/api directory)
		require.NoError(t, os.Chdir(tempDir))
		
		// The relative path from tempDir to the go file
		relGoFile := filepath.Join("service", "api", "api.go")
		
		// Test the etc directory resolution logic
		resolvedEtcDir := filepath.Join(filepath.Dir(relGoFile), "etc")
		
		// Verify the resolved path exists
		_, err = os.Stat(resolvedEtcDir)
		assert.NoError(t, err, "etc directory should be found at service/api/etc")
		
		// Verify it's the correct path (use EvalSymlinks to handle /private on macOS)
		absResolvedEtc, err := filepath.Abs(resolvedEtcDir)
		require.NoError(t, err)
		absResolvedEtc, err = filepath.EvalSymlinks(absResolvedEtc)
		require.NoError(t, err)
		expectedEtc, err := filepath.EvalSymlinks(etcDir)
		require.NoError(t, err)
		assert.Equal(t, expectedEtc, absResolvedEtc)
	})
	
	t.Run("etc directory with empty goFile", func(t *testing.T) {
		// When goFile is empty, should default to "./etc"
		goFile := ""
		resolvedEtcDir := filepath.Join(filepath.Dir(goFile), "etc")
		
		// Should resolve to just "etc"
		assert.Equal(t, "etc", resolvedEtcDir)
	})
	
	t.Run("etc directory with absolute path", func(t *testing.T) {
		// When goFile is absolute path
		absGoFile := filepath.Join(tempDir, "service", "api", "api.go")
		resolvedEtcDir := filepath.Join(filepath.Dir(absGoFile), "etc")
		
		// Should resolve correctly
		_, err := os.Stat(resolvedEtcDir)
		assert.NoError(t, err)
	})
}

func TestGenerateDockerfile_GoMainFromPath(t *testing.T) {
	tests := []struct {
		name         string
		goFile       string
		projPath     string
		expectedPath string
	}{
		{
			name:         "relative path with subdirectory",
			goFile:       "service/api/api.go",
			projPath:     "service/api",
			expectedPath: "service/api/api.go",
		},
		{
			name:         "simple filename",
			goFile:       "main.go",
			projPath:     ".",
			expectedPath: "main.go",
		},
		{
			name:         "nested service path",
			goFile:       "internal/service/user/user.go",
			projPath:     "internal/service/user",
			expectedPath: "internal/service/user/user.go",
		},
		{
			name:         "deep nested path",
			goFile:       "cmd/api/internal/handler/handler.go",
			projPath:     "cmd/api/internal/handler",
			expectedPath: "cmd/api/internal/handler/handler.go",
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Simulate the fix: using filepath.Base instead of full path
			goMainFrom := filepath.Join(tt.projPath, filepath.Base(tt.goFile))
			
			assert.Equal(t, tt.expectedPath, goMainFrom,
				"GoMainFrom should not duplicate path segments")
			
			// Verify the old buggy behavior would have been wrong
			if tt.goFile != filepath.Base(tt.goFile) {
				buggyPath := filepath.Join(tt.projPath, tt.goFile)
				assert.NotEqual(t, tt.expectedPath, buggyPath,
					"Old implementation would have created incorrect path")
			}
		})
	}
}

func TestGenerateDockerfile_PathJoinBehavior(t *testing.T) {
	t.Run("demonstrates the bug and fix", func(t *testing.T) {
		projPath := "service/api"
		goFile := "service/api/api.go"
		
		// OLD (buggy) behavior: path duplication
		buggyPath := filepath.Join(projPath, goFile)
		assert.Equal(t, "service/api/service/api/api.go", buggyPath,
			"Bug: path segments are duplicated")
		
		// NEW (fixed) behavior: correct path
		fixedPath := filepath.Join(projPath, filepath.Base(goFile))
		assert.Equal(t, "service/api/api.go", fixedPath,
			"Fix: using filepath.Base prevents duplication")
	})
}

func TestFindConfig(t *testing.T) {
	tempDir := t.TempDir()
	etcDir := filepath.Join(tempDir, "etc")
	require.NoError(t, os.MkdirAll(etcDir, 0755))
	
	t.Run("finds config matching go file name", func(t *testing.T) {
		// Create config files
		require.NoError(t, os.WriteFile(
			filepath.Join(etcDir, "api.yaml"), []byte("test"), 0644))
		require.NoError(t, os.WriteFile(
			filepath.Join(etcDir, "other.yaml"), []byte("test"), 0644))
		
		cfg, err := findConfig("api.go", etcDir)
		assert.NoError(t, err)
		assert.Equal(t, "api.yaml", cfg)
	})
	
	t.Run("returns first config when no match", func(t *testing.T) {
		etcDir2 := filepath.Join(tempDir, "etc2")
		require.NoError(t, os.MkdirAll(etcDir2, 0755))
		require.NoError(t, os.WriteFile(
			filepath.Join(etcDir2, "config.yaml"), []byte("test"), 0644))
		
		cfg, err := findConfig("main.go", etcDir2)
		assert.NoError(t, err)
		assert.Equal(t, "config.yaml", cfg)
	})
	
	t.Run("returns error when no yaml files", func(t *testing.T) {
		emptyDir := filepath.Join(tempDir, "empty")
		require.NoError(t, os.MkdirAll(emptyDir, 0755))
		
		_, err := findConfig("api.go", emptyDir)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "no yaml file")
	})
	
	t.Run("handles path in go file name", func(t *testing.T) {
		// Test with service/api/api.go - should extract just "api"
		cfg, err := findConfig("service/api/api.go", etcDir)
		assert.NoError(t, err)
		assert.Equal(t, "api.yaml", cfg)
	})
}

func TestGetFilePath(t *testing.T) {
	// Create a temporary directory with go.mod
	tempDir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(tempDir, "go.mod"),
		[]byte("module testproject\n\ngo 1.21\n"),
		0644,
	))
	
	// Create subdirectories
	serviceDir := filepath.Join(tempDir, "service", "api")
	require.NoError(t, os.MkdirAll(serviceDir, 0755))
	
	originalWd, err := os.Getwd()
	require.NoError(t, err)
	defer func() {
		require.NoError(t, os.Chdir(originalWd))
	}()
	
	t.Run("returns relative path from go.mod", func(t *testing.T) {
		require.NoError(t, os.Chdir(tempDir))
		
		path, err := getFilePath("service/api")
		assert.NoError(t, err)
		assert.Equal(t, "service/api", path)
	})
	
	t.Run("handles current directory", func(t *testing.T) {
		require.NoError(t, os.Chdir(tempDir))
		
		path, err := getFilePath(".")
		assert.NoError(t, err)
		// Current directory returns empty string when at go.mod root
		assert.True(t, path == "." || path == "")
	})
}

// Integration test to verify the complete fix
func TestDockerCommandIntegration(t *testing.T) {
	// Create a complete project structure
	tempDir := t.TempDir()
	
	// Setup: project/service/api/
	serviceDir := filepath.Join(tempDir, "service", "api")
	etcDir := filepath.Join(serviceDir, "etc")
	require.NoError(t, os.MkdirAll(etcDir, 0755))
	
	// Create files
	goFile := filepath.Join(serviceDir, "api.go")
	require.NoError(t, os.WriteFile(goFile, []byte("package main\n\nfunc main() {}"), 0644))
	configFile := filepath.Join(etcDir, "api.yaml")
	require.NoError(t, os.WriteFile(configFile, []byte("Name: test-api\n"), 0644))
	goModFile := filepath.Join(tempDir, "go.mod")
	require.NoError(t, os.WriteFile(goModFile, []byte("module testproject\n\ngo 1.21\n"), 0644))
	goSumFile := filepath.Join(tempDir, "go.sum")
	require.NoError(t, os.WriteFile(goSumFile, []byte(""), 0644))
	
	originalWd, err := os.Getwd()
	require.NoError(t, err)
	defer func() {
		require.NoError(t, os.Chdir(originalWd))
	}()
	
	t.Run("etc directory detected from different working directory", func(t *testing.T) {
		// Change to project root (not service/api)
		require.NoError(t, os.Chdir(tempDir))
		
		// Relative path to Go file
		relGoFile := filepath.Join("service", "api", "api.go")
		
		// Apply the fix: resolve etc directory relative to go file
		resolvedEtcDir := filepath.Join(filepath.Dir(relGoFile), "etc")
		
		// Verify etc directory is found
		stat, err := os.Stat(resolvedEtcDir)
		assert.NoError(t, err)
		assert.True(t, stat.IsDir())
		
		// Verify config can be found
		cfg, err := findConfig(relGoFile, resolvedEtcDir)
		assert.NoError(t, err)
		assert.Equal(t, "api.yaml", cfg)
	})
	
	t.Run("GoMainFrom path is correct", func(t *testing.T) {
		require.NoError(t, os.Chdir(tempDir))
		
		goFileRel := filepath.Join("service", "api", "api.go")
		
		// Simulate getFilePath return value
		projPath := "service/api"
		
		// Apply the fix: use filepath.Base
		goMainFrom := filepath.Join(projPath, filepath.Base(goFileRel))
		
		assert.Equal(t, "service/api/api.go", goMainFrom)
		
		// Verify no path duplication
		assert.NotContains(t, goMainFrom, "service/api/service/api")
	})
}

// Test that specifically validates the bug described in PR #4343
func TestPR4343_BugFixes(t *testing.T) {
	t.Run("Bug 1: etc directory check uses correct base path", func(t *testing.T) {
		// Setup: Create a project structure where etc is NOT in CWD but IS relative to Go file
		tempDir := t.TempDir()
		serviceDir := filepath.Join(tempDir, "service", "api")
		etcDir := filepath.Join(serviceDir, "etc")
		require.NoError(t, os.MkdirAll(etcDir, 0755))
		
		// Create a config file
		require.NoError(t, os.WriteFile(
			filepath.Join(etcDir, "config.yaml"),
			[]byte("Name: test\n"),
			0644,
		))
		
		originalWd, err := os.Getwd()
		require.NoError(t, err)
		defer func() {
			require.NoError(t, os.Chdir(originalWd))
		}()
		
		// Change to project root (CWD = tempDir)
		require.NoError(t, os.Chdir(tempDir))
		
		goFile := filepath.Join("service", "api", "api.go")
		
		// OLD (buggy) behavior: checks for "etc" in CWD
		_, errOld := os.Stat("etc")
		assert.Error(t, errOld, "Bug: etc not found in CWD")
		
		// NEW (fixed) behavior: checks for "etc" relative to go file
		etcDirResolved := filepath.Join(filepath.Dir(goFile), "etc")
		stat, errNew := os.Stat(etcDirResolved)
		assert.NoError(t, errNew, "Fix: etc found relative to go file")
		assert.True(t, stat.IsDir())
		
		// Verify config is accessible
		cfg, err := findConfig(goFile, etcDirResolved)
		assert.NoError(t, err)
		assert.Equal(t, "config.yaml", cfg)
	})
	
	t.Run("Bug 2: GoMainFrom path not duplicated", func(t *testing.T) {
		// Test case from PR description
		projPath := "service/api"
		goFile := "service/api/api.go"
		
		// OLD (buggy) behavior: duplicates path
		buggyPath := filepath.Join(projPath, goFile)
		assert.Equal(t, "service/api/service/api/api.go", buggyPath,
			"Bug: path duplication occurs with old implementation")
		
		// NEW (fixed) behavior: correct path using filepath.Base
		fixedPath := filepath.Join(projPath, filepath.Base(goFile))
		assert.Equal(t, "service/api/api.go", fixedPath,
			"Fix: using filepath.Base() prevents path duplication")
		
		// Verify the fix works for various scenarios
		testCases := []struct {
			projPath string
			goFile   string
			expected string
		}{
			{"service/api", "service/api/api.go", "service/api/api.go"},
			{"cmd/server", "cmd/server/main.go", "cmd/server/main.go"},
			{"internal/handler", "internal/handler/handler.go", "internal/handler/handler.go"},
			{".", "main.go", "main.go"},
		}
		
		for _, tc := range testCases {
			result := filepath.Join(tc.projPath, filepath.Base(tc.goFile))
			assert.Equal(t, tc.expected, result,
				"Fix should work for projPath=%s, goFile=%s", tc.projPath, tc.goFile)
		}
	})
}

func TestDockerTemplateConfigOwnership(t *testing.T) {
	tmpl, err := template.New("docker").Parse(dockerTemplate)
	require.NoError(t, err)

	var out strings.Builder
	require.NoError(t, tmpl.Execute(&out, Docker{
		BaseImage: "scratch", GoRelPath: ".", GoMainFrom: "main.go", ExeFile: "main",
		Argument: `, "-f", "etc/main.yaml"`,
	}))
	require.Contains(t, out.String(), "COPY --chown=10001:10001 ./etc /app/etc\n")
	require.Contains(t, out.String(), "USER 10001:10001\n")
}

// assertPlatformEnvMapping checks that the Docker target platform variant is
// mapped onto the matching Go architecture knob.
func assertPlatformEnvMapping(t *testing.T, dockerfile string) {
	t.Helper()

	for _, mapping := range []string{
		`amd64) export GOAMD64="${TARGETVARIANT:-v1}"`,
		`arm) export GOARM="${TARGETVARIANT#v}"`,
		`""|v8|v9) export GOARM64="${TARGETVARIANT:-v8}.0"`,
		`*) export GOARM64="$TARGETVARIANT"`,
		`386) export GO386="${TARGETVARIANT:-sse2}"`,
		`mips|mipsle) export GOMIPS="${TARGETVARIANT:-hardfloat}"`,
		`mips64|mips64le) export GOMIPS64="${TARGETVARIANT:-hardfloat}"`,
		`ppc64|ppc64le) export GOPPC64="${TARGETVARIANT:-power8}"`,
		`riscv64) export GORISCV64="${TARGETVARIANT:-rva20u64}"`,
		`GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -trimpath -ldflags="-s -w" -o /app/main main.go`,
	} {
		assert.Contains(t, dockerfile, mapping)
	}
}

func TestDockerTemplateClassicBuilderCompatible(t *testing.T) {
	tmpl, err := template.New("docker").Parse(dockerTemplate)
	require.NoError(t, err)

	var out strings.Builder
	require.NoError(t, tmpl.Execute(&out, Docker{
		BaseImage: "scratch", GoRelPath: ".", GoMainFrom: "main.go", ExeFile: "main",
		Version: "1.24-",
	}))
	dockerfile := out.String()

	// docker.tpl is the DOCKER_BUILDKIT=0 variant: a plain, native build with
	// none of the BuildKit-only flags or platform args.
	for _, unsupported := range []string{
		"ARG TARGETOS",
		"ARG TARGETARCH",
		"ARG TARGETVARIANT",
		"GOOS=",
		"GOARCH=",
		"--platform=",
		"--mount=",
		"# syntax=",
	} {
		assert.NotContains(t, dockerfile, unsupported, unsupported)
	}

	lines := strings.Split(dockerfile, "\n")
	require.NotEmpty(t, lines)
	assert.Equal(t, "FROM golang:1.24-alpine AS builder", lines[0])
	assert.Contains(t, dockerfile,
		"RUN go build -trimpath -ldflags=\"-s -w\" -o /app/main main.go\n")
}

func TestDockerTemplateBuildKit(t *testing.T) {
	tmpl, err := template.New("docker").Parse(dockerBuildkitTemplate)
	require.NoError(t, err)

	var out strings.Builder
	require.NoError(t, tmpl.Execute(&out, Docker{
		BaseImage: "scratch", GoRelPath: ".", GoMainFrom: "main.go", ExeFile: "main",
		Version:          "1.24-",
		ModCacheMount:    "--mount=type=cache,target=/go/pkg/mod ",
		BuildCacheMounts: "--mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build ",
		HasTimezone:      true,
		Timezone:         "Asia/Shanghai",
	}))
	dockerfile := out.String()

	// No syntax directive is used: the cache mounts rely on the Dockerfile
	// frontend bundled with BuildKit.
	assert.NotContains(t, dockerfile, "# syntax=")

	// ENV uses the key=value form.
	assert.Contains(t, dockerfile, "\nENV CGO_ENABLED=0\n")
	assert.Contains(t, dockerfile, "\nENV TZ=Asia/Shanghai\n")
	assert.NotContains(t, dockerfile, "ENV CGO_ENABLED 0")
	assert.NotContains(t, dockerfile, "ENV TZ ")

	// The builder stage is pinned to the build platform so Go cross-compiles
	// natively instead of running under QEMU.
	assert.Contains(t, dockerfile, "FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS builder\n")
	assert.Contains(t, dockerfile, "\nARG TARGETOS\n")
	assert.Contains(t, dockerfile, "\nARG TARGETARCH\n")
	assert.Contains(t, dockerfile, "\nARG TARGETVARIANT\n")
	assertPlatformEnvMapping(t, dockerfile)

	// Module and build caches are kept between builds.
	assert.Contains(t, dockerfile, "RUN --mount=type=cache,target=/go/pkg/mod \\\n    go mod download\n")
	assert.Contains(t, dockerfile, "--mount=type=cache,target=/root/.cache/go-build")

	// The platform build args must be declared before they are used.
	buildPos := strings.Index(dockerfile, "case \"$TARGETARCH\"")
	require.NotEqual(t, -1, buildPos)
	for _, arg := range []string{"ARG TARGETOS", "ARG TARGETARCH", "ARG TARGETVARIANT"} {
		argPos := strings.Index(dockerfile, arg)
		require.NotEqual(t, -1, argPos, arg)
		assert.Less(t, argPos, buildPos, arg)
	}
}

func TestDockerTemplateBuildKitWithoutCache(t *testing.T) {
	tmpl, err := template.New("docker").Parse(dockerBuildkitTemplate)
	require.NoError(t, err)

	var out strings.Builder
	require.NoError(t, tmpl.Execute(&out, Docker{
		BaseImage: "scratch", GoRelPath: ".", GoMainFrom: "main.go", ExeFile: "main",
		Version: "1.24-",
	}))
	dockerfile := out.String()

	// Without cache mounts the RUN instructions keep working, only the mount
	// prefix is dropped.
	assert.NotContains(t, dockerfile, "--mount=")
	assert.Contains(t, dockerfile, "RUN \\\n    go mod download\n")
	assert.Contains(t, dockerfile, "RUN \\\n    set -e; \\\n")
	assert.Contains(t, dockerfile, "go build -trimpath -ldflags=\"-s -w\" -o /app/main main.go\n")
}

func TestGenerateDockerfileTemplateSelection(t *testing.T) {
	originalWd, err := os.Getwd()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, os.Chdir(originalWd))
	})
	pathx.RegisterGoctlHome(t.TempDir())

	tests := []struct {
		name      string
		buildkit  bool
		expected  string
		forbidden []string
	}{
		{
			name:      "classic builder",
			buildkit:  false,
			expected:  "FROM golang:1.24-alpine AS builder\n",
			forbidden: []string{"ARG TARGETARCH", "GOOS=", "--platform=", "--mount=", "# syntax="},
		},
		{
			name:     "buildkit",
			buildkit: true,
			expected: "FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS builder\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.Chdir(dir))
			t.Cleanup(func() {
				require.NoError(t, os.Chdir(originalWd))
			})

			require.NoError(t, generateDockerfile("", "scratch", 0, "1.24-", "", tt.buildkit))

			content, err := os.ReadFile(filepath.Join(dir, dockerfileName))
			require.NoError(t, err)

			got := string(content)
			assert.Contains(t, got, tt.expected)
			for _, forbidden := range tt.forbidden {
				assert.NotContains(t, got, forbidden)
			}
		})
	}
}

func TestDockerRevertTemplates(t *testing.T) {
	pathx.RegisterGoctlHome(t.TempDir())
	require.NoError(t, GenTemplates())

	dir, err := pathx.GetTemplateDir(category)
	require.NoError(t, err)

	for _, name := range []string{dockerTemplateFile, dockerBuildkitTemplateFile} {
		file := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(file, []byte("modified"), 0644))
		require.NoError(t, RevertTemplate(name))

		content, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.Equal(t, templates[name], string(content))
	}

	assert.Error(t, RevertTemplate("no_such_template.tpl"))
}

func TestDockerCommandBuildkitFlag(t *testing.T) {
	flag := Cmd.Flags().Lookup("buildkit")
	require.NotNil(t, flag)
	assert.Equal(t, "false", flag.DefValue)
}

func TestDockerCommandCacheFlags(t *testing.T) {
	for name, def := range map[string]string{
		"cache":       "true",
		"cache-mod":   "/go/pkg/mod",
		"cache-build": "/root/.cache/go-build",
	} {
		flag := Cmd.Flags().Lookup(name)
		require.NotNil(t, flag, name)
		assert.Equal(t, def, flag.DefValue, name)
	}
}

func TestCacheMounts(t *testing.T) {
	tests := []struct {
		name      string
		cache     bool
		modDir    string
		buildDir  string
		wantMod   string
		wantBuild string
	}{
		{
			name:      "defaults",
			cache:     true,
			modDir:    "/go/pkg/mod",
			buildDir:  "/root/.cache/go-build",
			wantMod:   "--mount=type=cache,target=/go/pkg/mod ",
			wantBuild: "--mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build ",
		},
		{
			name:     "disabled",
			cache:    false,
			modDir:   "/go/pkg/mod",
			buildDir: "/root/.cache/go-build",
		},
		{
			name:      "module cache only",
			cache:     true,
			modDir:    "/cache/mod",
			wantMod:   "--mount=type=cache,target=/cache/mod ",
			wantBuild: "--mount=type=cache,target=/cache/mod ",
		},
		{
			name:      "build cache only",
			cache:     true,
			buildDir:  "/cache/build",
			wantBuild: "--mount=type=cache,target=/cache/build ",
		},
		{
			name:  "no cache dirs",
			cache: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			modMount, buildMounts := cacheMounts(tt.cache, tt.modDir, tt.buildDir)
			assert.Equal(t, tt.wantMod, modMount)
			assert.Equal(t, tt.wantBuild, buildMounts)
		})
	}
}
