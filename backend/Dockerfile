FROM --platform=$BUILDPLATFORM golang:1.27.4-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34 AS build
WORKDIR /src
ENV DOKI_GO_CACHE=/src/.cache
COPY tools/ ./tools/
COPY go.mod go.sum ./
COPY kernel/go.mod ./kernel/
COPY contracts/go.mod ./contracts/
RUN set -a && . ./tools/go.env \
    && mkdir -p "$GOTMPDIR" "$TEST_TELEMETRY_DIR" dist /src/empty-data \
    && printf 'off\n' > "$TEST_TELEMETRY_DIR/mode" \
    && GOWORK=off go run ./tools/devgo --workspace \
    && go mod download
COPY cmd/ ./cmd/
COPY kernel/ ./kernel/
COPY contracts/ ./contracts/
COPY extensions/ ./extensions/
ARG TARGETOS
ARG TARGETARCH
ARG CMD=server
ARG VERSION=dev
RUN set -a && . ./tools/go.env \
    && GOWORK=off go run ./tools/devgo --workspace check -goos "$TARGETOS" -goarch "$TARGETARCH" \
    && GOOS="$TARGETOS" GOARCH="$TARGETARCH" CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false \
    -ldflags="-w -X github.com/reina0721/dokidoki/backend/contracts/infra/release.stampedVersion=${VERSION} -X github.com/reina0721/dokidoki/backend/contracts/infra/release.stampedComponent=dokidoki-${CMD}" \
    -o /src/dist/dokidoki "./cmd/${CMD}"

FROM debian:bookworm-slim AS media-worker
RUN apt-get update && export DEBIAN_FRONTEND=noninteractive \
    && apt-get install -y --no-install-recommends ca-certificates ffmpeg \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd -g 65532 nonroot && useradd -u 65532 -g 65532 -d /data -s /usr/sbin/nologin nonroot \
    && mkdir -p /data && chown 65532:65532 /data
COPY --from=build /src/dist/dokidoki /dokidoki
ENV DATA_DIR=/data
USER 65532:65532
ENTRYPOINT ["/dokidoki"]

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS runtime
COPY --from=build /src/dist/dokidoki /dokidoki
COPY --from=build --chown=65532:65532 /src/empty-data /data
ENV DATA_DIR=/data
ENV JOBS_MEDIA_ENABLED=false
EXPOSE 30000
HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/dokidoki", "-healthcheck"]
ENTRYPOINT ["/dokidoki"]
