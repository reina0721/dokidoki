FROM node:22-alpine

WORKDIR /workspace/frontend
RUN corepack enable && corepack prepare pnpm@12.26.0 --activate

COPY package.json pnpm-workspace.yaml pnpm-lock.yaml ./
COPY packages/host-ports/package.json packages/host-ports/package.json
COPY packages/i18n/package.json packages/i18n/package.json
COPY packages/contracts-sdk/package.json packages/contracts-sdk/package.json
COPY packages/design-system/package.json packages/design-system/package.json
COPY packages/app-shell/package.json packages/app-shell/package.json
COPY packages/domains/circles/package.json packages/domains/circles/package.json
COPY packages/domains/articles/package.json packages/domains/articles/package.json
COPY apps/web/package.json apps/web/package.json
RUN pnpm install --frozen-lockfile --ignore-scripts

COPY tsconfig.base.json tsconfig.json ./
COPY internal ./internal
COPY packages ./packages
COPY apps ./apps

CMD ["pnpm", "run", "dev"]
