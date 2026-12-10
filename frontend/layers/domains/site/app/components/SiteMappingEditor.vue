<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkField, DkIconButton, DkSelect, type DkSelectOption } from '@dokidoki/ui'
import type { MappingRow } from '../types/mapping.ts'

const props = defineProps<{
  modelValue: MappingRow[]
  label: string
  options?: readonly DkSelectOption[]
  readonly?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [rows: MappingRow[]] }>()
const { t } = useConsoleI18n()
let nextId = 0

function change(index: number, field: 'name' | 'value', value: string) {
  emit('update:modelValue', props.modelValue.map((row, i) => i === index ? { ...row, [field]: value } : row))
}
function add() {
  emit('update:modelValue', [...props.modelValue, { id: `new-${++nextId}`, name: '', value: '' }])
}
</script>

<template>
  <section class="dk-mapping" :aria-label="label">
    <header>
      <h3>{{ label }}</h3>
      <DkIconButton v-if="!readonly" icon="plus" :label="t('site.topology.addMapping', { group: label })" @click="add" />
    </header>
    <div v-for="(row, i) in modelValue" :key="row.id" class="dk-mapping__row">
      <template v-if="readonly"><code>{{ row.name }}</code><span>{{ row.value }}</span></template>
      <template v-else>
        <DkField :model-value="row.name" :label="t('site.topology.mappingKey')" @update:model-value="v => change(i, 'name', v)" />
        <DkSelect v-if="options" :model-value="row.value" :options="options" :label="t('site.topology.fieldTargetStore')" @update:model-value="v => change(i, 'value', v)" />
        <DkField v-else :model-value="row.value" :label="t('site.topology.mappingValue')" @update:model-value="v => change(i, 'value', v)" />
        <DkIconButton icon="trash" :label="t('site.common.delete')" @click="emit('update:modelValue', modelValue.filter((_, j) => j !== i))" />
      </template>
    </div>
    <p v-if="!modelValue.length">{{ t('site.topology.noOverrides') }}</p>
  </section>
</template>

<style scoped>
.dk-mapping { display: grid; align-content: start; gap: 8px; min-inline-size: 0; padding: 12px; border-radius: var(--dk-radius-md); background: var(--md-sys-color-surface-container-low); }
.dk-mapping header, .dk-mapping__row { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.dk-mapping header { justify-content: space-between; }
.dk-mapping h3, .dk-mapping p { margin: 0; font-size: .8125rem; }
.dk-mapping p { color: var(--md-sys-color-on-surface-variant); }
.dk-mapping__row > :not(button) { flex: 1 1 8rem; min-inline-size: 0; overflow-wrap: anywhere; }
</style>
