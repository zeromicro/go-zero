package kube

import (
	"bytes"
	"testing"
	"text/template"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v2"
)

func TestWorkloadTemplateSecurityContext(t *testing.T) {
	tests := []struct {
		name     string
		template string
		podPath  []string
	}{
		{"deployment", deploymentTemplate, []string{"spec", "template", "spec"}},
		{"job", jobTemplate, []string{"spec", "jobTemplate", "spec", "template", "spec"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tmpl, err := template.New(test.name).Parse(test.template)
			require.NoError(t, err)

			for _, account := range []string{"", "service-account"} {
				var out bytes.Buffer
				err = tmpl.Execute(&out, struct {
					Deployment
					SuccessfulJobsHistoryLimit int
					Schedule                   string
					ServiceName                string
				}{
					Deployment: Deployment{
						Name: "service", Namespace: "default", Image: "example/service",
						ServiceAccount: account, Secret: "registry-secret",
					},
					SuccessfulJobsHistoryLimit: 1,
					Schedule:                   "0 0 * * *",
					ServiceName:                "logs",
				})
				require.NoError(t, err)

				var pod map[any]any
				require.NoError(t, yaml.NewDecoder(&out).Decode(&pod))
				for _, key := range test.podPath {
					require.IsType(t, map[any]any{}, pod[key])
					pod = pod[key].(map[any]any)
				}

				if account == "" {
					require.NotContains(t, pod, "serviceAccountName")
				} else {
					require.Equal(t, account, pod["serviceAccountName"])
				}
				require.Equal(t, map[any]any{
					"runAsNonRoot": true, "runAsUser": 10001, "runAsGroup": 10001, "fsGroup": 10001,
					"seccompProfile": map[any]any{"type": "RuntimeDefault"},
				}, pod["securityContext"])

				require.IsType(t, []any{}, pod["containers"])
				containers := pod["containers"].([]any)
				require.Len(t, containers, 1)
				require.IsType(t, map[any]any{}, containers[0])
				container := containers[0].(map[any]any)
				require.Equal(t, map[any]any{
					"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true,
					"capabilities": map[any]any{"drop": []any{"ALL"}},
				}, container["securityContext"])
				require.Equal(t, []any{
					map[any]any{"name": "tmp", "mountPath": "/tmp"},
				}, container["volumeMounts"])
				require.Equal(t, []any{
					map[any]any{"name": "tmp", "emptyDir": map[any]any{}},
				}, pod["volumes"])
			}
		})
	}
}

func TestDeploymentTemplateLowPorts(t *testing.T) {
	tmpl, err := template.New("deployment").Parse(deploymentTemplate)
	require.NoError(t, err)

	tests := []struct {
		name       string
		port       int
		targetPort int
		threshold  string
	}{
		{"low container port", 80, 8080, "80"},
		{"low target port", 8080, 443, "443"},
		{"two low ports", 443, 80, "80"},
		{"unprivileged ports", 1024, 8080, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			require.NoError(t, tmpl.Execute(&out, Deployment{
				Name: "service", Namespace: "default", Image: "example/service",
				Port: test.port, TargetPort: test.targetPort,
			}))

			var deployment struct {
				Spec struct {
					Template struct {
						Spec struct {
							SecurityContext struct {
								Sysctls []map[string]string
							} `yaml:"securityContext"`
						}
					}
				}
			}
			require.NoError(t, yaml.NewDecoder(&out).Decode(&deployment))
			sysctls := deployment.Spec.Template.Spec.SecurityContext.Sysctls
			if test.threshold == "" {
				require.Empty(t, sysctls)
				return
			}

			require.Equal(t, []map[string]string{{
				"name":  "net.ipv4.ip_unprivileged_port_start",
				"value": test.threshold,
			}}, sysctls)
		})
	}
}
