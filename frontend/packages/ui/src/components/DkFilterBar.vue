<script setup lang="ts">
import DkButton from './DkButton.vue'
import DkIcon from './DkIcon.vue'

withDefaults(
  defineProps<{
    search?: string
    searchPlaceholder?: string
    showSearch?: boolean
    showReset?: boolean
    loading?: boolean
    resetLabel?: string
    refreshLabel?: string
  }>(),
  {
    search: '',
    searchPlaceholder: 'Search...',
    showSearch: true,
    showReset: false,
    loading: false,
    resetLabel: 'Reset',
    refreshLabel: 'Refresh',
  },
)

const emit = defineEmits<{
  'update:search': [value: string]
  reset: []
  refresh: []
}>()
</script>

<template>
  <div class="dk-filter-bar">
    <div v-if="showSearch" class="dk-filter-bar__search">
      <DkIcon name="search" :size="15" class="dk-filter-bar__search-icon" />
      <input
        type="search"
        class="dk-filter-bar__input"
        :value="search"
        :placeholder="searchPlaceholder"
        @input="e => emit('update:search', (e.target as HTMLInputElement).value)"
      />
    </div>

    <div class="dk-filter-bar__controls">
      <slot />
    </div>

    <div class="dk-filter-bar__actions">
      <DkButton v-if="showReset" variant="text" size="sm" icon="rotate-ccw" @click="emit('reset')">
        {{ resetLabel }}
      </DkButton>
      <DkButton variant="tonal" size="sm" icon="refresh" :loading="loading" @click="emit('refresh')">
        {{ refreshLabel }}
      </DkButton>
      <slot name="actions" />
    </div>
  </div>
</template>

<style scoped>
.dk-filter-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  padding: 12px 14px;
  border-radius: var(--dk-radius-lg);
  background: var(--md-sys-color-surface-container-low);
}

.dk-filter-bar__search {
  position: relative;
  flex: 1 1 220px;
  max-width: 340px;
  display: flex;
  align-items: center;
}

.dk-filter-bar__search-icon {
  position: absolute;
  left: 11px;
  color: var(--md-sys-color-on-surface-variant);
  pointer-events: none;
}

.dk-filter-bar__input {
  width: 100%;
  height: 34px;
  padding: 0 12px 0 34px;
  border: none;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-lowest);
  color: var(--md-sys-color-on-surface);
  font-size: 13px;
  font-family: inherit;
}

.dk-filter-bar__input:focus-visible {
  outline: 2px solid var(--md-sys-color-primary);
  outline-offset: 1px;
}

.dk-filter-bar__controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  flex: 1 1 auto;
}

.dk-filter-bar__actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}
</style>
