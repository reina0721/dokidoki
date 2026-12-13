<script setup lang="ts">
withDefaults(
  defineProps<{
    size?: 'sm' | 'md'
    html?: string
  }>(),
  {
    size: 'md',
    html: undefined,
  },
)
</script>

<template>
  <!-- eslint-disable-next-line vue/no-v-html -->
  <div v-if="html !== undefined" class="dk-prose" :class="`dk-prose--${size}`" v-html="html" />
  <div v-else class="dk-prose" :class="`dk-prose--${size}`">
    <slot />
  </div>
</template>

<style scoped>
.dk-prose {
  min-inline-size: 0;
  color: var(--md-sys-color-on-surface);
  line-height: var(--dk-leading-relaxed);
  overflow-wrap: break-word;
}

.dk-prose--sm {
  font-size: var(--dk-text-body);
}

.dk-prose--md {
  font-size: var(--dk-text-base);
}

.dk-prose :deep(:where(p, ul, ol, blockquote, pre)) {
  margin: 0 0 var(--dk-space-3, 12px);
}

.dk-prose :deep(:where(p, ul, ol, blockquote, pre):last-child) {
  margin-block-end: 0;
}

.dk-prose :deep(:where(h1, h2, h3, h4)) {
  margin: var(--dk-space-4, 16px) 0 var(--dk-space-2, 8px);
  font-weight: var(--dk-weight-semibold);
  line-height: var(--dk-leading-snug);
}

.dk-prose :deep(code) {
  padding: 1px 5px;
  border-radius: var(--dk-radius-xs);
  background: var(--dk-surface-inset);
  font-family: var(--dk-font-mono);
  font-size: var(--dk-text-xs);
}

.dk-prose :deep(pre) {
  padding: 10px 12px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-inset);
  overflow-x: auto;
}

.dk-prose :deep(pre code) {
  padding: 0;
  background: transparent;
}

.dk-prose :deep(blockquote) {
  padding: 6px 12px;
  border-radius: var(--dk-radius-sm);
  background: var(--dk-surface-subtle);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-prose :deep(a) {
  color: var(--md-sys-color-primary);
  text-decoration: underline;
  text-underline-offset: 2px;
}
</style>
