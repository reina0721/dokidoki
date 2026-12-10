FROM node:22-alpine AS builder
WORKDIR /workspace/frontend
RUN corepack enable && corepack prepare pnpm@12.26.0 --activate

COPY frontend/package.json frontend/pnpm-workspace.yaml frontend/pnpm-lock.yaml frontend/turbo.json ./
COPY frontend/apps ./apps
COPY frontend/packages ./packages
COPY frontend/layers ./layers
COPY frontend/internal ./internal

RUN pnpm install --frozen-lockfile --ignore-scripts
RUN pnpm --filter @dokidoki/console build

FROM node:22-alpine AS runtime
WORKDIR /app
ENV NODE_ENV=production
ENV HOST=0.0.0.0
ENV PORT=3100

COPY --from=builder /workspace/frontend/apps/console/.output ./

EXPOSE 3100
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:3100/_console/healthz || exit 1

CMD ["node", "server/index.mjs"]
