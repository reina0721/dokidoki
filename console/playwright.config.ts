import { defineConfig } from '@playwright/test'

const baseURL = 'http://127.0.0.1:3191'

export default defineConfig({
  testDir: './tests/browser',
  outputDir: './node_modules/.cache/playwright/results',
  use: {
    baseURL,
    browserName: 'chromium',
    channel: process.env.PLAYWRIGHT_CHROMIUM_CHANNEL,
    trace: 'retain-on-failure',
  },
  webServer: {
    command:
      'node node_modules/vite/bin/vite.js preview --host 127.0.0.1 --port 3191 --strictPort',
    url: baseURL,
    reuseExistingServer: false,
  },
})
