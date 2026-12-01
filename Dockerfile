FROM alpine:3.24 AS certs
RUN apk --update add ca-certificates

# The build stage always runs on the native platform of the build host and
# cross-compiles for the target platform. This avoids (very slow) QEMU
# emulation of the Go compiler in multi-arch builds.
FROM --platform=$BUILDPLATFORM golang:1.27 AS build-stage
WORKDIR /build

# Independent of the source code, therefore cached until the version changes
RUN --mount=type=cache,target=/root/.cache/go-build GO111MODULE=on go install go.opentelemetry.io/collector/cmd/builder@v0.155.0

# Dependencies are only downloaded again if go.mod or go.sum change
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build \
    GOOS=${TARGETOS} GOARCH=${TARGETARCH} CGO_ENABLED=0 builder --config builder-config.yaml

FROM gcr.io/distroless/base:latest

ARG USER_UID=10001
USER ${USER_UID}

COPY ./collector-config-default.yaml /otelcol/collector-config.yaml
COPY --from=certs /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --chmod=755 --from=build-stage /build/cmd/explorviz-otelcol /otelcol

ENTRYPOINT ["/otelcol/explorviz-otelcol"]
CMD ["--config", "/otelcol/collector-config.yaml"]

EXPOSE 4317 4318 12001
