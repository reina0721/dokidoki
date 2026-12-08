<script setup lang="ts">
import { useHighSec } from '@dokidoki/platform-auth'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkBadge, DkButton, DkIcon } from '@dokidoki/ui'
import { computed } from 'vue'

defineProps<{
  description?: string
}>()

const emit = defineEmits<{
  elevated: []
  locked: []
}>()

const { t } = useConsoleI18n()
const highSec = useHighSec()

const minutesRemaining = computed(() =>
  Math.max(1, Math.ceil(highSec.remainingSeconds.value / 60)),
)

async function onUnlock() {
  const ok = await highSec.ensureElevated()
  if (ok) emit('elevated')
}

async function onLock() {
  await highSec.lock()
  emit('locked')
}
</script>

<template>
  <div
    class="dk-commerce-highsec"
    :class="
      highSec.elevated.value
        ? 'dk-commerce-highsec--active'
        : 'dk-commerce-highsec--locked'
    "
  >
    <div class="dk-commerce-highsec__info">
      <div class="dk-commerce-highsec__icon">
        <DkIcon :name="highSec.elevated.value ? 'unlock' : 'lock'" :size="18" />
      </div>
      <div class="dk-commerce-highsec__copy">
        <div class="dk-commerce-highsec__title-row">
          <span class="dk-commerce-highsec__title">
            {{
              highSec.elevated.value
                ? t('commerce.highSec.elevatedTitle')
                : t('commerce.highSec.lockedTitle')
            }}
          </span>
          <DkBadge
            size="sm"
            :tone="highSec.elevated.value ? 'success' : 'warning'"
            :icon="highSec.elevated.value ? 'shield-check' : 'shield-alert'"
          >
            {{
              highSec.elevated.value
                ? t('commerce.highSec.ttlBadge', { minutes: minutesRemaining })
                : t('commerce.highSec.bearerRequired')
            }}
          </DkBadge>
        </div>
        <p class="dk-commerce-highsec__desc">
          {{ description || t('commerce.highSec.defaultDescription') }}
        </p>
      </div>
    </div>

    <div class="dk-commerce-highsec__actions">
      <DkButton
        v-if="!highSec.elevated.value"
        variant="filled"
        size="sm"
        icon="unlock"
        @click="onUnlock"
      >
        {{ t('commerce.highSec.unlockButton') }}
      </DkButton>
      <DkButton v-else variant="tonal" size="sm" icon="lock" @click="onLock">
        {{ t('commerce.highSec.lockButton') }}
      </DkButton>
    </div>
  </div>
</template>

<style scoped>
.dk-commerce-highsec {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 14px 18px;
  border-radius: var(--dk-radius-lg);
  transition: background-color 180ms var(--dk-ease-out-smooth);
}

.dk-commerce-highsec--locked {
  background: var(--dk-color-warning-container);
  color: var(--md-sys-color-on-surface);
}

.dk-commerce-highsec--active {
  background: var(--dk-color-success-container);
  color: var(--md-sys-color-on-surface);
}

.dk-commerce-highsec__info {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  min-width: 0;
  flex: 1 1 280px;
}

.dk-commerce-highsec__icon {
  width: 36px;
  height: 36px;
  flex-shrink: 0;
  border-radius: var(--dk-radius-md);
  display: grid;
  place-items: center;
  background: var(--md-sys-color-surface-container-lowest);
  color: var(--md-sys-color-on-surface);
}

.dk-commerce-highsec__copy {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.dk-commerce-highsec__title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-commerce-highsec__title {
  font-size: 13.5px;
  font-weight: 600;
}

.dk-commerce-highsec__desc {
  margin: 0;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-commerce-highsec__actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
</style>
