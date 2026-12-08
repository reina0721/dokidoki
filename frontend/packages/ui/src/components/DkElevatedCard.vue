<script setup lang="ts">
import { onMounted } from 'vue'
import { ensureMdElevation } from '../material-adapter/registry.ts'
import { vRipple } from '../motion-ripple/directive.ts'

const props = withDefaults(
  defineProps<{
    interactive?: boolean
    padding?: 'none' | 'sm' | 'md' | 'lg'
    level?: 1 | 2
    tone?: 'surface' | 'low'
  }>(),
  {
    interactive: false,
    padding: 'md',
    level: 1,
    tone: 'surface',
  },
)

onMounted(() => {
  void ensureMdElevation()
})
</script>

<template>
  <section
    v-ripple="props.interactive"
    class="dk-elevated-card"
    :class="[
      `dk-elevated-card--pad-${props.padding}`,
      `dk-elevated-card--tone-${props.tone}`,
      `dk-elevated-card--lvl-${props.level}`,
      { 'dk-elevated-card--interactive': props.interactive },
    ]"
  >
    <md-elevation aria-hidden="true" />
    <slot />
  </section>
</template>

<style scoped>
.dk-elevated-card {
  position: relative;
  border-radius: var(--dk-radius-lg);
  background: var(--md-sys-color-surface-container-lowest);
  color: var(--md-sys-color-on-surface);
  box-shadow: var(--dk-shadow-card);
  border: none;
  --md-elevation-level: 1;
  transition:
    transform 220ms var(--dk-ease-out-smooth),
    box-shadow 220ms var(--dk-ease-out-smooth),
    background-color 180ms var(--dk-ease-out-smooth);
}

.dk-elevated-card--lvl-2 {
  --md-elevation-level: 2;
}

.dk-elevated-card--tone-low {
  background: var(--md-sys-color-surface-container-low);
}

.dk-elevated-card--pad-none {
  padding: 0;
}

.dk-elevated-card--pad-sm {
  padding: 12px 14px;
}

.dk-elevated-card--pad-md {
  padding: 18px 20px;
}

.dk-elevated-card--pad-lg {
  padding: 22px 24px;
}

.dk-elevated-card--interactive {
  cursor: pointer;
}

.dk-elevated-card--interactive:hover {
  --md-elevation-level: 2;
  transform: translateY(-1.5px);
  box-shadow: var(--dk-shadow-card-hover);
}

.dk-elevated-card--interactive:active {
  transform: translateY(0);
}
</style>
