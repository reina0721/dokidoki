<script setup lang="ts">
import type { NavContribution, NavGroup, SupportedLocale } from '@dokidoki/contracts'
import {
  HighSecElevateModal,
  ReauthModal,
  useAuth,
  useHighSec,
  usePermission,
} from '@dokidoki/platform-auth'
import { getBatchController, useBatchTasksStore } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBatchTaskBar,
  DkCommandPalette,
  DkIcon,
  DkIconButton,
  DkInsetCanvas,
  DkToastHost,
  PRESET_THEME_SEEDS,
  vRipple,
  type DkPaletteCommand,
} from '@dokidoki/ui'
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import DiagnosticsModal from '../components/DiagnosticsModal.vue'
import { useConsoleKernel } from '../composables/useConsoleKernel.ts'
import { useEntityNavigator } from '../composables/useEntityNavigator.ts'
import { useShellShortcuts } from '../composables/useShortcuts.ts'
import { useShellUiStore } from '../stores/shellUi.ts'

useShellShortcuts()

const route = useRoute()
const router = useRouter()
const runtimeConfig = useRuntimeConfig()
const shellUi = useShellUiStore()
const batchStore = useBatchTasksStore()
const auth = useAuth()
const highSec = useHighSec()
const { can } = usePermission()
const { t, locale, supportedLocales, localeLabels, setLocale } = useConsoleI18n()
const { navItems, commands } = useConsoleKernel()
const { navigateQuickJump } = useEntityNavigator()

const paletteMenuOpen = ref(false)

onMounted(() => {
  void highSec.refresh()
})

const NAV_GROUP_ORDER: readonly NavGroup[] = [
  'workspace',
  'content',
  'identity',
  'community',
  'operations',
  'system',
]

const groupedNav = computed(() => {
  const allowed = navItems.filter(item => can(item.permissions))
  const groups: Array<{ group: NavGroup; label: string; items: NavContribution[] }> = []
  for (const g of NAV_GROUP_ORDER) {
    const items = allowed.filter(i => i.group === g)
    if (items.length > 0) {
      groups.push({ group: g, label: t(`shell.group.${g}`), items })
    }
  }
  return groups
})

const paletteCommands = computed<DkPaletteCommand[]>(() =>
  commands
    .filter(c => can(c.permissions))
    .map(c => ({
      id: c.id,
      label: t(c.titleKey),
      group: c.subtitleKey ? t(c.subtitleKey) : undefined,
      icon: c.icon,
      keywords: c.keywords ? [...c.keywords] : undefined,
      shortcut: c.shortcut,
      highSec: c.permissions?.requiresHighSec,
    })),
)

const isDark = computed(() => {
  const mode = auth.visualSettings.value.themeType
  if (mode === 'dark') return true
  if (mode === 'light') return false
  if (typeof document !== 'undefined') {
    return document.documentElement.dataset.theme === 'dark'
  }
  return false
})

const operatorInitial = computed(() => {
  const name = auth.profile.value?.nickname || auth.profile.value?.username || 'A'
  return name.slice(0, 1).toUpperCase()
})

const highSecMinutes = computed(() => Math.max(1, Math.ceil(highSec.remainingSeconds.value / 60)))

const communitySiteUrl = computed(() => String(runtimeConfig.public?.communitySiteUrl || ''))

function isActiveRoute(to: string): boolean {
  if (to === '/') return route.path === '/'
  return route.path === to || route.path.startsWith(`${to}/`)
}

function toggleThemeMode() {
  auth.updateVisualSettings({
    themeType: isDark.value ? 'light' : 'dark',
  })
}

function selectThemeSeed(hex: string) {
  auth.updateVisualSettings({
    themeColor: hex,
    themeColorCustom: '',
  })
  paletteMenuOpen.value = false
}

async function onSelectPaletteCommand(cmd: DkPaletteCommand) {
  const orig = commands.find(c => c.id === cmd.id)
  if (!orig) return
  if (orig.run) {
    await orig.run()
  } else if (orig.to) {
    await router.push(orig.to)
  }
}

async function onSignOut() {
  await auth.logout()
  await router.push('/login')
}

