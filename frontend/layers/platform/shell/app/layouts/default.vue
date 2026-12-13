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
  DkAvatar,
  DkBreadcrumbs,
  DkButton,
  DkActionMenu,
  DkKbd,
  DkSelect,
  DkBatchTaskBar,
  DkCommandPalette,
  DkIcon,
  DkIconButton,
  DkInsetCanvas,
  DkTooltip,
  DkWorkPage,
  DkElevatedCard,
  DkEmptyState,
  DkToastHost,
  vRipple,
  type DkBreadcrumbItem,
  type DkPaletteCommand,
} from '@dokidoki/ui'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { isNavigationFailure, NavigationFailureType, useRoute, useRouter } from 'vue-router'
import SidebarNavigation from '../components/SidebarNavigation.vue'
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
const { t, locale, supportedLocales, localeLabels } = useConsoleI18n()
const { navItems, commands } = useConsoleKernel()
const { navigateQuickJump } = useEntityNavigator()

const localeOptions = supportedLocales.map(value => ({ value, label: localeLabels[value] }))
const topbarScrolled = ref(false)
shellUi.rememberWorkspaceRoute(route.fullPath)
function syncTopbarScroll() {
  if (typeof window === 'undefined') return
  topbarScrolled.value = window.scrollY > 6
}
const narrowViewport = import.meta.client ? window.matchMedia('(max-width: 1024px)') : undefined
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
const stopNavigationListener = router.afterEach((to, from, failure) => {
  if (!failure) {
    shellUi.rememberWorkspaceRoute(to.fullPath)
  }
  if (!failure && to.path === from.path && !sidebar.value?.contains(document.activeElement)) return
  if (!mobilePanelOpen.value || (failure && !isNavigationFailure(failure, NavigationFailureType.duplicated))) return
  if (phone.value) closeNavigation()
  else shellUi.mobileSidebarOpen = false
})
onBeforeUnmount(stopNavigationListener)

function toggleNavigation() {
  shellUi.toggleSidebar(narrow.value)
  if (mobilePanelOpen.value && phone.value) {
    requestAnimationFrame(() => {
      if (mobilePanelOpen.value) (sidebar.value?.querySelector<HTMLElement>('nav [aria-current="page"]')
        ?? sidebar.value?.querySelector<HTMLElement>('nav button, nav a'))?.focus()
    })
  }
}

function closeNavigation() {
  shellUi.mobileSidebarOpen = false
  sidebarToggle.value?.focus()
}

function onEscape(event: KeyboardEvent) {
  if (event.key === 'Escape' && mobilePanelOpen.value && !event.defaultPrevented &&
      !document.querySelector('[role="dialog"][data-state="open"], [role="alertdialog"][data-state="open"], [role="menu"][data-state="open"], [role="listbox"][data-state="open"]')) {
    closeNavigation()
  }
}

const searchShortcut = ref('Ctrl K')

const secondaryTools = computed(() => [
  { id: 'appearance', label: t('shell.appearance.title'), icon: 'sliders' },
  { id: 'theme', label: t('shell.toggleTheme'), icon: auth.isDark.value ? 'sun' : 'moon' },
  { id: 'diagnostics', label: t('shell.diagTitle'), icon: 'activity' },
])
function openTool(id: string) {
  if (id === 'theme') void toggleThemeMode()
  if (id === 'appearance') {
    if (route.path.startsWith('/settings') && route.path !== '/settings/diagnostics') {
      void router.push(shellUi.lastWorkspaceRoute || '/')
    } else {
      shellUi.rememberWorkspaceRoute(route.fullPath)
      void router.push('/settings/appearance')
    }
  }
  if (id === 'diagnostics') {
    if (route.path === '/settings/diagnostics') {
      void router.push(shellUi.lastWorkspaceRoute || '/')
    } else {
      shellUi.rememberWorkspaceRoute(route.fullPath)
      void router.push('/settings/diagnostics')
    }
  }
}

