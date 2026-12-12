FROM node:22-alpine

WORKDIR /workspace/console
RUN corepack enable && corepack prepare pnpm@12.26.0 --activate

COPY package.json pnpm-workspace.yaml pnpm-lock.yaml ./
COPY examples/package.json ./examples/

RUN pnpm install --frozen-lockfile

COPY . .

CMD ["pnpm", "dev"]
