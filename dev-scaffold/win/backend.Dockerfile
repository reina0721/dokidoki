FROM golang:1.27.4-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34 AS winsync-builder

WORKDIR /src
COPY --from=winscaffold winsync.go ./winsync.go
RUN go mod init dokidoki.local/winsync \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /usr/local/bin/winsync ./winsync.go

FROM golang:1.27.4-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34

RUN apt-get update && export DEBIAN_FRONTEND=noninteractive \
    && apt-get install -y --no-install-recommends ffmpeg \
    && rm -rf /var/lib/apt/lists/* \
    && GOBIN=/usr/local/bin CGO_ENABLED=0 go install github.com/air-verse/air@v1.61.7

COPY --from=winsync-builder /usr/local/bin/winsync /usr/local/bin/winsync

WORKDIR /workspace/backend
ENV DOKI_GO_CACHE=/workspace/backend/.cache

COPY tools/ ./tools/
COPY go.mod go.sum ./
COPY kernel/go.mod ./kernel/
COPY contracts/go.mod ./contracts/

RUN set -a && . ./tools/go.env \
    && mkdir -p "$GOCACHE" "$GOMODCACHE" "$GOTMPDIR" "$TEST_TELEMETRY_DIR" /tmp/dokidoki-dev /data /etc/dokidoki \
    && printf 'off\n' > "$TEST_TELEMETRY_DIR/mode" \
    && ./tools/go --task prepare \
    && GOWORK="$GOWORK" go mod download

COPY . .

RUN ./tools/go --fast build -o /tmp/dokidoki-dev/warmup ./cmd/server \
    && rm -f /tmp/dokidoki-dev/warmup

CMD ["winsync", \
  "-name=backend", \
  "-src=/mnt/host-src", \
  "-dst=/workspace/backend", \
  "-ignore-dir=.git,node_modules,dist,/.cache,/data,/docs,/tests", \
  "-ignore-suffix=_test.go,.md,.swp,.swo,.tmp,~", \
  "-extra-file=/mnt/host-air.toml:/etc/dokidoki/air.toml:restart", \
  "-hook=go.mod,go.sum,kernel/go.mod,contracts/go.mod=>set -a && . ./tools/go.env && ./tools/go --task prepare && go mod download", \
  "--", \
  "air", "-c", "/etc/dokidoki/air.toml"]
