# Requires BuildKit (DOCKER_BUILDKIT=1): the builder stage is pinned to the
# build platform so Go cross-compiles natively instead of running under QEMU.
# The cache mounts keep the module and build caches between builds.
FROM --platform=$BUILDPLATFORM golang:{{.Version}}alpine AS builder

LABEL stage=gobuilder

ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT

ENV CGO_ENABLED=0

{{if .HasTimezone}}
RUN apk update --no-cache && apk add --no-cache tzdata
{{- end}}

WORKDIR /build

ADD go.mod .
ADD go.sum .
RUN {{.ModCacheMount}}\
    go mod download
COPY . .

# TARGETOS/TARGETARCH select GOOS/GOARCH. TARGETVARIANT is the platform variant
# (empty when the platform has none) and only tunes the matching Go architecture
# knob, falling back to the Go defaults.
RUN {{.BuildCacheMounts}}\
    set -e; \
    case "$TARGETARCH" in \
        amd64) export GOAMD64="${TARGETVARIANT:-v1}" ;; \
        arm) export GOARM="${TARGETVARIANT#v}" ;; \
        arm64) \
            case "$TARGETVARIANT" in \
                ""|v8|v9) export GOARM64="${TARGETVARIANT:-v8}.0" ;; \
                *) export GOARM64="$TARGETVARIANT" ;; \
            esac ;; \
        386) export GO386="${TARGETVARIANT:-sse2}" ;; \
        mips|mipsle) export GOMIPS="${TARGETVARIANT:-hardfloat}" ;; \
        mips64|mips64le) export GOMIPS64="${TARGETVARIANT:-hardfloat}" ;; \
        ppc64|ppc64le) export GOPPC64="${TARGETVARIANT:-power8}" ;; \
        riscv64) export GORISCV64="${TARGETVARIANT:-rva20u64}" ;; \
    esac; \
    GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -trimpath -ldflags="-s -w" -o /app/{{.ExeFile}} {{.GoMainFrom}}


FROM {{.BaseImage}}

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
{{if .HasTimezone -}}
COPY --from=builder /usr/share/zoneinfo/{{.Timezone}} /usr/share/zoneinfo/{{.Timezone}}
ENV TZ={{.Timezone}}
{{end}}
WORKDIR /app
COPY --from=builder /app/{{.ExeFile}} /app/{{.ExeFile}}
{{if .Argument -}}
COPY --chown=10001:10001 {{.GoRelPath}}/etc /app/etc
{{- end}}
{{if .HasPort}}
EXPOSE {{.Port}}
{{end}}
# Default non-root UID:GID. Numeric IDs work in scratch without user or group entries.
USER 10001:10001
CMD ["./{{.ExeFile}}"{{.Argument}}]
