import type { SupportedLocale } from '@dokidoki/contracts'
import { computed } from 'vue'
import { useLocale } from 'reka-ui'

const controlLabels = {
  en: { clear: 'Clear', close: 'Close' },
  'zh-Hans': { clear: '清空', close: '关闭' },
  'zh-Hant': { clear: '清空', close: '關閉' },
  ja: { clear: 'クリア', close: '閉じる' },
  ko: { clear: '지우기', close: '닫기' },
} satisfies Record<SupportedLocale, { clear: string; close: string }>

export function useControlLabels() {
  const locale = useLocale()
  return computed(() => controlLabels[locale.value as SupportedLocale] ?? controlLabels.en)
}
