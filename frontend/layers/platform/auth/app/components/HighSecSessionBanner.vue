<script setup lang="ts">
import { useHighSec } from '../composables/useHighSec.ts'
import { reportApiErrorToast } from '@dokidoki/platform-data'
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
  try {
    await highSec.lock()
  } catch (err) {
    reportApiErrorToast(err, t('auth.highSecPanel.lockFailed'))
  } finally {
    emit('locked')
  }
}
</script>

<template>
  <section
    class="dk-highsec-banner"
    :class="highSec.elevated.value ? 'dk-highsec-banner--active' : 'dk-highsec-banner--locked'"
  >
    <div class="dk-highsec-banner__info">
      <div class="dk-highsec-banner__icon">
        <DkIcon :name="highSec.elevated.value ? 'unlock' : 'lock'" :size="18" />
      </div>
      <div class="dk-highsec-banner__copy">
        <div class="dk-highsec-banner__title-row">
          <span class="dk-highsec-banner__title">
            {{
              highSec.elevated.value
                ? t('auth.highSecPanel.elevatedTitle')
                : t('auth.highSecPanel.lockedTitle')
            }}
          </span>
          <DkBadge
            size="sm"
            :tone="highSec.elevated.value ? 'warning' : 'neutral'"
            :icon="highSec.elevated.value ? 'shield-check' : 'shield-alert'"
          >
            {{
              highSec.elevated.value
                ? t('auth.highSecPanel.ttlBadge', { minutes: minutesRemaining })
                : t('auth.highSecPanel.bearerRequired')
            }}
          </DkBadge>
        </div>
        <p class="dk-highsec-banner__desc">
          {{ description || t('auth.highSecPanel.defaultDescription') }}
        </p>
      </div>
    </div>

    <div class="dk-highsec-banner__actions">
      <DkButton
        v-if="!highSec.elevated.value"
        variant="security"
        size="sm"
        icon="unlock"
        @click="onUnlock"
      >
        {{ t('auth.highSecPanel.unlockButton') }}
      </DkButton>
      <DkButton v-else variant="tonal" size="sm" icon="lock" @click="onLock">
        {{ t('auth.highSecPanel.lockButton') }}
      </DkButton>
    </div>
  </section>
</template>

<style scoped>
.dk-highsec-banner {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 14px 18px;
  border-radius: var(--dk-radius-lg);
  transition: background-color 180ms var(--dk-ease-out-smooth);
}

.dk-highsec-banner--locked {
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface);
}

.dk-highsec-banner--active {
  background: var(--md-sys-color-surface-container-high);
  color: var(--md-sys-color-on-surface);
}

.dk-highsec-banner__info {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  min-width: 0;
  flex: 1 1 280px;
}

.dk-highsec-banner__icon {
  width: 36px;
  height: 36px;
  flex-shrink: 0;
  border-radius: var(--dk-radius-md);
  display: grid;
  place-items: center;
  background: var(--dk-color-warning-container);
  color: var(--md-sys-color-on-surface);
}

.dk-highsec-banner__copy {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.dk-highsec-banner__title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-highsec-banner__title {
  font-size: var(--dk-text-base);
  font-weight: 600;
}

.dk-highsec-banner__desc {
  margin: 0;
  font-size: var(--dk-text-sm);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-highsec-banner__actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
</style>
