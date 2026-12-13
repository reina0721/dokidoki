<script setup lang="ts">
import type { UserVisualSettings, WorkbenchDevicePreferences } from '@dokidoki/contracts'
import { notifyWorkbenchPreferencesChanged, useAuth } from '@dokidoki/platform-auth'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBanner,
  DkEmptyState,
  DkField,
  DkIcon,
  DkIconButton,
  DkMasterDetailLayout,
  DkStageTransition,
  markOverlayFocusRestorationWindow,
  readWorkbenchPreferences,
  resetWorkbenchPreferences,
  restoreOverlayFocus,
  subscribeWorkbenchPreferences,
  updateWorkbenchPreferences,
  vRipple,
} from '@dokidoki/ui'
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import SettingsAppearancePanel from '../../components/settings/SettingsAppearancePanel.vue'
import SettingsLayoutMotionPanel from '../../components/settings/SettingsLayoutMotionPanel.vue'
import SettingsSystemPanels from '../../components/settings/SettingsSystemPanels.vue'
import { useShellUiStore } from '../../stores/shellUi.ts'

const SECTION_ORDER = [
  'appearance',
  'layout',
  'motion',
  'language',
  'preferences',
  'shortcuts',
  'diagnostics',
] as const

type SettingsSectionId = (typeof SECTION_ORDER)[number]

const SECTION_META: ReadonlyArray<{ id: SettingsSectionId; icon: string }> = [
  { id: 'appearance', icon: 'palette' },
  { id: 'layout', icon: 'layout-grid' },
  { id: 'motion', icon: 'sparkles' },
  { id: 'language', icon: 'globe' },
  { id: 'preferences', icon: 'sliders' },
  { id: 'shortcuts', icon: 'keyboard' },
  { id: 'diagnostics', icon: 'activity' },
]

const route = useRoute()
const router = useRouter()
const shellUi = useShellUiStore()
const auth = useAuth()
const { t } = useConsoleI18n()

const searchQuery = ref('')
const saveFailed = ref(false)
const wbPrefs = ref<WorkbenchDevicePreferences>(readWorkbenchPreferences())

const activeSection = computed<SettingsSectionId>(() => {
  const raw = String(route.params.section || 'appearance')
  return SECTION_ORDER.includes(raw as SettingsSectionId) ? (raw as SettingsSectionId) : 'appearance'
})

const isSearching = computed(() => searchQuery.value.trim().length > 0)

const currentHeading = computed(() =>
  isSearching.value
    ? t('shell.settings.title')
    : t(`shell.settings.nav.${activeSection.value}`),
)

let stopWbSub: (() => void) | undefined

function onKeydown(ev: KeyboardEvent) {
  if (ev.key !== 'Escape' || ev.defaultPrevented) return
  if (
    document.querySelector(
      '[data-state="open"]:is([role="dialog"],[role="alertdialog"],[role="menu"],[role="listbox"])',
    )
  ) {
    return
  }
  const activeEl = document.activeElement
  if (activeEl instanceof HTMLInputElement && activeEl.type === 'search' && searchQuery.value.trim()) {
    ev.preventDefault()
    searchQuery.value = ''
    return
  }
  ev.preventDefault()
  void closeSettings()
}

onMounted(() => {
  wbPrefs.value = readWorkbenchPreferences()
  stopWbSub = subscribeWorkbenchPreferences((next) => {
    wbPrefs.value = next
  })
  window.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  stopWbSub?.()
  window.removeEventListener('keydown', onKeydown)
})

async function saveVisual(patch: Partial<UserVisualSettings>) {
  saveFailed.value = false
  try {
    await auth.updateVisualSettings(patch)
  } catch {
    saveFailed.value = true
  }
}

function saveWorkbench(patch: Partial<WorkbenchDevicePreferences> & { clearTablePageSizes?: boolean }) {
  wbPrefs.value = updateWorkbenchPreferences(patch)
  notifyWorkbenchPreferencesChanged()
}

async function onResetAll() {
  saveFailed.value = false
  wbPrefs.value = resetWorkbenchPreferences()
  notifyWorkbenchPreferencesChanged()
  try {
    await auth.resetPreferences()
  } catch {
    saveFailed.value = true
  }
}

async function closeSettings() {
  const triggerId = activeSection.value === 'diagnostics' ? 'diagnostics' : 'appearance'
  markOverlayFocusRestorationWindow()
  await router.push(shellUi.lastWorkspaceRoute || '/')
  await nextTick()
  const btn =
    document.querySelector<HTMLElement>(`[data-dk-tool-trigger="${triggerId}"]`)
    ?? document.querySelector<HTMLElement>('[data-dk-tool-trigger="more"]')
  restoreOverlayFocus(btn)
}
</script>

