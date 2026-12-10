import { usePermission } from '@dokidoki/platform-auth'
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'

/** Resolve deep links against the operator's current permissions before mounting a pane. */
export function usePermittedTabs(scopes: Record<string, string[]>) {
  const { can } = usePermission()
  const route = useRoute()
  const router = useRouter()
  const allowed = (id: string) => Object.hasOwn(scopes, id) && can({ anyOf: scopes[id] })
  const activeTab = computed({
    get() {
      const raw = route.query.tab
      return typeof raw === 'string' && allowed(raw) ? raw : Object.keys(scopes).find(allowed) ?? ''
    },
    set(tab: string) {
      if (allowed(tab) && route.query.tab !== tab) void router.replace({ query: { ...route.query, tab } })
    },
  })
  return { activeTab, allowed }
}
