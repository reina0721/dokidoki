FROM node:22-alpine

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

CMD ["pnpm", "run", "dev"]
