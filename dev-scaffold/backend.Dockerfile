FROM golang:1.27.4-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34

RUN apt-get update && export DEBIAN_FRONTEND=noninteractive \
    && apt-get install -y --no-install-recommends ffmpeg \
    && rm -rf /var/lib/apt/lists/* \
    && GOBIN=/usr/local/bin CGO_ENABLED=0 go install github.com/air-verse/air@v1.61.7

WORKDIR /workspace/backend
ENV DOKI_GO_CACHE=/workspace/backend/.cache

COPY tools/ ./tools/
COPY go.mod go.sum ./
COPY kernel/go.mod ./kernel/
COPY contracts/go.mod ./contracts/

RUN set -a && . ./tools/go.env \
    && mkdir -p "$GOCACHE" "$GOMODCACHE" "$GOTMPDIR" "$TEST_TELEMETRY_DIR" /tmp/dokidoki-dev /data \
    && printf 'off\n' > "$TEST_TELEMETRY_DIR/mode" \
    && ./tools/go --task prepare \
    && GOWORK="$GOWORK" go mod download

COPY . .

RUN ./tools/go --fast build -o /tmp/dokidoki-dev/warmup ./cmd/server \
    && rm -f /tmp/dokidoki-dev/warmup

CMD ["air", "-c", "/etc/dokidoki/air.toml"]
