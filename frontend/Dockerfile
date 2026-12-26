FROM node:22-alpine AS builder
WORKDIR /workspace/frontend
RUN corepack enable && corepack prepare pnpm@12.26.0 --activate

COPY package.json pnpm-workspace.yaml pnpm-lock.yaml tsconfig.base.json tsconfig.json ./
COPY packages/host-ports/package.json ./packages/host-ports/package.json
COPY packages/i18n/package.json ./packages/i18n/package.json
COPY packages/contracts-sdk/package.json ./packages/contracts-sdk/package.json
COPY packages/design-system/package.json ./packages/design-system/package.json
COPY packages/app-shell/package.json ./packages/app-shell/package.json
COPY packages/domains/circles/package.json ./packages/domains/circles/package.json
COPY packages/domains/articles/package.json ./packages/domains/articles/package.json
COPY apps/web/package.json ./apps/web/package.json

RUN pnpm install --frozen-lockfile --ignore-scripts

COPY packages ./packages
COPY apps ./apps
COPY internal ./internal

RUN pnpm run build

FROM node:22-alpine AS runtime
WORKDIR /app
ENV NODE_ENV=production
ENV HOST=0.0.0.0
ENV PORT=3000

COPY --from=builder --chown=node:node /workspace/frontend/apps/web/.output ./

USER node
EXPOSE 3000
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:3000/_web/healthz >/dev/null || exit 1

CMD ["node", "server/index.mjs"]