<template>
  <div class="dk-settings-center" data-dk-settings-center>
    <DkMasterDetailLayout
      master-width="262px"
      :master-aria-label="t('shell.settings.title')"
    >
      <template #master-header>
        <div class="dk-settings-rail__head">
          <h2 class="dk-settings-rail__title">{{ t('shell.settings.title') }}</h2>
          <DkField
            v-model="searchQuery"
            data-dk-search
            type="search"
            :placeholder="t('shell.settings.searchPlaceholder')"
          />
          <div class="dk-settings-rail__group">
            <DkIcon name="layout-grid" :size="13" />
            <span>{{ t('shell.settings.groupConsole') }}</span>
          </div>
        </div>
      </template>

      <template #master>
        <nav class="dk-settings-rail__nav" :aria-label="t('shell.settings.groupConsole')">
          <NuxtLink
            v-for="item in SECTION_META"
            :key="item.id"
            v-ripple
            :to="`/settings/${item.id}`"
            class="dk-settings-rail__link dk-action-surface"
            :class="{ 'dk-settings-rail__link--active': !isSearching && activeSection === item.id }"
            @click="searchQuery = ''"
          >
            <DkIcon :name="item.icon" :size="16" class="dk-settings-rail__icon" />
            <span class="dk-settings-rail__label">{{ t(`shell.settings.nav.${item.id}`) }}</span>
          </NuxtLink>
        </nav>
      </template>

      <template #detail>
        <header class="dk-settings-detail__header">
          <h1 class="dk-settings-detail__title">{{ currentHeading }}</h1>
          <DkIconButton
            icon="x"
            variant="tonal"
            :label="t('shell.close')"
            @click="closeSettings"
          />
        </header>

        <DkBanner
          v-if="saveFailed"
          tone="danger"
          :description="t('shell.appearance.saveFailed')"
        />

        <!-- Cross-category live search mode -->
        <div v-if="isSearching" class="dk-settings-search-results">
          <SettingsAppearancePanel
            :visual-settings="auth.visualSettings.value"
            :wb-prefs="wbPrefs"
            :filter-query="searchQuery"
            @save-visual="saveVisual"
            @save-workbench="saveWorkbench"
          />
          <SettingsLayoutMotionPanel
            mode="layout"
            :visual-settings="auth.visualSettings.value"
            :wb-prefs="wbPrefs"
            :effective-reduced-motion="auth.effectiveReducedMotion.value"
            :filter-query="searchQuery"
            @save-visual="saveVisual"
            @save-workbench="saveWorkbench"
          />
          <SettingsLayoutMotionPanel
            mode="motion"
            :visual-settings="auth.visualSettings.value"
            :wb-prefs="wbPrefs"
            :effective-reduced-motion="auth.effectiveReducedMotion.value"
            :filter-query="searchQuery"
            @save-visual="saveVisual"
            @save-workbench="saveWorkbench"
          />
          <SettingsSystemPanels
            mode="language"
            :visual-settings="auth.visualSettings.value"
            :wb-prefs="wbPrefs"
            :is-dark="auth.isDark.value"
            :filter-query="searchQuery"
            @save-visual="saveVisual"
            @save-workbench="saveWorkbench"
            @reset-all="onResetAll"
          />
          <SettingsSystemPanels
            mode="preferences"
            :visual-settings="auth.visualSettings.value"
            :wb-prefs="wbPrefs"
            :is-dark="auth.isDark.value"
            :filter-query="searchQuery"
            @save-visual="saveVisual"
            @save-workbench="saveWorkbench"
            @reset-all="onResetAll"
          />
          <SettingsSystemPanels
            mode="shortcuts"
            :visual-settings="auth.visualSettings.value"
            :wb-prefs="wbPrefs"
            :is-dark="auth.isDark.value"
            :filter-query="searchQuery"
            @save-visual="saveVisual"
            @save-workbench="saveWorkbench"
            @reset-all="onResetAll"
          />
          <SettingsSystemPanels
            mode="diagnostics"
            :visual-settings="auth.visualSettings.value"
            :wb-prefs="wbPrefs"
            :is-dark="auth.isDark.value"
            :filter-query="searchQuery"
            @save-visual="saveVisual"
            @save-workbench="saveWorkbench"
            @reset-all="onResetAll"
          />
          <div class="dk-settings-search-empty">
            <DkEmptyState
              icon="search"
              :title="t('shell.settings.searchEmpty')"
            />
          </div>
        </div>

        <!-- Category stage view -->
        <DkStageTransition
          v-else
          :stage-key="activeSection"
          :order="SECTION_ORDER"
        >
          <SettingsAppearancePanel
            v-if="activeSection === 'appearance'"
            :visual-settings="auth.visualSettings.value"
            :wb-prefs="wbPrefs"
            @save-visual="saveVisual"
            @save-workbench="saveWorkbench"
          />
          <SettingsLayoutMotionPanel
            v-else-if="activeSection === 'layout' || activeSection === 'motion'"
            :mode="activeSection"
            :visual-settings="auth.visualSettings.value"
            :wb-prefs="wbPrefs"
            :effective-reduced-motion="auth.effectiveReducedMotion.value"
            @save-visual="saveVisual"
            @save-workbench="saveWorkbench"
          />
          <SettingsSystemPanels
            v-else
            :mode="activeSection"
            :visual-settings="auth.visualSettings.value"
            :wb-prefs="wbPrefs"
            :is-dark="auth.isDark.value"
            @save-visual="saveVisual"
            @save-workbench="saveWorkbench"
            @reset-all="onResetAll"
          />
        </DkStageTransition>
      </template>
    </DkMasterDetailLayout>
  </div>
