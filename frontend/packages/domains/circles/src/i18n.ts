import { useAppShell } from '@dokidoki/app-shell'
import { formatMessage, type MessageCatalog } from '@dokidoki/i18n'
import { useCallback } from 'react'
import en from './locales/en.json' with { type: 'json' }
import ja from './locales/ja.json' with { type: 'json' }
import ko from './locales/ko.json' with { type: 'json' }
import zhHans from './locales/zh-Hans.json' with { type: 'json' }
import zhHant from './locales/zh-Hant.json' with { type: 'json' }

export type CirclesLocaleKey = keyof typeof zhHans

export const CIRCLES_MESSAGES: MessageCatalog<CirclesLocaleKey> = {
  'zh-Hans': zhHans,
  'zh-Hant': zhHant,
  en,
  ja,
  ko,
}

export function useCirclesI18n() {
  const { locale } = useAppShell()
  const tc = useCallback(
    (key: CirclesLocaleKey, params?: Readonly<Record<string, string | number>>) =>
      formatMessage(CIRCLES_MESSAGES, locale, key, params),
    [locale],
  )
  return { locale, tc }
}
