<script setup lang="ts">
import { computed, onMounted, useAttrs, useId } from 'vue'
import { ensureMdElevation } from '../material-adapter/registry.ts'
import { vRipple } from '../motion-ripple/directive.ts'
import { isNestedAction } from '../motion-ripple/press.ts'

defineOptions({ inheritAttrs: false })
const props = withDefaults(
  defineProps<{
    href?: string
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

const emit = defineEmits<{ click: [event: MouseEvent] }>()
const attrs = useAttrs()
const contentId = useId()
const actionable = computed(() => Boolean(props.href || props.interactive))

function actionAttrs() {
  return Object.fromEntries(Object.entries(attrs).filter(([key]) => key !== 'class' && key !== 'style'))
}

function onShellClick(event: MouseEvent) {
  if (!actionable.value && !isNestedAction(event, event.currentTarget as HTMLElement)) emit('click', event)
}

onMounted(() => {
  void ensureMdElevation()
})
</script>

<template>
  <section
    v-bind="actionable ? { class: attrs.class, style: attrs.style } : attrs"
    class="dk-elevated-card"
    :class="[
      `dk-elevated-card--pad-${props.padding}`,
      `dk-elevated-card--tone-${props.tone}`,
      `dk-elevated-card--lvl-${props.level}`,
      { 'dk-elevated-card--interactive': actionable },
    ]"
    @click="onShellClick"
  >
    <md-elevation aria-hidden="true" />
    <template v-if="actionable">
      <component
        :is="href ? 'a' : 'button'"
        v-bind="actionAttrs()"
        v-ripple
        class="dk-elevated-card__action dk-action-surface"
        :href="href"
        :type="href ? undefined : 'button'"
        :aria-labelledby="attrs['aria-labelledby'] ?? (attrs['aria-label'] ? undefined : contentId)"
        @click="emit('click', $event)"
      />
      <div :id="contentId" class="dk-elevated-card__content"><slot /></div>
    </template>
    <slot v-else />
  </section>
</template>

<style scoped>
.dk-elevated-card {
  position: relative;
  min-inline-size: 0;
  border-radius: var(--dk-radius-lg);
  background: var(--dk-surface-card);
  color: var(--md-sys-color-on-surface);
  text-decoration: none;
  text-align: inherit;
  font: inherit;
  border: none;
  box-shadow: var(--dk-shadow-card);
  --md-elevation-shadow-color: color-mix(in srgb, var(--md-sys-color-on-surface) 22%, transparent);
  --md-elevation-level: var(--dk-card-elevation, 1);
}

.dk-elevated-card--lvl-2 {
  --md-elevation-level: var(--dk-card-hover-elevation, 2);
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
  isolation: isolate;
  transition: translate 150ms var(--dk-ease-out-smooth), scale 100ms var(--dk-ease-out-max);
}
.dk-elevated-card__action {
  position: absolute;
  inset: 0;
  z-index: -1;
  width: 100%;
  height: 100%;
  padding: 0;
  border: none;
  border-radius: inherit;
  background: transparent;
  color: inherit;
  cursor: pointer;
}
.dk-elevated-card__content {
  display: contents;
  pointer-events: none;
}
.dk-elevated-card__content :deep(:is(a[href], :enabled, :disabled, label, summary, [tabindex], [contenteditable="true"], [role="button"], [role="link"], audio[controls], video[controls], .dk-action-surface, .dk-btn, .dk-icon-btn)) {
  pointer-events: auto;
}
.dk-elevated-card:has(> .dk-elevated-card__action:focus-visible) {
  --md-elevation-level: var(--dk-card-hover-elevation, 2);
}
@media (hover: hover) {
  .dk-elevated-card:has(> .dk-elevated-card__action:hover:not([data-dk-pressed])) {
    translate: 0 var(--dk-action-hover-offset);
    --md-elevation-level: var(--dk-card-hover-elevation, 2);
  }
}
.dk-elevated-card:has(> .dk-elevated-card__action[data-dk-pressed]) {
  translate: 0;
  scale: var(--dk-action-pressed-scale);
  --md-elevation-level: var(--dk-card-elevation, 1);
}
.dk-elevated-card__action[data-dk-pressed] { scale: none; }
</style>
