<script setup lang="ts">
import { normalizeSupportedLocale } from '@dokidoki/config'
import type { SupportedLocale } from '@dokidoki/contracts'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkButton, DkElevatedCard, DkIcon } from '@dokidoki/ui'
import { computed } from 'vue'

const props = defineProps<{
  error?: { statusCode?: number; statusMessage?: string; message?: string }
}>()

const { t, locale } = useConsoleI18n()

const FALLBACK_COPY: Record<SupportedLocale, { unexpected: string; returnHome: string }> = {
  en: { unexpected: 'Unexpected console error.', returnHome: 'Return to Console Overview' },
  'zh-Hans': { unexpected: '控制台发生未预期错误。', returnHome: '返回控制台总览' },
  'zh-Hant': { unexpected: '控制台發生未預期的錯誤。', returnHome: '返回控制台總覽' },
  ja: { unexpected: '予期しないコンソールエラーが発生しました。', returnHome: 'コンソール概要へ戻る' },
  ko: { unexpected: '예기치 않은 콘솔 오류가 발생했습니다.', returnHome: '콘솔 개요로 돌아가기' },
}

const activeLocale = computed<SupportedLocale>(() => {
  const docLang = typeof document !== 'undefined' ? document.documentElement.lang : ''
  return normalizeSupportedLocale(locale.value || docLang || 'zh-Hans')
})

function localize(key: 'shell.error.unexpected' | 'shell.error.returnHome', fallbackField: 'unexpected' | 'returnHome'): string {
  const translated = t(key)
  return translated === key ? FALLBACK_COPY[activeLocale.value][fallbackField] : translated
}

const errorMessage = computed(() =>
  props.error?.statusMessage || props.error?.message || localize('shell.error.unexpected', 'unexpected'),
)
const returnLabel = computed(() => localize('shell.error.returnHome', 'returnHome'))

function goHome() {
  clearError({ redirect: '/' })
}
</script>

<template>
  <main class="dk-err-page">
    <DkElevatedCard padding="lg" :level="2" class="dk-err-card">
      <div class="dk-err-head">
        <DkIcon name="alert-triangle" :size="24" />
        <h1>{{ props.error?.statusCode || 500 }}</h1>
      </div>
      <p class="dk-err-msg">
        {{ errorMessage }}
      </p>
      <DkButton variant="filled" icon="arrow-left" @click="goHome">
        {{ returnLabel }}
      </DkButton>
    </DkElevatedCard>
  </main>
</template>

<style scoped>
.dk-err-page {
  min-height: 100vh;
  display: grid;
  place-items: center;
  padding: 24px;
  background: var(--dk-surface-canvas);
}

.dk-err-card {
  width: min(440px, 100%);
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-err-head {
  display: flex;
  align-items: center;
  gap: 10px;
  color: var(--md-sys-color-error);
}

.dk-err-head h1 {
  margin: 0;
  font-size: var(--dk-text-2xl);
}

.dk-err-msg {
  margin: 0;
  font-size: var(--dk-text-base);
  color: var(--md-sys-color-on-surface-variant);
}
</style>
