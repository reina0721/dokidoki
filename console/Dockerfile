FROM node:22-alpine AS builder
WORKDIR /workspace/console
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

RUN pnpm run build

FROM node:22-alpine AS runtime
WORKDIR /app
ENV NODE_ENV=production
ENV HOST=0.0.0.0
ENV PORT=3100

COPY --from=builder --chown=node:node /workspace/console/.output ./

USER node
EXPOSE 3100
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:3100/_console/healthz >/dev/null || exit 1

CMD ["node", "server/index.mjs"]
