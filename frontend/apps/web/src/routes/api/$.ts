import { createFileRoute } from '@tanstack/react-router'

const FORWARDED_REQUEST_HEADERS = [
  'accept',
  'accept-language',
  'authorization',
  'content-type',
  'cookie',
  'origin',
  'referer',
  'x-client-platform',
  'x-request-id',
  'tus-resumable',
  'upload-length',
  'upload-metadata',
  'upload-offset',
] as const

async function proxyToBackend(request: Request, splat: string): Promise<Response> {
  const origin = (process.env.DOKIDOKI_BACKEND_ORIGIN || 'http://127.0.0.1:30000').replace(/\/+$/, '')
  const incomingUrl = new URL(request.url)
  const targetUrl = `${origin}/api/${splat}${incomingUrl.search}`

  const headers = new Headers()
  for (const name of FORWARDED_REQUEST_HEADERS) {
    const val = request.headers.get(name)
    if (val) headers.set(name, val)
  }

  const hasBody = request.method !== 'GET' && request.method !== 'HEAD'
  try {
    const upstream = await fetch(targetUrl, {
      method: request.method,
      headers,
      body: hasBody ? request.body : undefined,
      redirect: 'manual',
      ...(hasBody ? { duplex: 'half' } : {}),
    } as RequestInit)

    const responseHeaders = new Headers()
    upstream.headers.forEach((value, key) => {
      if (key.toLowerCase() === 'transfer-encoding' || key.toLowerCase() === 'content-encoding') {
        return
      }
      responseHeaders.append(key, value)
    })

    return new Response(upstream.body, {
      status: upstream.status,
      statusText: upstream.statusText,
      headers: responseHeaders,
    })
  } catch (err) {
    return Response.json(
      {
        code: 502,
        message: 'Backend upstream unavailable',
        error: {
          code: 'UPSTREAM_UNAVAILABLE',
          detail: err instanceof Error ? err.message : 'Connection failed',
        },
      },
      { status: 502 },
    )
  }
}

export const Route = createFileRoute('/api/$')({
  server: {
    handlers: {
      GET: ({ request, params }) => proxyToBackend(request, params._splat ?? ''),
      POST: ({ request, params }) => proxyToBackend(request, params._splat ?? ''),
      PUT: ({ request, params }) => proxyToBackend(request, params._splat ?? ''),
      PATCH: ({ request, params }) => proxyToBackend(request, params._splat ?? ''),
      DELETE: ({ request, params }) => proxyToBackend(request, params._splat ?? ''),
      HEAD: ({ request, params }) => proxyToBackend(request, params._splat ?? ''),
      OPTIONS: ({ request, params }) => proxyToBackend(request, params._splat ?? ''),
    },
  },
})
