import path from 'node:path'
import { fileURLToPath } from 'node:url'
import viteReact from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

const rootDir = path.dirname(fileURLToPath(import.meta.url))

export default defineConfig({
  plugins: [viteReact()],
  resolve: {
    alias: {
      '@dokidoki/host-ports': path.resolve(rootDir, 'packages/host-ports/src/index.ts'),
      '@dokidoki/i18n': path.resolve(rootDir, 'packages/i18n/src/index.ts'),
      '@dokidoki/contracts-sdk': path.resolve(rootDir, 'packages/contracts-sdk/src/index.ts'),
      '@dokidoki/design-system': path.resolve(rootDir, 'packages/design-system/src/index.ts'),
      '@dokidoki/app-shell': path.resolve(rootDir, 'packages/app-shell/src/index.ts'),
      '@dokidoki/domain-circles': path.resolve(rootDir, 'packages/domains/circles/src/index.ts'),
      '@dokidoki/domain-articles': path.resolve(rootDir, 'packages/domains/articles/src/index.ts'),
    },
  },
  test: {
    environment: 'happy-dom',
    include: ['packages/**/*.test.{ts,tsx}', 'apps/**/*.test.{ts,tsx}', 'tests/arch/**/*.test.ts'],
    globals: false,
    clearMocks: true,
    restoreMocks: true,
  },
})
