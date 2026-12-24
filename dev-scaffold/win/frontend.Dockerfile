FROM golang:1.27.4-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34 AS winsync-builder

WORKDIR /src
COPY --from=winscaffold winsync.go ./winsync.go
RUN go mod init dokidoki.local/winsync \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /usr/local/bin/winsync ./winsync.go

FROM node:22-alpine

COPY --from=winsync-builder /usr/local/bin/winsync /usr/local/bin/winsync

WORKDIR /workspace/frontend
RUN corepack enable && corepack prepare pnpm@12.26.0 --activate

COPY package.json pnpm-workspace.yaml pnpm-lock.yaml ./
COPY packages/host-ports/package.json packages/host-ports/package.json
COPY packages/i18n/package.json packages/i18n/package.json
COPY packages/contracts-sdk/package.json packages/contracts-sdk/package.json
COPY packages/design-system/package.json packages/design-system/package.json
COPY packages/app-shell/package.json packages/app-shell/package.json
COPY apps/web/package.json apps/web/package.json
RUN pnpm install --frozen-lockfile --ignore-scripts

COPY tsconfig.base.json tsconfig.json ./
COPY internal ./internal
COPY packages ./packages
COPY apps ./apps

CMD ["winsync", \
  "-name=frontend", \
  "-src=/mnt/host-src", \
  "-dst=/workspace/frontend", \
  "-ignore-dir=.git,node_modules,.output,.nitro,.tanstack,.vite,.vitest,.turbo,.cache,dist,playwright-report,test-results,blob-report,coverage,/docs,/tests", \
  "-ignore-suffix=.md,.test.ts,.test.tsx,.spec.ts,.spec.tsx,.swp,.swo,.tmp,~", \
  "-restart-on=apps/web/vite.config.ts,tsconfig.base.json,tsconfig.json", \
  "-hook=package.json,pnpm-lock.yaml,pnpm-workspace.yaml,apps/web/package.json,packages/host-ports/package.json,packages/i18n/package.json,packages/contracts-sdk/package.json,packages/design-system/package.json,packages/app-shell/package.json=>pnpm install --ignore-scripts", \
  "--", \
  "pnpm", "run", "dev"]
