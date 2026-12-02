FROM --platform=$BUILDPLATFORM golang:1.27.4-bookworm AS build
WORKDIR /src
ENV DOKI_GO_CACHE=/src/.cache
COPY tools/ ./tools/
COPY go.mod go.sum ./
COPY kernel/go.mod ./kernel/
COPY contracts/go.mod ./contracts/
RUN set -a && . ./tools/go.env \
    && mkdir -p "$GOTMPDIR" "$TEST_TELEMETRY_DIR" dist \
    && printf 'off\n' > "$TEST_TELEMETRY_DIR/mode" \
    && GOWORK=off go run ./tools/workspace/main.go \
    && go mod download
COPY cmd/ ./cmd/
COPY kernel/ ./kernel/
COPY contracts/ ./contracts/
COPY extensions/ ./extensions/
ARG TARGETOS
ARG TARGETARCH
RUN set -a && . ./tools/go.env \
    && GOWORK=off go run ./tools/workspace/main.go check -goos "$TARGETOS" -goarch "$TARGETARCH" \
    && GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -mod=readonly -trimpath -buildvcs=false \
    -ldflags='-s -w' -o /src/dist/dokidoki ./cmd/server

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /src/dist/dokidoki /dokidoki
EXPOSE 30000
ENTRYPOINT ["/dokidoki"]
