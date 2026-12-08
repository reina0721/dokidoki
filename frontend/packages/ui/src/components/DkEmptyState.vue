<script setup lang="ts">
import DkButton from './DkButton.vue'
import DkIcon from './DkIcon.vue'

withDefaults(
  defineProps<{
    icon?: string
    title: string
    description?: string
    actionLabel?: string
  }>(),
  {
    icon: 'folder',
  },
)

defineEmits<{
  action: []
}>()
</script>

<template>
  <div class="dk-empty">
    <div class="dk-empty__icon">
      <DkIcon :name="icon" :size="24" />
    </div>
    <p class="dk-empty__title">{{ title }}</p>
    <p v-if="description" class="dk-empty__desc">{{ description }}</p>
    <DkButton v-if="actionLabel" variant="tonal" size="sm" @click="$emit('action')">
      {{ actionLabel }}
    </DkButton>
  </div>
</template>

<style scoped>
.dk-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 36px 20px;
  gap: 8px;
  text-align: center;
}

.dk-empty__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  border-radius: var(--dk-radius-lg);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-empty__title {
  margin: 4px 0 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--md-sys-color-on-surface);
}

.dk-empty__desc {
  margin: 0 0 6px;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
  max-width: 380px;
}
</style>