function onViewportChange(event: MediaQueryListEvent) {
  narrow.value = event.matches
  shellUi.mobileSidebarOpen = false
}

onMounted(() => {
  if (/Mac|iPhone|iPad/i.test(navigator.platform)) searchShortcut.value = '⌘ K'
  syncTopbarScroll()
  phoneViewport?.addEventListener('change', onPhoneChange)
  narrowViewport?.addEventListener('change', onViewportChange)
  window.addEventListener('keydown', onEscape)
  window.addEventListener('scroll', syncTopbarScroll, { passive: true })
  void highSec.refresh()
})
onBeforeUnmount(() => {
  phoneViewport?.removeEventListener('change', onPhoneChange)
  narrowViewport?.removeEventListener('change', onViewportChange)
  window.removeEventListener('keydown', onEscape)
  window.removeEventListener('scroll', syncTopbarScroll)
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

const deniedWorkspace = computed(() => {
  const matches = navItems.filter(item => {
    const destination = router.resolve(item.to)
    return route.name != null ? destination.name === route.name : destination.path === route.path
  })
  return matches.length && !matches.some(item => can(item.permissions)) ? matches[0] : undefined
})
const availableWorkspace = computed(() => groupedNav.value[0]?.items[0])
function returnToWorkspace() {
  if (availableWorkspace.value) void router.replace(availableWorkspace.value.to)
}

const SETTINGS_SECTIONS = [
  { id: 'appearance', icon: 'palette', shortcut: 'Ctrl ,' },
  { id: 'layout', icon: 'layout-grid', shortcut: undefined },
  { id: 'motion', icon: 'sparkles', shortcut: undefined },
  { id: 'language', icon: 'globe', shortcut: undefined },
  { id: 'preferences', icon: 'sliders', shortcut: undefined },
  { id: 'shortcuts', icon: 'keyboard', shortcut: undefined },
  { id: 'diagnostics', icon: 'activity', shortcut: 'Ctrl Shift D' },
] as const

const activeGroup = computed(() => groupedNav.value.find(group => group.items.some(item => isActiveRoute(item.to))))
const activeNavItem = computed(() => activeGroup.value?.items.find(item => isActiveRoute(item.to)))
const topbarCrumbs = computed<DkBreadcrumbItem[]>(() => {
  if (route.path.startsWith('/settings')) {
    const seg = String(route.params.section || 'appearance')
    const matched = SETTINGS_SECTIONS.find(s => s.id === seg) ?? SETTINGS_SECTIONS[0]
    return phone.value
      ? [{ label: t('shell.settings.title') }]
      : [{ label: t('shell.settings.title') }, { label: t(`shell.settings.nav.${matched.id}`) }]
  }
  if (!activeGroup.value) return []
  if (phone.value || !activeNavItem.value) {
    return [{ label: activeGroup.value.label }]
  }
  return [
    { label: activeGroup.value.label },
    { label: t(activeNavItem.value.labelKey) },
  ]
})

const paletteCommands = computed<DkPaletteCommand[]>(() => {
  const extCommands = commands
    .filter(c => can(c.permissions))
    .map(c => ({
      id: c.id,
      label: t(c.titleKey),
      group: c.subtitleKey ? t(c.subtitleKey) : undefined,
      icon: c.icon,
      keywords: c.keywords ? [...c.keywords] : undefined,
      shortcut: c.shortcut,
      highSec: c.permissions?.requiresHighSec,
    }))
  const settingsCommands: DkPaletteCommand[] = SETTINGS_SECTIONS.map(sec => ({
    id: `shell.settings.${sec.id}`,
    label: `${t('shell.settings.title')} · ${t(`shell.settings.nav.${sec.id}`)}`,
    group: t('shell.settings.groupConsole'),
    icon: sec.icon,
    keywords: ['settings', 'preferences', sec.id, t(`shell.settings.nav.${sec.id}`)],
    shortcut: sec.shortcut,
  }))
  return [...extCommands, ...settingsCommands]
})
const searchExamples = computed(() => [
  { query: 'retention', label: t('shell.syntaxKeyword') },
  { query: 'uid:1001', label: t('shell.syntaxAccount') },
  { query: 'DK12345', label: t('shell.syntaxVideo') },
  { query: 'case:case-17', label: t('shell.syntaxCase') },
])

function paletteJumpLabel(query: string) {
  return t('shell.paletteJump', { query })
}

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

async function onLocaleChange(next: string) {
  try {
    await auth.updateVisualSettings({ locale: next })
  } catch (err) {
    reportApiErrorToast(err, t('shell.appearance.saveFailed'))
  }
}

async function onSelectPaletteCommand(cmd: DkPaletteCommand) {
  if (cmd.id.startsWith('shell.settings.')) {
    const sec = cmd.id.slice('shell.settings.'.length)
    shellUi.rememberWorkspaceRoute(route.fullPath)
    await router.push(`/settings/${sec}`)
    return
  }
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
    <aside
      id="dk-console-sidebar"
      ref="sidebar"
      class="dk-sidebar"
      :aria-label="t('shell.navigation')"
      :inert="(phone && sidebarCollapsed) || undefined"
    >
      <DkTooltip label="DokiDoki Console" :disabled="!sidebarCollapsed" side="right">
        <NuxtLink
          to="/"
          v-ripple
          class="dk-sidebar__brand dk-action-surface"
          aria-label="DokiDoki Console"
        >
          <span class="dk-sidebar__logo">
            <DkIcon name="sparkles" :size="20" />
          </span>
          <div v-if="!sidebarCollapsed" class="dk-sidebar__brand-text">
            <span class="dk-sidebar__brand-title">DokiDoki <small>Console</small></span>
            <span class="dk-sidebar__brand-sub">{{ t('shell.brandSubtitle') }}</span>
          </div>
        </NuxtLink>
      </DkTooltip>

      <SidebarNavigation
        :label="t('shell.navigation')" :groups="groupedNav" :active-group="activeGroup?.group"
        :active-id="activeGroup?.items.find(item => isActiveRoute(item.to))?.id"
        :compact="sidebarCollapsed" :phone="phone"
      />

      <div class="dk-sidebar__footer">
        <DkTooltip v-if="communitySiteUrl" :label="t('shell.openCommunity')" :disabled="!sidebarCollapsed" side="right">
          <a
            :href="communitySiteUrl"
            :aria-label="t('shell.openCommunity')"
            target="_blank"
            rel="noopener noreferrer"
            v-ripple
            class="dk-sidebar__ext-link dk-action-surface dk-nav-surface"
          >
            <DkIcon name="external-link" :size="14" />
            <span v-if="!sidebarCollapsed">{{ t('shell.openCommunity') }}</span>
          </a>
        </DkTooltip>

        <div class="dk-sidebar__operator">
          <DkTooltip :label="auth.profile.value?.nickname || auth.profile.value?.username || 'Operator'" :disabled="!sidebarCollapsed" side="right">
            <DkAvatar
              :name="auth.profile.value?.nickname || auth.profile.value?.username || 'A'"
              size="sm"
              tone="sidebar"
            />
          </DkTooltip>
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
            :tooltip-side="sidebarCollapsed ? 'right' : 'top'"
            @click="onSignOut"
          />
        </div>
      </div>
    </aside>

    <div class="dk-workspace">
      <header class="dk-topbar" :data-scrolled="topbarScrolled ? 'true' : undefined">
        <div class="dk-topbar__left">
          <DkIconButton
            ref="sidebarToggle"
            icon="panel-left"
            :label="t('shell.toggleSidebar')"
            :aria-expanded="!sidebarCollapsed"
            aria-controls="dk-console-sidebar"
            @click="toggleNavigation"
          />
          <DkBreadcrumbs
            v-if="topbarCrumbs.length"
            :items="topbarCrumbs"
            :label="t('shell.navigation')"
            class="dk-topbar__location"
          />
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
            <DkKbd size="xs" aria-hidden="true" class="dk-search-trigger__kbd">{{ searchShortcut }}</DkKbd>
          </DkButton>

          <DkTooltip v-if="highSec.elevated.value" :label="t('shell.clickToLockHighSec')">
            <DkButton
              variant="success"
              size="sm"
              icon="unlock"
              class="dk-security dk-tabular"
              :aria-label="t('auth.highSecActive', { minutes: highSecMinutes })"
              @click="highSec.lock()"
            >
              <span>{{ t('auth.highSecActive', { minutes: highSecMinutes }) }}</span>
            </DkButton>
          </DkTooltip>
          <DkButton
            v-else
            variant="tonal"
            size="sm"
            icon="lock"
            class="dk-security dk-security--locked"
            :aria-label="t('auth.highSecLocked')"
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
            @update:model-value="onLocaleChange"
          />

          <DkActionMenu
            v-if="narrow"
            data-dk-tool-trigger="more"
            :label="t('shell.moreTools')"
            :items="secondaryTools"
            @select="openTool"
          />
          <template v-else>
            <DkIconButton
              v-for="tool in secondaryTools"
              :key="tool.id"
              :data-dk-tool-trigger="tool.id"
              :icon="tool.icon"
              :label="tool.label"
              @click="openTool(tool.id)"
            />
          </template>
        </div>
      </header>

      <DkInsetCanvas :inert="mobilePanelOpen && phone">
        <DkWorkPage v-if="deniedWorkspace" :title="t(deniedWorkspace.labelKey)" :description="t('shell.access.summary')">
          <DkElevatedCard>
            <DkEmptyState
              icon="lock" :title="t('shell.access.title')" :description="t('shell.access.guidance')"
              :action-label="availableWorkspace ? t('shell.access.return', { workspace: t(availableWorkspace.labelKey) }) : undefined"
              @action="returnToWorkspace"
            />
          </DkElevatedCard>
        </DkWorkPage>
        <slot v-else />
      </DkInsetCanvas>
    </div>
    <Transition name="dk-backdrop-fade">
      <div v-if="mobilePanelOpen && phone" aria-hidden="true" class="dk-nav-backdrop" @click.self="closeNavigation" />
    </Transition>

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

:global(:root[data-booting='true']) .dk-shell {
  transition: none;
}

.dk-sidebar {
  background: var(--dk-sidebar-surface);
  color: var(--dk-sidebar-on-surface);
  box-shadow: var(--dk-sidebar-shadow);
  z-index: var(--dk-z-sidebar, 30);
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
  background: var(--dk-sidebar-logo-bg);
  color: var(--dk-sidebar-logo-fg);
  box-shadow: var(--dk-shadow-primary);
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
  color: var(--dk-sidebar-brand-tag);
}

.dk-sidebar__brand-sub {
  font-size: 11px;
  color: var(--dk-sidebar-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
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
  background: var(--dk-sidebar-operator-bg);
}

.dk-sidebar__operator :deep(.dk-icon-btn) {
  color: var(--dk-sidebar-muted);
}
.dk-sidebar__operator :deep(.dk-icon-btn:not(:disabled):hover) {
  background: var(--dk-sidebar-hover);
  color: var(--dk-sidebar-on-surface);
}

.dk-shell--collapsed :is(.dk-sidebar__brand, .dk-sidebar__ext-link) {
  justify-content: center;
  padding-inline: 0;
}

.dk-shell--collapsed .dk-sidebar__operator {
  flex-direction: column;
  gap: 4px;
  padding: 6px 0;
}

.dk-sidebar__op-meta {
  flex: 1 1 auto;
  min-width: 0;
}

.dk-sidebar__op-name {
  font-size: var(--dk-text-body);
  font-weight: var(--dk-weight-semibold);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-sidebar__op-uid {
  font-size: var(--dk-text-2xs);
  color: var(--dk-sidebar-muted);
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
  z-index: var(--dk-z-topbar, 20);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 54px;
  padding: 8px var(--dk-workspace-gutter);
  background: var(--dk-surface-canvas);
  transition:
    background-color var(--dk-duration-base, 185ms) var(--dk-ease-out-smooth),
    box-shadow var(--dk-duration-base, 185ms) var(--dk-ease-out-smooth);
}
.dk-topbar[data-scrolled='true'] {
  background: var(--dk-surface-topbar-scrolled);
  backdrop-filter: blur(12px);
  box-shadow: var(--dk-shadow-topbar);
}
.dk-topbar__left, .dk-topbar__right {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.dk-topbar__left { gap: 12px; }
.dk-topbar__location {
  color: var(--md-sys-color-on-surface-variant);
  font-size: 12px;
  font-weight: 550;
}
.dk-search-trigger {
  --dk-btn-shape: var(--dk-radius-pill);
  --dk-btn-bg: var(--dk-surface-inset);
}
.dk-security {
  --dk-btn-shape: var(--dk-radius-pill);
}
.dk-security--locked {
  --dk-btn-bg: var(--dk-surface-inset);
  --dk-btn-fg: var(--md-sys-color-on-surface-variant);
}
.dk-search-trigger__kbd {
  margin-inline-start: 6px;
}
.dk-nav-backdrop { display: none; }

@media (max-width: 1080px) {
  .dk-topbar__location { display: none; }
}
@media (min-width: 701px) and (max-width: 1024px) {
  .dk-shell { grid-template-columns: min(218px, 25vw) minmax(0,1fr); }
  .dk-shell--collapsed { grid-template-columns: 68px minmax(0,1fr); }
  .dk-sidebar { padding-inline: 8px; }
  .dk-search-trigger__kbd { display: none; }
}
@media (max-width: 700px) {
  .dk-shell, .dk-shell--collapsed { grid-template-columns: minmax(0, 1fr); }
  .dk-sidebar {
    position: fixed;
    inset: 56px auto 0 0;
    height: calc(100dvh - 56px);
    width: min(280px, 85vw);
    z-index: 31;
    border-start-end-radius: var(--dk-radius-lg);
    box-shadow: var(--dk-shadow-overlay);
    transform: translateX(0);
    opacity: 1;
    visibility: visible;
    transition:
      transform var(--dk-duration-spatial, 230ms) var(--dk-ease-out-smooth),
      opacity var(--dk-duration-fast, 150ms) var(--dk-ease-out-smooth),
      visibility 0s linear 0s;
  }
  .dk-shell--collapsed .dk-sidebar {
    transform: translateX(-104%);
    opacity: 0;
    visibility: hidden;
    pointer-events: none;
    transition:
      transform var(--dk-duration-fast, 150ms) var(--dk-ease-exit),
      opacity var(--dk-duration-micro, 110ms) var(--dk-ease-exit),
      visibility 0s linear var(--dk-duration-fast, 150ms);
  }
  .dk-topbar { min-height: 56px; padding: 8px; gap: 2px; z-index: 32; }
  .dk-topbar__right { gap: 1px; }
  .dk-search-trigger__kbd, .dk-search-trigger__placeholder, .dk-security span { display: none; }
  .dk-search-trigger, .dk-security {
    min-width: 34px;
    --dk-btn-px: 6px;
  }
  .dk-nav-backdrop {
    display: block;
    position: fixed;
    inset: 56px 0 0;
    z-index: 30;
    padding: 0;
    border: 0;
    background: color-mix(in srgb, var(--md-sys-color-on-surface) 24%, transparent);
    backdrop-filter: blur(2px);
  }
  .dk-backdrop-fade-enter-active {
    transition: opacity var(--dk-duration-fast, 150ms) var(--dk-ease-out-smooth);
  }
  .dk-backdrop-fade-leave-active {
    transition: opacity var(--dk-duration-micro, 110ms) var(--dk-ease-exit);
  }
  .dk-backdrop-fade-enter-from,
  .dk-backdrop-fade-leave-to {
    opacity: 0;
  }
}
</style>
