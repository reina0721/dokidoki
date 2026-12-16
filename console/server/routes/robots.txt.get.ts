import {
  defineEventHandler,
  send,
  setResponseHeader,
} from 'h3'

const ROBOTS_TXT_BODY = 'User-agent: *\nDisallow: /\n'

export default defineEventHandler((event) => {
  setResponseHeader(event, 'content-type', 'text/plain; charset=utf-8')
  setResponseHeader(event, 'cache-control', 'no-store')
  return send(event, ROBOTS_TXT_BODY, 'text/plain; charset=utf-8')
})