</template>

<style scoped>
.dk-settings-center {
  display: flex;
  flex-direction: column;
  flex: 1 0 auto;
  min-inline-size: 0;
}

.dk-settings-rail__head {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-settings-rail__title {
  margin: 0;
  font-size: var(--dk-text-lg);
  font-weight: var(--dk-weight-bold);
  color: var(--md-sys-color-primary);
  letter-spacing: var(--dk-tracking-tight);
}

.dk-settings-rail__group {
  display: flex;
  align-items: center;
  gap: 6px;
  padding-inline: 4px;
  padding-block-start: 2px;
  font-size: var(--dk-text-xs);
  font-weight: var(--dk-weight-semibold);
  color: var(--md-sys-color-primary);
}

.dk-settings-rail__nav {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.dk-settings-rail__link {
  position: relative;
  display: flex;
  align-items: center;
  gap: 11px;
  min-block-size: 38px;
  padding: 8px 12px 8px 14px;
  border-radius: var(--dk-radius-md);
  text-decoration: none;
  font-size: var(--dk-text-base);
  font-weight: var(--dk-weight-medium);
  color: var(--md-sys-color-on-surface-variant);
  transition:
    background-color var(--dk-duration-fast, 155ms) var(--dk-ease-out-smooth),
    color var(--dk-duration-fast, 155ms) var(--dk-ease-out-smooth);
}

@media (hover: hover) {
  .dk-settings-rail__link:not(.dk-settings-rail__link--active):hover {
    background: var(--dk-surface-subtle);
    color: var(--md-sys-color-on-surface);
  }
}

.dk-settings-rail__link--active {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 78%, var(--dk-surface-card));
  color: var(--dk-color-primary-strong, var(--md-sys-color-primary));
  font-weight: var(--dk-weight-semibold);
}

.dk-settings-rail__link::before {
  content: '';
  position: absolute;
  inset-inline-start: 3px;
  inset-block: 8px;
  width: 3px;
  border-radius: 999px;
  background: var(--md-sys-color-primary);
  opacity: 0;
  transform: scaleY(0.35);
  pointer-events: none;
  transition:
    opacity var(--dk-duration-fast, 155ms) var(--dk-ease-out-smooth),
    transform var(--dk-duration-fast, 155ms) var(--dk-ease-out-back);
}

.dk-settings-rail__link--active::before {
  opacity: 1;
  transform: scaleY(1);
}

.dk-settings-rail__icon {
  flex-shrink: 0;
}

.dk-settings-rail__link--active .dk-settings-rail__icon {
  color: var(--md-sys-color-primary);
}

.dk-settings-rail__label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-settings-detail__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding-block: 2px 4px;
}

.dk-settings-detail__title {
  margin: 0;
  font-size: var(--dk-text-display);
  font-weight: var(--dk-weight-bold);
  color: var(--md-sys-color-primary);
  letter-spacing: var(--dk-tracking-display);
  line-height: var(--dk-leading-tight);
}

.dk-settings-search-results {
  display: flex;
  flex-direction: column;
  gap: var(--dk-layout-gap, 18px);
}

.dk-settings-search-empty {
  display: none;
}

.dk-settings-search-results > .dk-settings-search-empty:only-child {
  display: block;
}
</style>
