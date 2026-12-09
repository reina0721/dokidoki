import type { Connect, Plugin } from 'vite'
import { createReadStream } from 'node:fs'
import path from 'node:path'

// The distributed upstream app has its own router and HTML entry point.
function navigation(indexFile: string): Connect.NextHandleFunction {
  return (req, res, next) => {
    const pathname = (req.url ?? '').split('?')[0]
    if (req.method !== 'GET' || !req.headers.accept?.includes('text/html'))
      return next()
    if (pathname === '/examples') {
      res.writeHead(308, { Location: '/examples/' }).end()
      return
    }
    if (!pathname.startsWith('/examples/') || path.posix.extname(pathname))
      return next()
    res.setHeader('Content-Type', 'text/html; charset=utf-8')
    res.setHeader('Cache-Control', 'no-cache')
    createReadStream(indexFile).on('error', next).pipe(res)
  }
}

export function examplesEntry(): Plugin {
  return {
    name: 'shadcn-examples-navigation',
    configureServer(server) {
      server.middlewares.use(
        navigation(path.join(server.config.publicDir, 'examples/index.html'))
      )
    },
    configurePreviewServer(server) {
      const { root, build } = server.config
      server.middlewares.use(
        navigation(path.resolve(root, build.outDir, 'examples/index.html'))
      )
    },
  }
}
