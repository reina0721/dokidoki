<script setup lang="ts">
import type { NavContribution, NavGroup } from '@dokidoki/contracts'
import {
  HighSecElevateModal,
  ReauthModal,
  useAuth,
  useHighSec,
  usePermission,
} from '@dokidoki/platform-auth'
import { getBatchController, reportApiErrorToast, useBatchTasksStore } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkButton,
  DkSelect,
  DkBatchTaskBar,
  DkCommandPalette,
  DkIcon,
  DkIconButton,
  DkInsetCanvas,
  DkToastHost,
  vRipple,
  type DkPaletteCommand,
} from '@dokidoki/ui'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppearanceSettings from '../components/AppearanceSettings.vue'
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

const localeOptions = supportedLocales.map(value => ({ value, label: localeLabels[value] }))
const appearanceOpen = ref(false)
const narrowViewport = import.meta.client ? window.matchMedia('(max-width: 960px)') : undefined
const phoneViewport = import.meta.client ? window.matchMedia('(max-width: 700px)') : undefined
const phone = ref(phoneViewport?.matches ?? false)
function onPhoneChange(event: MediaQueryListEvent) {
  phone.value = event.matches
  shellUi.mobileSidebarOpen = false
}
const narrow = ref(narrowViewport?.matches ?? false)
const sidebarCollapsed = computed(() => narrow.value ? !shellUi.mobileSidebarOpen : shellUi.sidebarCollapsed)
const sidebarToggle = ref<InstanceType<typeof DkIconButton> | null>(null)
const sidebar = ref<HTMLElement | null>(null)
const mobilePanelOpen = computed(() => narrow.value && shellUi.mobileSidebarOpen)
watch(() => route.path, () => { shellUi.mobileSidebarOpen = false })

function toggleNavigation() {
  shellUi.toggleSidebar(narrow.value)
  if (mobilePanelOpen.value && phone.value) {
    requestAnimationFrame(() => sidebar.value?.querySelector<HTMLElement>('nav [aria-current="page"], nav a')?.focus())
  }
}

function closeNavigation() {
  shellUi.mobileSidebarOpen = false
  sidebarToggle.value?.$el.focus()
}

function onEscape(event: KeyboardEvent) {
  if (event.key === 'Escape' && mobilePanelOpen.value && !event.defaultPrevented &&
      !document.querySelector('md-dialog[open], [role="dialog"][data-state="open"], [role="menu"][data-state="open"]')) {
    closeNavigation()
  }
}

const searchShortcut = ref('Ctrl K')

function onViewportChange(event: MediaQueryListEvent) {
  narrow.value = event.matches
  shellUi.mobileSidebarOpen = false
}

