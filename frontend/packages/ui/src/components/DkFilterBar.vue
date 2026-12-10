<script setup lang="ts">
import DkButton from './DkButton.vue'
import DkField from './DkField.vue'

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
    <DkField
      v-if="showSearch"
      type="search"
      class="dk-filter-bar__search"
      :model-value="search"
      :placeholder="searchPlaceholder"
      :aria-label="searchPlaceholder"
      @update:model-value="value => emit('update:search', value)"
    />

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
  flex: 1 1 220px;
  max-width: 340px;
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
