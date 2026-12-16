import {
  getThemeHydrationInlineScript,
  injectBootScriptIntoHead,
} from '~/ui/boot-script'
import { resolveRuntimeHighSecSecret } from '../utils/backend.ts'

export default defineNitroPlugin((nitroApp) => {
  // Fail fast at server boot if production / CLUSTER_MODE=stateless_ha lacks DOKIDOKI_HIGHSEC_SECRET,
  // or initialize & cache the per-process High-Sec secret key once (skip during build-time prerender).
  if (!import.meta.prerender && process.env.NITRO_PRESET !== 'nitro-prerender') {
    resolveRuntimeHighSecSecret()
  }

  nitroApp.hooks.hook('render:html', (html) => {
    injectBootScriptIntoHead(html.head, getThemeHydrationInlineScript())
  })
})
