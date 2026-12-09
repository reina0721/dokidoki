import { defineConfig } from '@playwright/test'
import { readConsoleConfig } from './tools/local-config'

const { host, testPort } = readConsoleConfig('test', import.meta.dirname)
const clientHost =
  host === '0.0.0.0' ? '127.0.0.1' : host === '::' ? '::1' : host
const baseURL = `http://${clientHost.includes(':') ? '[' + clientHost + ']' : clientHost}:${testPort}`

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
    command: 'node node_modules/vite/bin/vite.js preview --mode test',
    env: { DOKIDOKI_CONSOLE_PREVIEW_PORT: String(testPort) },
    url: baseURL,
    reuseExistingServer: false,
  },
})
