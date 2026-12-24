FROM golang:1.27.4-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34 AS winsync-builder

WORKDIR /src
COPY --from=winscaffold winsync.go ./winsync.go
RUN go mod init dokidoki.local/winsync \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /usr/local/bin/winsync ./winsync.go

FROM node:22-alpine

COPY --from=winsync-builder /usr/local/bin/winsync /usr/local/bin/winsync

WORKDIR /workspace/console
ENV NUXT_TELEMETRY_DISABLED=1
RUN corepack enable && corepack prepare pnpm@12.26.0 --activate

COPY package.json pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile --ignore-scripts

COPY nuxt.config.ts tsconfig.json ./
COPY app ./app
COPY server ./server
COPY ui ./ui
COPY sdk ./sdk
COPY platform ./platform
COPY domains ./domains
COPY internal ./internal

CMD ["winsync", \
  "-name=console", \
  "-src=/mnt/host-src", \
  "-dst=/workspace/console", \
  "-ignore-dir=.git,node_modules,.nuxt,.output,.nitro,.data,.vite,.vitest,.cache,dist,playwright-report,test-results,blob-report,coverage,/docs,/tests", \
  "-ignore-suffix=.md,.test.ts,.spec.ts,.swp,.swo,.tmp,~", \
  "-restart-on=nuxt.config.ts,tsconfig.json", \
  "-hook=package.json,pnpm-lock.yaml=>pnpm install --ignore-scripts", \
  "--", \
  "pnpm", "run", "dev"]
