import { computed, inject, provide, type ComputedRef, type InjectionKey } from 'vue'

export interface UiPreferenceContext {
  readonly locale: ComputedRef<string>
  readonly dataSaver: ComputedRef<boolean>
  readonly reducedMotion: ComputedRef<boolean>
}

const UI_PREFERENCE_CONTEXT_KEY: InjectionKey<UiPreferenceContext> = Symbol('dokidoki:ui-preferences')

const FALLBACK_CONTEXT: UiPreferenceContext = {
  locale: computed(() => 'zh-Hans'),
  dataSaver: computed(() => false),
  reducedMotion: computed(() => false),
}

export function provideUiPreferences(ctx: UiPreferenceContext): void {
  provide(UI_PREFERENCE_CONTEXT_KEY, ctx)
}

export function useUiPreferences(): UiPreferenceContext {
  return inject(UI_PREFERENCE_CONTEXT_KEY, FALLBACK_CONTEXT)
}
