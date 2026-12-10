import { fileURLToPath } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vitest/config'

const rootDir = fileURLToPath(new URL('.', import.meta.url))

export default defineConfig({
  plugins: [
    vue({
      template: {
        compilerOptions: {
          isCustomElement: tag => tag.startsWith('md-'),
        },
      },
    }),
  ],
  resolve: {
    alias: {
      '@dokidoki/kernel': `${rootDir}packages/kernel/src/index.ts`,
      '@dokidoki/contracts': `${rootDir}packages/contracts/src/index.ts`,
      '@dokidoki/config': `${rootDir}packages/config/src/index.ts`,
      '@dokidoki/api-sdk': `${rootDir}packages/api-sdk/src/index.ts`,
      '@dokidoki/ui': `${rootDir}packages/ui/src/index.ts`,
      '@dokidoki/nuxt-kit': `${rootDir}packages/nuxt-kit/src/index.ts`,
    },
  },
  test: {
    server: { deps: { inline: ['@material/material-color-utilities'] } },
    environment: 'happy-dom',
    globals: false,
    include: [
      'packages/**/*.test.ts',
      'layers/**/*.test.ts',
      'tests/arch/**/*.test.ts',
    ],
    exclude: ['**/node_modules/**', '**/.nuxt/**', '**/.output/**', 'tests/e2e/**'],
  },
})
