import { createFileRoute } from '@tanstack/react-router'

export const Route = createFileRoute('/_web/healthz')({
  server: {
    handlers: {
      GET: async () =>
        Response.json(
          {
            status: 'ok',
            service: 'frontend-web',
            runtime: 'tanstack-start',
          },
          {
            status: 200,
            headers: {
              'cache-control': 'no-store',
            },
          },
        ),
    },
  },
})
