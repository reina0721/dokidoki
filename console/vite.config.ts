import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react-swc'
import tailwindcss from '@tailwindcss/vite'
import { tanstackRouter } from '@tanstack/router-plugin/vite'
import path from 'node:path'
import surface from './tools/api-surface.json'
import { examplesEntry } from './tools/examples-entry'
import { readConsoleConfig } from './tools/local-config'

const allowed = new Set(
  Object.values(surface).flatMap((group) =>
    Object.entries(group).flatMap(([method, paths]) =>
      paths.map((p: string) => method + ' ' + p)
    )
  )
)

export default defineConfig(({ mode }) => {
  const {
    host,
    port,
    previewPort,
    hmrPort,
    backend,
    allowInsecureBackendTls,
  } = readConsoleConfig(mode, import.meta.dirname)
  const loopback = ['127.0.0.1', 'localhost', '[::1]'].includes(
    backend.hostname
  )
  const allowDevSelfSigned =
    mode !== 'production' &&
    (allowInsecureBackendTls === true ||
      (loopback && allowInsecureBackendTls !== false))
  const server = {
    host,
    port,
    strictPort: true,
    cors: false,
    ...(hmrPort ? { hmr: { clientPort: hmrPort } } : {}),
    proxy: {
      '/api/': {
        target: backend.origin,
        changeOrigin: false,
        secure: !allowDevSelfSigned,
        configure(proxy: {
          on: (
            event: 'proxyRes',
            handler: (proxyRes: import('node:http').IncomingMessage) => void
          ) => void
        }) {
          if (mode === 'production') return
          proxy.on('proxyRes', (proxyRes) => {
            const setCookie = proxyRes.headers['set-cookie']
            if (Array.isArray(setCookie)) {
              proxyRes.headers['set-cookie'] = setCookie.map((c) =>
                c.replace(/;\s*Secure/gi, '')
              )
            }
          })
        },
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
    preview: { ...server, port: previewPort },
  }
})
