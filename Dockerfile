# Builds on the machine's own processor for the one in TARGETARCH, because
# DuckDB needs a C++ compiler and emulating one takes very long.
#
# Both images are pinned, so nobody can replace them unnoticed. That also keeps
# out their updates: look up new digests before each release, with
# docker buildx imagetools inspect golang:1.27-trixie
# and the one of moby/buildkit in .github/workflows/image.yml.
FROM --platform=$BUILDPLATFORM golang:1.27-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS build
RUN apt-get update && apt-get install -y --no-install-recommends g++-x86-64-linux-gnu g++-aarch64-linux-gnu
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
# Only from here on, so that what is above runs once for both processors.
ARG TARGETARCH
# What "gocounter version" and Settings say.
ARG VERSION=dev
ARG COMMIT=
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
	case "$TARGETARCH" in amd64) cpu=x86_64 ;; arm64) cpu=aarch64 ;; *) echo "no build for $TARGETARCH" && exit 1 ;; esac && \
	CGO_ENABLED=1 GOARCH=$TARGETARCH CC=$cpu-linux-gnu-gcc CXX=$cpu-linux-gnu-g++ \
	go build -trimpath -ldflags="-s -w -X main.release=$VERSION -X main.commit=$COMMIT" -o /out/gocounter ./cmd/gocounter && mkdir /out/data

# No shell and no package manager; runs as user 65532.
FROM gcr.io/distroless/cc-debian13:nonroot@sha256:147226966a55b5d45e282d5c504872f2b0abcc2ef2a3a7eba44f8e175f872bdd
COPY --from=build /out/gocounter /gocounter
COPY --from=build --chown=65532:65532 /out/data /data
WORKDIR /data
VOLUME /data
ENV GOCOUNTER_LISTEN=:8080
EXPOSE 8080
ENTRYPOINT ["/gocounter"]
