<script setup lang="ts">
import { DkButton, DkElevatedCard, DkIcon } from '@dokidoki/ui'

const props = defineProps<{
  error?: { statusCode?: number; statusMessage?: string; message?: string }
}>()

function goHome() {
  clearError({ redirect: '/' })
}
</script>

<template>
  <main class="dk-err-page">
    <DkElevatedCard padding="lg" :level="2" class="dk-err-card">
      <div class="dk-err-head">
        <DkIcon name="alert-triangle" :size="24" />
        <h1>{{ props.error?.statusCode || 500 }}</h1>
      </div>
      <p class="dk-err-msg">
        {{ props.error?.statusMessage || props.error?.message || 'Unexpected console error.' }}
      </p>
      <DkButton variant="filled" icon="arrow-left" @click="goHome">
        Return to Console Overview
      </DkButton>
    </DkElevatedCard>
  </main>
</template>

<style scoped>
.dk-err-page {
  min-height: 100vh;
  display: grid;
  place-items: center;
  padding: 24px;
  background: var(--md-sys-color-surface-container-low);
}

.dk-err-card {
  width: min(440px, 100%);
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-err-head {
  display: flex;
  align-items: center;
  gap: 10px;
  color: var(--md-sys-color-error);
}

.dk-err-head h1 {
  margin: 0;
  font-size: 24px;
}

.dk-err-msg {
  margin: 0;
  font-size: 13.5px;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
