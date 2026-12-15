import {
  getThemeHydrationInlineScript,
  injectBootScriptIntoHead,
} from '~/ui/boot-script'
import { resolveHighSecSecret } from '../utils/backend.ts'

export default defineNitroPlugin((nitroApp) => {
  // Fail fast at server boot if CLUSTER_MODE=stateless_ha lacks DOKIDOKI_HIGHSEC_SECRET,
  // or initialize & cache the per-process High-Sec secret key once.
  const config = useRuntimeConfig()
  resolveHighSecSecret(String(config.highSecSessionSecret || ''))

  nitroApp.hooks.hook('render:html', (html) => {
    injectBootScriptIntoHead(html.head, getThemeHydrationInlineScript())
  })
})
