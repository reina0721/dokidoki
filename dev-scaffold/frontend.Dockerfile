FROM node:22-alpine

WORKDIR /workspace/frontend
ENV NUXT_TELEMETRY_DISABLED=1
RUN corepack enable && corepack prepare pnpm@12.26.0 --activate

COPY package.json pnpm-workspace.yaml pnpm-lock.yaml turbo.json ./
COPY apps ./apps
COPY packages ./packages
COPY layers ./layers
COPY internal ./internal

RUN pnpm install --frozen-lockfile --ignore-scripts

CMD ["pnpm", "--filter", "@dokidoki/console", "dev"]