function onLocaleChange(ev: Event) {
  const next = (ev.target as HTMLSelectElement).value as SupportedLocale
  void setLocale(next)
}

function onBatchPause(taskId: string) {
  getBatchController(taskId)?.pause()
}
function onBatchResume(taskId: string) {
  getBatchController(taskId)?.resume()
}
function onBatchCancel(taskId: string) {
  getBatchController(taskId)?.cancel()
}
function onBatchRetryFailed(taskId: string) {
  void getBatchController(taskId)?.retryFailed()
}
</script>

<template>
  <div class="dk-shell" :class="{ 'dk-shell--collapsed': shellUi.sidebarCollapsed }">
    <!-- Borderless MD3 Navigation Rail / Sidebar -->
    <aside class="dk-sidebar" aria-label="Console Navigation">
      <NuxtLink to="/" class="dk-sidebar__brand">
        <span class="dk-sidebar__logo">
          <DkIcon name="shield-check" :size="19" />
        </span>
        <div v-if="!shellUi.sidebarCollapsed" class="dk-sidebar__brand-text">
          <span class="dk-sidebar__brand-title">DokiDoki Console</span>
          <span class="dk-sidebar__brand-sub">{{ t('shell.brandSubtitle') }}</span>
        </div>
      </NuxtLink>

      <nav class="dk-sidebar__nav">
        <div v-for="section in groupedNav" :key="section.group" class="dk-nav-group">
          <div v-if="!shellUi.sidebarCollapsed" class="dk-nav-group__label">
            {{ section.label }}
          </div>
          <NuxtLink
            v-for="item in section.items"
            :key="item.id"
            v-ripple
            :to="item.to"
            class="dk-nav-item"
            :class="{ 'dk-nav-item--active': isActiveRoute(item.to) }"
            :title="shellUi.sidebarCollapsed ? t(item.labelKey) : undefined"
          >
            <DkIcon :name="item.icon" :size="17" class="dk-nav-item__icon" />
            <span v-if="!shellUi.sidebarCollapsed" class="dk-nav-item__label">
              {{ t(item.labelKey) }}
            </span>
            <DkIcon
              v-if="!shellUi.sidebarCollapsed && item.permissions?.requiresHighSec"
              name="lock"
              :size="13"
              class="dk-nav-item__lock"
            />
          </NuxtLink>
        </div>
      </nav>

      <div class="dk-sidebar__footer">
        <a
          v-if="communitySiteUrl && !shellUi.sidebarCollapsed"
          :href="communitySiteUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="dk-sidebar__ext-link"
        >
          <DkIcon name="external-link" :size="14" />
          <span>{{ t('shell.openCommunity') }}</span>
        </a>

        <div class="dk-sidebar__operator">
          <div class="dk-sidebar__avatar">{{ operatorInitial }}</div>
          <div v-if="!shellUi.sidebarCollapsed" class="dk-sidebar__op-meta">
            <div class="dk-sidebar__op-name">
              {{ auth.profile.value?.nickname || auth.profile.value?.username || 'Operator' }}
            </div>
            <div class="dk-sidebar__op-uid dk-tabular">
              uid:{{ auth.profile.value?.uid ?? '—' }}
            </div>
          </div>
          <DkIconButton
            v-if="!shellUi.sidebarCollapsed"
            icon="log-out"
            :label="t('auth.signOut')"
            @click="onSignOut"
          />
        </div>
      </div>
    </aside>

    <!-- Floating Inset Rounded Workspace Canvas -->
    <main class="dk-workspace">
      <DkInsetCanvas>
        <header class="dk-topbar">
          <div class="dk-topbar__left">
            <DkIconButton
              icon="panel-left"
              :label="t('shell.toggleSidebar')"
              @click="shellUi.toggleSidebar()"
            />
            <button
              v-ripple
              type="button"
              class="dk-search-trigger"
              @click="shellUi.setPaletteOpen(true)"
            >
              <DkIcon name="search" :size="15" />
              <span class="dk-search-trigger__placeholder">{{ t('shell.searchPlaceholder') }}</span>
              <kbd class="dk-search-trigger__kbd">⌘K</kbd>
            </button>
          </div>

          <div class="dk-topbar__right">
            <button
              v-if="highSec.elevated.value"
              v-ripple
              type="button"
              class="dk-highsec-pill dk-highsec-pill--active"
              :title="t('shell.clickToLockHighSec')"
              @click="highSec.lock()"
            >
              <DkIcon name="unlock" :size="14" />
              <span class="dk-tabular">{{ t('auth.highSecActive', { minutes: highSecMinutes }) }}</span>
            </button>
            <button
              v-else
              v-ripple
              type="button"
              class="dk-highsec-pill"
              @click="highSec.ensureElevated()"
            >
              <DkIcon name="lock" :size="14" />
              <span>{{ t('auth.highSecLocked') }}</span>
            </button>

            <label class="dk-locale-picker">
              <DkIcon name="globe" :size="15" />
              <select
                class="dk-locale-picker__select"
                :value="locale"
                :aria-label="t('i18n.switchLanguage')"
                @change="onLocaleChange"
              >
                <option v-for="loc in supportedLocales" :key="loc" :value="loc">
                  {{ localeLabels[loc] }}
                </option>
              </select>
            </label>

            <div class="dk-palette-wrap">
              <DkIconButton
                icon="sparkles"
                :label="t('shell.themePalette')"
                @click="paletteMenuOpen = !paletteMenuOpen"
              />
              <div v-if="paletteMenuOpen" class="dk-palette-popover">
                <button
                  v-for="seed in PRESET_THEME_SEEDS"
                  :key="seed.id"
                  type="button"
                  class="dk-swatch"
                  :style="{ backgroundColor: seed.hex }"
                  :title="seed.label"
                  @click="selectThemeSeed(seed.hex)"
                />
              </div>
            </div>

            <DkIconButton
              :icon="isDark ? 'sun' : 'moon'"
              :label="t('shell.toggleTheme')"
              @click="toggleThemeMode"
            />

            <DkIconButton
              icon="activity"
              :label="t('shell.diagTitle')"
              @click="shellUi.setDiagnosticsOpen(true)"
            />

            <div class="dk-topbar__avatar" :title="auth.profile.value?.username">
              {{ operatorInitial }}
            </div>
          </div>
        </header>

        <div class="dk-canvas-content">
          <slot />
        </div>
      </DkInsetCanvas>
    </main>

    <!-- Global Overlays & Floating Chrome -->
    <DkBatchTaskBar
      :task="batchStore.activeTask"
      @pause="onBatchPause"
      @resume="onBatchResume"
      @cancel="onBatchCancel"
      @retry-failed="onBatchRetryFailed"
      @dismiss="id => batchStore.dismissTask(id)"
    />
    <DkToastHost />
    <DkCommandPalette
      v-model:open="shellUi.paletteOpen"
      :commands="paletteCommands"
      :placeholder="t('shell.palettePlaceholder')"
      :empty-text="t('shell.paletteEmpty')"
      @select="onSelectPaletteCommand"
      @quick-jump="navigateQuickJump"
    />
    <ReauthModal />
    <HighSecElevateModal />
    <DiagnosticsModal />
  </div>
