FROM --platform=$BUILDPLATFORM golang:1.27.4-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34 AS build
WORKDIR /src
ENV DOKI_GO_CACHE=/src/.cache
COPY tools/ ./tools/
COPY go.mod go.sum ./
COPY kernel/go.mod ./kernel/
COPY contracts/go.mod ./contracts/
RUN set -a && . ./tools/go.env \
    && mkdir -p "$GOTMPDIR" "$TEST_TELEMETRY_DIR" dist \
    && printf 'off\n' > "$TEST_TELEMETRY_DIR/mode" \
    && GOWORK=off go run ./tools/devgo --workspace \
    && go mod download
COPY cmd/ ./cmd/
COPY kernel/ ./kernel/
COPY contracts/ ./contracts/
COPY extensions/ ./extensions/
ARG TARGETOS
ARG TARGETARCH
RUN set -a && . ./tools/go.env \
    && GOWORK=off go run ./tools/devgo --workspace check -goos "$TARGETOS" -goarch "$TARGETARCH" \
    && GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -mod=readonly -trimpath -buildvcs=false \
    -ldflags='-w' -o /src/dist/dokidoki ./cmd/server

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /src/dist/dokidoki /dokidoki
EXPOSE 30000
ENTRYPOINT ["/dokidoki"]
