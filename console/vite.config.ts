import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react-swc'
import tailwindcss from '@tailwindcss/vite'
import { tanstackRouter } from '@tanstack/router-plugin/vite'
import path from 'node:path'
import surface from './tools/api-surface.json'
import { examplesEntry } from './tools/examples-entry'

const allowed = new Set(
  Object.values(surface).flatMap((group) =>
    Object.entries(group).flatMap(([method, paths]) =>
      paths.map((p: string) => method + ' ' + p)
    )
  )
)

export default defineConfig(({ mode }) => {
  const { DOKIDOKI_BACKEND_ORIGIN } = loadEnv(
    mode,
    import.meta.dirname,
    'DOKIDOKI_'
  )
  const backend = new URL(DOKIDOKI_BACKEND_ORIGIN || 'https://127.0.0.1:30000')
  const loopback = ['127.0.0.1', 'localhost', '[::1]'].includes(
    backend.hostname
  )
  const server = {
    host: '127.0.0.1',
    port: 3101,
    strictPort: true,
    cors: false,
    proxy: {
      '/api/': {
        target: backend.origin,
        changeOrigin: false,
        secure: !loopback,
        bypass(req: import('node:http').IncomingMessage) {
          const path = req.url?.split('?')[0]
          if (!allowed.has(req.method + ' ' + path)) return false
        },
      },
    },
  }
  return {
    plugins: [
      examplesEntry(),
      tanstackRouter({ target: 'react', autoCodeSplitting: true }),
      react(),
      tailwindcss(),
    ],
    resolve: { alias: { '@': path.resolve(import.meta.dirname, 'src') } },
    server,
    preview: server,
  }
})
