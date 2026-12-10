<script setup lang="ts">
import DkEmptyState from './DkEmptyState.vue'
import { useTableLabels } from './table-labels.ts'
const labels = useTableLabels()
defineEmits<{ retry: [] }>()
</script>
<template>
  <div role="alert">
    <DkEmptyState icon="alert-triangle" :title="labels.error" :description="labels.errorHint" :action-label="labels.retry" @action="$emit('retry')" />
  </div>
</template>