onMounted(() => {
  if (/Mac|iPhone|iPad/i.test(navigator.platform)) searchShortcut.value = '⌘ K'
  phoneViewport?.addEventListener('change', onPhoneChange)
  narrowViewport?.addEventListener('change', onViewportChange)
  window.addEventListener('keydown', onEscape)
  void highSec.refresh()
})
onBeforeUnmount(() => {
  phoneViewport?.removeEventListener('change', onPhoneChange)
  narrowViewport?.removeEventListener('change', onViewportChange)
  window.removeEventListener('keydown', onEscape)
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

const activeGroup = computed(() => groupedNav.value.find(group => group.items.some(item => isActiveRoute(item.to))))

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
const searchExamples = computed(() => [
  { query: 'retention', label: t('shell.syntaxKeyword') },
  { query: 'uid:1001', label: t('shell.syntaxAccount') },
  { query: 'DK12345', label: t('shell.syntaxVideo') },
  { query: 'case:case-17', label: t('shell.syntaxCase') },
])

function paletteJumpLabel(query: string) {
  return t('shell.paletteJump', { query })
}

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

async function toggleThemeMode() {
  try {
    await auth.updateVisualSettings({ themeType: auth.isDark.value ? 'light' : 'dark' })
  } catch (err) {
    reportApiErrorToast(err, t('shell.appearance.saveFailed'))
  }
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
  <div class="dk-shell" :class="{ 'dk-shell--collapsed': sidebarCollapsed }">
    <aside id="dk-console-sidebar" ref="sidebar" class="dk-sidebar" :aria-label="t('shell.navigation')">
      <NuxtLink
        to="/"
        v-ripple
        class="dk-sidebar__brand dk-action-surface"
        aria-label="DokiDoki Console"
        :title="sidebarCollapsed ? 'DokiDoki Console' : undefined"
      >
        <span class="dk-sidebar__logo">
          <DkIcon name="sparkles" :size="21" />
        </span>
        <div v-if="!sidebarCollapsed" class="dk-sidebar__brand-text">
          <span class="dk-sidebar__brand-title">DokiDoki <small>Console</small></span>
          <span class="dk-sidebar__brand-sub">{{ t('shell.brandSubtitle') }}</span>
        </div>
      </NuxtLink>

      <nav class="dk-sidebar__nav" :aria-label="t('shell.navigation')">
        <div v-for="section in groupedNav" :key="section.group" class="dk-nav-group">
          <div v-if="!sidebarCollapsed" class="dk-nav-group__label">
            {{ section.label }}
          </div>
          <NuxtLink
            v-for="item in section.items"
            :key="item.id"
            v-ripple
            :to="item.to"
            class="dk-nav-item dk-action-surface dk-nav-surface"
            :aria-current="isActiveRoute(item.to) ? 'page' : undefined"
            :aria-label="t(item.labelKey)"
            :title="sidebarCollapsed ? t(item.labelKey) : undefined"
          >
            <DkIcon :name="item.icon" :size="17" class="dk-nav-item__icon" />
            <span v-if="!sidebarCollapsed" class="dk-nav-item__label">
              {{ t(item.labelKey) }}
            </span>
            <DkIcon
              v-if="!sidebarCollapsed && item.permissions?.requiresHighSec"
              name="lock"
              :size="13"
              class="dk-nav-item__lock"
            />
          </NuxtLink>
        </div>
      </nav>

      <div class="dk-sidebar__footer">
        <a
          v-if="communitySiteUrl"
          :href="communitySiteUrl"
          :aria-label="t('shell.openCommunity')"
          :title="sidebarCollapsed ? t('shell.openCommunity') : undefined"
          target="_blank"
          rel="noopener noreferrer"
          v-ripple
          class="dk-sidebar__ext-link dk-action-surface dk-nav-surface"
        >
          <DkIcon name="external-link" :size="14" />
          <span v-if="!sidebarCollapsed">{{ t('shell.openCommunity') }}</span>
        </a>

        <div class="dk-sidebar__operator">
          <div class="dk-sidebar__avatar" :title="auth.profile.value?.nickname || auth.profile.value?.username">
            {{ operatorInitial }}
          </div>
          <div v-if="!sidebarCollapsed" class="dk-sidebar__op-meta">
            <div class="dk-sidebar__op-name">
              {{ auth.profile.value?.nickname || auth.profile.value?.username || 'Operator' }}
            </div>
            <div class="dk-sidebar__op-uid dk-tabular">
              uid:{{ auth.profile.value?.uid ?? '—' }}
            </div>
          </div>
          <DkIconButton
            icon="log-out"
            :label="t('auth.signOut')"
            @click="onSignOut"
          />
        </div>
      </div>
    </aside>

    <div class="dk-workspace">
      <header class="dk-topbar">
        <div class="dk-topbar__left">
          <DkIconButton
            ref="sidebarToggle"
            icon="panel-left"
            :label="t('shell.toggleSidebar')"
            :aria-expanded="!sidebarCollapsed"
            aria-controls="dk-console-sidebar"
            @click="toggleNavigation"
          />
          <span v-if="activeGroup" class="dk-topbar__location">{{ activeGroup.label }}</span>
        </div>
        <div class="dk-topbar__right">
          <DkButton
            variant="tonal"
            size="sm"
            icon="search"
            class="dk-search-trigger"
            aria-haspopup="dialog"
            aria-keyshortcuts="Control+k Meta+k"
            :aria-label="t('shell.paletteLabel')"
            @click="shellUi.setPaletteOpen(true)"
          >
            <span class="dk-search-trigger__placeholder">{{ t('shell.searchPlaceholder') }}</span>
            <kbd aria-hidden="true" class="dk-search-trigger__kbd">{{ searchShortcut }}</kbd>
          </DkButton>

          <DkButton
            v-if="highSec.elevated.value"
            variant="success"
            size="sm"
            icon="unlock"
            class="dk-security dk-tabular"
            :aria-label="t('auth.highSecActive', { minutes: highSecMinutes })"
            :title="t('shell.clickToLockHighSec')"
            @click="highSec.lock()"
          >
            <span>{{ t('auth.highSecActive', { minutes: highSecMinutes }) }}</span>
          </DkButton>
          <DkButton
            v-else
            variant="tonal"
            size="sm"
            icon="lock"
            class="dk-security"
            :aria-label="t('auth.highSecLocked')"
            :title="t('auth.highSecLocked')"
            @click="highSec.ensureElevated()"
          >
            <span>{{ t('auth.highSecLocked') }}</span>
          </DkButton>

          <DkSelect
            appearance="compact"
            icon="globe"
            :model-value="locale"
            :options="localeOptions"
            :label="t('i18n.switchLanguage')"
            @update:model-value="setLocale"
          />

          <DkIconButton
            icon="sliders"
            :label="t('shell.appearance.title')"
            @click="appearanceOpen = true"
          />

          <DkIconButton
            :icon="auth.isDark.value ? 'sun' : 'moon'"
            :label="t('shell.toggleTheme')"
            @click="toggleThemeMode"
          />

          <DkIconButton
            icon="activity"
            :label="t('shell.diagTitle')"
            @click="shellUi.setDiagnosticsOpen(true)"
          />
        </div>
      </header>

      <DkInsetCanvas :inert="mobilePanelOpen && phone">
        <slot />
      </DkInsetCanvas>
    </div>
    <div v-if="mobilePanelOpen && phone" aria-hidden="true" class="dk-nav-backdrop" @click.self="closeNavigation" />

    <DkBatchTaskBar
      :task="batchStore.activeTask"
      :dismiss-label="t('shell.close')"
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
      :label="t('shell.paletteLabel')"
      :execute-label="t('shell.paletteExecute')"
      :clear-label="t('shell.paletteClear')"
      :syntax-label="t('shell.paletteSyntax')"
      :syntax-examples="searchExamples"
      :jump-label="paletteJumpLabel"
      :high-sec-label="t('shell.paletteHighSec')"
      :empty-text="t('shell.paletteEmpty')"
      @select="onSelectPaletteCommand"
      @quick-jump="navigateQuickJump"
    />
    <ReauthModal />
    <HighSecElevateModal />
    <AppearanceSettings v-model:open="appearanceOpen" />
    <DiagnosticsModal />
  </div>
</template>

<style scoped>
.dk-shell {
  display: grid;
  grid-template-columns: 246px minmax(0, 1fr);
  min-height: 100dvh;
  background: var(--dk-surface-canvas);
  color: var(--md-sys-color-on-surface);
  transition: grid-template-columns 220ms var(--dk-ease-out-smooth);
}

.dk-shell--collapsed {
  grid-template-columns: 74px minmax(0, 1fr);
}

.dk-sidebar {
  background: var(--dk-sidebar-surface);
  color: var(--dk-sidebar-on-surface);
  display: flex;
  flex-direction: column;
  padding: 16px 12px 12px;
  gap: 14px;
  position: sticky;
  top: 0;
  height: 100dvh;
  min-height: 0;
}

.dk-sidebar__brand {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 6px 8px;
  border-radius: var(--dk-radius-md);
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
  display: flex;
  align-items: baseline;
  gap: 6px;
  font-size: 17px;
  font-weight: 700;
  letter-spacing: -0.01em;
}

.dk-sidebar__brand-title small {
  font-size: 10px;
  font-weight: 650;
  letter-spacing: .08em;
  text-transform: uppercase;
  color: var(--md-sys-color-primary);
}

.dk-sidebar__brand-sub {
  font-size: 11px;
  color: var(--dk-sidebar-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.dk-sidebar__nav {
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: thin;
  scrollbar-color: transparent transparent;
  padding: 3px;
  flex: 1 1 auto;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-sidebar__nav:is(:hover, :focus-within) {
  scrollbar-color: color-mix(in srgb, var(--dk-sidebar-muted) 32%, transparent) transparent;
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
  color: var(--dk-sidebar-muted);
  letter-spacing: 0.02em;
}

.dk-nav-item {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 36px;
  padding: 6px 12px;
  border-radius: var(--dk-radius-pill);
  text-decoration: none;
  font-size: 13.5px;
  font-weight: 500;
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
}

.dk-sidebar__operator {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container);
}

.dk-shell--collapsed :is(.dk-sidebar__brand, .dk-nav-item, .dk-sidebar__ext-link) {
  justify-content: center;
  padding-inline: 0;
}

.dk-shell--collapsed .dk-sidebar__operator {
  flex-direction: column;
  gap: 4px;
  padding: 6px 0;
}

.dk-sidebar__avatar {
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
  min-width: 0;
  min-height: 100dvh;
  display: flex;
  flex-direction: column;
  --dk-workspace-gutter: clamp(16px, 2.4vw, 40px);
}

.dk-topbar {
  position: sticky;
  top: 0;
  z-index: 8;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 58px;
  padding: 8px var(--dk-workspace-gutter);
  background: var(--dk-surface-canvas);
}
.dk-topbar__left, .dk-topbar__right {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
}
.dk-topbar__left { gap: 12px; }
.dk-topbar__location {
  color: var(--md-sys-color-on-surface-variant);
  font-size: 12px;
  font-weight: 550;
}
.dk-search-trigger {
  --md-filled-tonal-button-container-shape: var(--dk-radius-pill);
  --md-filled-tonal-button-container-color: var(--dk-surface-inset);
}
.dk-search-trigger__kbd {
  margin-inline-start: 8px;
  color: var(--md-sys-color-on-surface-variant);
  font: 10px/1.5 ui-monospace, monospace;
}
.dk-nav-backdrop { display: none; }

@media (max-width: 1080px) {
  .dk-topbar__location { display: none; }
}
@media (max-width: 700px) {
  .dk-shell, .dk-shell--collapsed { grid-template-columns: minmax(0, 1fr); }
  .dk-sidebar {
    position: fixed;
    inset: 56px auto 0 0;
    height: calc(100dvh - 56px);
    width: min(280px, 85vw);
    z-index: 11;
    border-start-end-radius: var(--dk-radius-lg);
    box-shadow: var(--dk-shadow-overlay);
  }
  .dk-shell--collapsed .dk-sidebar { display: none; }
  .dk-topbar { min-height: 56px; padding: 8px; gap: 2px; z-index: 12; }
  .dk-topbar__right { gap: 1px; }
  .dk-search-trigger__kbd, .dk-search-trigger__placeholder, .dk-security span { display: none; }
  .dk-search-trigger, .dk-security {
    min-width: 34px;
    --md-filled-tonal-button-leading-space: 6px;
    --md-filled-tonal-button-trailing-space: 6px;
    --md-filled-tonal-button-with-leading-icon-leading-space: 6px;
    --md-filled-tonal-button-with-leading-icon-trailing-space: 6px;
    --md-filled-button-with-leading-icon-leading-space: 6px;
    --md-filled-button-with-leading-icon-trailing-space: 6px;
  }
  .dk-nav-backdrop {
    display: block;
    position: fixed;
    inset: 56px 0 0;
    z-index: 10;
    padding: 0;
    border: 0;
    background: color-mix(in srgb, var(--md-sys-color-on-surface) 22%, transparent);
  }
}
</style>
