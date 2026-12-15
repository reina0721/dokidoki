FROM node:22-alpine AS builder
WORKDIR /workspace/console
RUN corepack enable && corepack prepare pnpm@12.26.0 --activate

COPY console/package.json console/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile --ignore-scripts

COPY console/nuxt.config.ts console/tsconfig.json ./
COPY console/app ./app
COPY console/server ./server
COPY console/ui ./ui
COPY console/sdk ./sdk
COPY console/platform ./platform
COPY console/domains ./domains
COPY console/internal ./internal

RUN pnpm run build

FROM node:22-alpine AS runtime
WORKDIR /app
ENV NODE_ENV=production
ENV HOST=0.0.0.0
ENV PORT=3100

COPY --from=builder /workspace/console/.output ./

EXPOSE 3100
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:3100/_console/healthz || exit 1

CMD ["node", "server/index.mjs"]
