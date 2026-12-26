import { useAppShell } from '@dokidoki/app-shell'
import { formatMessage, type MessageCatalog } from '@dokidoki/i18n'
import { useCallback } from 'react'
import en from './locales/en.json' with { type: 'json' }
import ja from './locales/ja.json' with { type: 'json' }
import ko from './locales/ko.json' with { type: 'json' }
import zhHans from './locales/zh-Hans.json' with { type: 'json' }
import zhHant from './locales/zh-Hant.json' with { type: 'json' }

export type ArticlesLocaleKey = keyof typeof zhHans

export const ARTICLES_MESSAGES: MessageCatalog<ArticlesLocaleKey> = {
  'zh-Hans': zhHans,
  'zh-Hant': zhHant,
  en,
  ja,
  ko,
}

export function useArticlesI18n() {
  const { locale } = useAppShell()
  const ta = useCallback(
    (key: ArticlesLocaleKey, params?: Readonly<Record<string, string | number>>) =>
      formatMessage(ARTICLES_MESSAGES, locale, key, params),
    [locale],
  )
  return { locale, ta }
}