</template>

<style scoped>
.dk-shell {
  display: grid;
  grid-template-columns: 248px minmax(0, 1fr);
  min-height: 100vh;
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface);
  transition: grid-template-columns 220ms var(--dk-ease-out-smooth);
}

.dk-shell--collapsed {
  grid-template-columns: 74px minmax(0, 1fr);
}

.dk-sidebar {
  display: flex;
  flex-direction: column;
  padding: 16px 12px 14px;
  gap: 14px;
  position: sticky;
  top: 0;
  height: 100vh;
  overflow-y: auto;
}

.dk-sidebar__brand {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 6px 8px;
  text-decoration: none;
  color: inherit;
}

.dk-sidebar__logo {
  width: 34px;
  height: 34px;
  flex-shrink: 0;
  border-radius: var(--dk-radius-md);
  display: grid;
  place-items: center;
  background: var(--md-sys-color-primary);
  color: var(--md-sys-color-on-primary);
}

.dk-sidebar__brand-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.dk-sidebar__brand-title {
  font-size: 14.5px;
  font-weight: 700;
  letter-spacing: -0.01em;
}

.dk-sidebar__brand-sub {
  font-size: 11px;
  color: var(--md-sys-color-on-surface-variant);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.dk-sidebar__nav {
  flex: 1 1 auto;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-nav-group {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.dk-nav-group__label {
  padding: 4px 12px 3px;
  font-size: 11px;
  font-weight: 600;
  color: var(--md-sys-color-on-surface-variant);
  letter-spacing: 0.02em;
}

.dk-nav-item {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 38px;
  padding: 0 12px;
  border-radius: var(--dk-radius-md);
  text-decoration: none;
  color: var(--md-sys-color-on-surface-variant);
  font-size: 13.5px;
  font-weight: 500;
  transition:
    background-color 160ms var(--dk-ease-out-smooth),
    color 160ms var(--dk-ease-out-smooth);
}

.dk-nav-item:hover {
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface);
}

.dk-nav-item--active {
  background: var(--md-sys-color-surface-container-highest);
  color: var(--md-sys-color-on-surface);
  font-weight: 600;
}

.dk-nav-item__label {
  flex: 1 1 auto;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-nav-item__lock {
  color: var(--dk-color-warning);
  flex-shrink: 0;
}

.dk-sidebar__footer {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding-top: 8px;
}

.dk-sidebar__ext-link {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-radius: var(--dk-radius-md);
  text-decoration: none;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
  transition: background-color 150ms var(--dk-ease-out-smooth);
}

.dk-sidebar__ext-link:hover {
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface);
}

.dk-sidebar__operator {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container);
}

.dk-sidebar__avatar,
.dk-topbar__avatar {
  width: 30px;
  height: 30px;
  flex-shrink: 0;
  border-radius: 50%;
  display: grid;
  place-items: center;
  background: var(--md-sys-color-primary-container);
  color: var(--md-sys-color-on-primary-container);
  font-size: 12.5px;
  font-weight: 700;
}

.dk-sidebar__op-meta {
  flex: 1 1 auto;
  min-width: 0;
}

.dk-sidebar__op-name {
  font-size: 13px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-sidebar__op-uid {
  font-size: 11px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-workspace {
  padding: 12px 14px 14px 4px;
  min-width: 0;
}

.dk-topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 22px;
}

.dk-topbar__left,
.dk-topbar__right {
  display: flex;
  align-items: center;
  gap: 10px;
}

.dk-search-trigger {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  min-width: 240px;
  height: 34px;
  padding: 0 12px;
  border: none;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface-variant);
  font-family: inherit;
  font-size: 13px;
  cursor: pointer;
  transition: background-color 150ms var(--dk-ease-out-smooth);
}

.dk-search-trigger:hover {
  background: var(--md-sys-color-surface-container);
}

.dk-search-trigger__placeholder {
  flex: 1 1 auto;
  text-align: left;
}

.dk-search-trigger__kbd {
  padding: 1px 6px;
  border-radius: 6px;
  background: var(--md-sys-color-surface-container-lowest);
  font-size: 11px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}

.dk-highsec-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 12px;
  border: none;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface-variant);
  font-family: inherit;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
}

.dk-highsec-pill--active {
  background: var(--dk-color-success-container);
  color: var(--dk-color-success);
}

.dk-locale-picker {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 10px;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-locale-picker__select {
  border: none;
  outline: none;
  background: transparent;
  color: var(--md-sys-color-on-surface);
  font-family: inherit;
  font-size: 12.5px;
  cursor: pointer;
}

.dk-palette-wrap {
  position: relative;
}

.dk-palette-popover {
  position: absolute;
  top: 40px;
  right: 0;
  z-index: 50;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-surface-container-lowest);
  box-shadow: var(--dk-shadow-overlay);
}

.dk-swatch {
  width: 22px;
  height: 22px;
  border: none;
  border-radius: 50%;
  cursor: pointer;
}

.dk-canvas-content {
  padding: 8px 26px 32px;
}

@media (max-width: 960px) {
  .dk-shell {
    grid-template-columns: 74px minmax(0, 1fr);
  }
  .dk-search-trigger {
    min-width: 140px;
  }
}
</style>
