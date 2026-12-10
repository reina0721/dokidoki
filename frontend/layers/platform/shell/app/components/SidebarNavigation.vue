<script setup lang="ts">
import type { NavContribution, NavGroup } from '@dokidoki/contracts'
import { DkNavFlyout, DkNavGroupButton } from '@dokidoki/ui'
import { nextTick, ref, watch } from 'vue'
import SidebarNavLink from './SidebarNavLink.vue'

const props = defineProps<{
  label: string
  groups: { group: NavGroup; label: string; items: NavContribution[] }[]
  activeGroup?: NavGroup
  activeId?: string
  compact: boolean
  phone: boolean
}>()
const icons: Record<NavGroup, string> = {
  workspace: 'dashboard', content: 'shield-check', identity: 'users',
  community: 'globe', operations: 'shopping-bag', system: 'settings',
}
const nav = ref<HTMLElement>()
const expanded = ref<NavGroup | null>(null)
const flyout = ref<NavGroup | null>(null)

function revealCurrent() {
  expanded.value = props.activeGroup ?? null
  flyout.value = null
}
watch([() => props.activeId, () => props.activeGroup, () => props.compact], revealCurrent, { immediate: true })
watch(() => props.groups.map(section => section.group), groups => {
  if (expanded.value && !groups.includes(expanded.value)) expanded.value = null
  if (flyout.value && !groups.includes(flyout.value)) flyout.value = null
})
function setFlyout(group: NavGroup, open: boolean) {
  if (open) flyout.value = group
  else if (flyout.value === group) flyout.value = null
}
function closeGroup(event: KeyboardEvent, group: NavGroup) {
  if (props.phone || expanded.value !== group) return
  event.preventDefault()
  expanded.value = null
  void nextTick(() => nav.value?.querySelector<HTMLElement>(`[data-nav-group="${group}"] > button`)?.focus())
}
</script>

<template>
  <nav ref="nav" class="dk-sidebar__nav" :aria-label="label">
    <div v-for="section in groups" :key="section.group" class="dk-nav-group" :data-nav-group="section.group">
      <SidebarNavLink
        v-if="section.items.length === 1 && section.items[0]"
        :item="section.items[0]" :current="activeId === section.items[0].id" :compact="compact"
      />
      <DkNavFlyout
        v-else-if="compact" :open="flyout === section.group" :label="section.label"
        @update:open="open => setFlyout(section.group, open)"
      >
        <template #trigger>
          <DkNavGroupButton
            compact :icon="icons[section.group]" :label="section.label" :current="activeGroup === section.group"
          />
        </template>
        <SidebarNavLink
          v-for="item in section.items" :key="item.id" :item="item" :current="activeId === item.id"
        />
      </DkNavFlyout>
      <template v-else>
        <DkNavGroupButton
          :icon="icons[section.group]" :label="section.label" :current="activeGroup === section.group"
          :aria-expanded="expanded === section.group" :aria-controls="`dk-nav-links-${section.group}`"
          @keydown.esc="closeGroup($event, section.group)"
          @click="expanded = expanded === section.group ? null : section.group"
        />
        <Transition name="dk-nav-reveal">
          <div
            v-show="expanded === section.group" :id="`dk-nav-links-${section.group}`" class="dk-nav-group__panel"
            :inert="expanded !== section.group" @keydown.esc="closeGroup($event, section.group)"
          >
            <div class="dk-nav-group__clip">
              <div class="dk-nav-group__links">
                <SidebarNavLink v-for="item in section.items" :key="item.id" :item="item" :current="activeId === item.id" />
              </div>
            </div>
          </div>
        </Transition>
      </template>
    </div>
  </nav>
</template>

<style scoped>
.dk-sidebar__nav {
  min-height: 0; overflow-y: auto; overscroll-behavior: contain; scrollbar-width: thin;
  scrollbar-color: transparent transparent; padding: 3px; flex: 1 1 auto;
  display: flex; flex-direction: column; gap: 4px;
}
.dk-sidebar__nav:is(:hover, :focus-within) { scrollbar-color: color-mix(in srgb, var(--dk-sidebar-muted) 30%, transparent) transparent; }
.dk-nav-group { flex: none; min-inline-size: 0; }
.dk-nav-group__panel { display: grid; grid-template-rows: 1fr; }
.dk-nav-group__clip { min-block-size: 0; overflow: hidden; }
.dk-nav-group__links {
  display: grid; gap: 2px; margin: 2px 0 5px 17px; padding-inline-start: 6px;
  border-inline-start: 1px solid color-mix(in srgb, var(--dk-sidebar-muted) 18%, transparent);
}
.dk-nav-reveal-enter-active, .dk-nav-reveal-leave-active { transition: grid-template-rows 150ms var(--dk-ease-out-smooth); }
.dk-nav-reveal-enter-from, .dk-nav-reveal-leave-to { grid-template-rows: 0fr; }
:root[data-reduced-motion=true] .dk-nav-group__panel { transition: none; }
@media (prefers-reduced-motion: reduce) { .dk-nav-group__panel { transition: none; } }
</style>
