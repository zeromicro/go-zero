apiVersion: batch/v1
kind: CronJob
metadata:
  name: {{.Name}}
  namespace: {{.Namespace}}
spec:
  successfulJobsHistoryLimit: {{.SuccessfulJobsHistoryLimit}}
  schedule: "{{.Schedule}}"
  jobTemplate:
    spec:
      template:
        spec:{{if .ServiceAccount}}
          serviceAccountName: {{.ServiceAccount}}{{end}}
          securityContext:
            runAsNonRoot: true
            # Match the non-root UID and GID in the generated Dockerfile.
            runAsUser: 10001
            runAsGroup: 10001
            # Give this group access to writable volumes such as emptyDir.
            fsGroup: 10001
            seccompProfile:
              type: RuntimeDefault
          containers:
          - name: {{.Name}}
            image: # todo image url
            securityContext:
              allowPrivilegeEscalation: false
              readOnlyRootFilesystem: true
              capabilities:
                drop: ["ALL"]
            resources:
              requests:
                cpu: {{.RequestCpu}}m
                memory: {{.RequestMem}}Mi
              limits:
                cpu: {{.LimitCpu}}m
                memory: {{.LimitMem}}Mi
            command:
            - ./{{.ServiceName}}
            - -f
            - ./{{.Name}}.yaml
            volumeMounts:
            - name: logs
              mountPath: /app/logs
            - name: tmp
              mountPath: /tmp
          imagePullSecrets:
          - name: # registry secret, if no, remove this
          restartPolicy: OnFailure
          volumes:
          - name: logs
            emptyDir: {}
          - name: tmp
            emptyDir: {}
