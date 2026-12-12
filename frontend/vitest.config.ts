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
    alias: [
      { find: '@dokidoki/kernel', replacement: `${rootDir}packages/kernel/src/index.ts` },
      { find: '@dokidoki/contracts', replacement: `${rootDir}packages/contracts/src/index.ts` },
      { find: '@dokidoki/config', replacement: `${rootDir}packages/config/src/index.ts` },
      { find: '@dokidoki/api-sdk', replacement: `${rootDir}packages/api-sdk/src/index.ts` },
      { find: '@dokidoki/ui/boot-script', replacement: `${rootDir}packages/ui/src/tokens/boot-script.ts` },
      { find: '@dokidoki/ui', replacement: `${rootDir}packages/ui/src/index.ts` },
      { find: '@dokidoki/nuxt-kit', replacement: `${rootDir}packages/nuxt-kit/src/index.ts` },
      {
        find: /^vue-directive-ripple$/,
        replacement: `${rootDir}packages/ui/node_modules/vue-directive-ripple/dist/index.client.js`,
      },
    ],
  },
  test: {
    server: { deps: { inline: ['@material/material-color-utilities', 'vue-directive-ripple'] } },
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
