<script setup lang="ts">
import type { components } from '~/sdk'
import { useConsoleI18n } from '~/platform/i18n'
import { DkBadge, DkButton, DkField, DkMediaThumb, DkStack, DkText, DkTonalRow } from '~/ui'
import { onBeforeUnmount, ref, watch } from 'vue'
import { useApiClient } from '../composables/useApiClient.ts'

export type PickedAdminWork = components['schemas']['SearchHit']

const props = withDefaults(
  defineProps<{
    modelValue?: string
    kind?: string
    label?: string
    placeholder?: string
    disabled?: boolean
  }>(),
  {
    modelValue: '',
    kind: undefined,
    label: undefined,
    placeholder: undefined,
    disabled: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [workId: string]
  select: [work: PickedAdminWork | null]
}>()

const { t } = useConsoleI18n()
const client = useApiClient()

const query = ref('')
const searching = ref(false)
const results = ref<PickedAdminWork[]>([])
const picked = ref<PickedAdminWork | null>(null)
let debounceTimer: ReturnType<typeof setTimeout> | null = null
let activeAbort: AbortController | null = null

watch(
  () => props.modelValue,
  val => {
    if (!val) picked.value = null
  },
)

watch(query, raw => {
  if (debounceTimer) clearTimeout(debounceTimer)
  const trimmed = raw.trim()
  if (!trimmed) {
    results.value = []
    searching.value = false
    return
  }
  debounceTimer = setTimeout(() => {
    void runSearch(trimmed)
  }, 240)
})

async function runSearch(q: string) {
  activeAbort?.abort()
  const ac = new AbortController()
  activeAbort = ac
  searching.value = true
  try {
    const res = await client.requestData<components['schemas']['SearchResponse']>('/api/v1/search', {
      query: { q, type: props.kind || undefined, page: 1, pageSize: 8 },
      signal: ac.signal,
    })
    if (!ac.signal.aborted) {
      results.value = Array.isArray(res?.hits) ? [...res.hits] : []
    }
  } catch {
    if (!ac.signal.aborted) results.value = []
  } finally {
    if (activeAbort === ac) {
      searching.value = false
    }
  }
}

function choose(hit: PickedAdminWork) {
  picked.value = hit
  query.value = ''
  results.value = []
  emit('update:modelValue', hit.id)
  emit('select', hit)
}

function clearSelection() {
  picked.value = null
  query.value = ''
  results.value = []
  emit('update:modelValue', '')
  emit('select', null)
}

onBeforeUnmount(() => {
  if (debounceTimer) clearTimeout(debounceTimer)
  activeAbort?.abort()
})
</script>

<template>
  <DkStack gap="xs">
    <DkTonalRow v-if="picked" class="dk-work-picker__selected">
      <DkStack direction="row" align="center" gap="sm">
        <DkMediaThumb v-if="picked.coverUrl" :src="picked.coverUrl" :alt="picked.title" :width="52" :height="36" rounded="sm" />
        <DkStack gap="xs">
          <DkStack direction="row" align="center" gap="xs" wrap>
            <DkBadge size="sm" tone="info">{{ picked.kind }}</DkBadge>
            <DkText variant="body-strong">{{ picked.title }}</DkText>
          </DkStack>
          <DkText as="code" variant="mono" tone="muted">{{ picked.id }}</DkText>
        </DkStack>
      </DkStack>
      <DkButton v-if="!disabled" size="sm" variant="text" icon="x" @click="clearSelection">
        {{ t('data.workPickerClear') }}
      </DkButton>
    </DkTonalRow>

    <DkTonalRow v-else-if="modelValue && !query.trim()" class="dk-work-picker__selected">
      <DkStack direction="row" align="center" gap="xs" wrap>
        <DkBadge v-if="kind" size="sm" tone="neutral">{{ kind }}</DkBadge>
        <DkText as="code" variant="mono">{{ modelValue }}</DkText>
      </DkStack>
      <DkButton v-if="!disabled" size="sm" variant="text" icon="x" @click="clearSelection">
        {{ t('data.workPickerClear') }}
      </DkButton>
    </DkTonalRow>

    <DkField
      v-if="!picked"
      v-model="query"
      type="search"
      appearance="search"
      :label="label"
      :disabled="disabled"
      :placeholder="placeholder ?? t('data.workPickerPlaceholder')"
    />

    <DkText v-if="searching" variant="caption" tone="muted">
      {{ t('data.workPickerSearching') }}
    </DkText>

    <DkText v-else-if="!picked && query.trim() && results.length === 0" variant="caption" tone="muted">
      {{ t('data.workPickerEmpty') }}
    </DkText>

    <DkStack v-else-if="!picked && results.length > 0" gap="xs" class="dk-work-picker__results">
      <DkTonalRow
        v-for="hit in results"
        :key="`${hit.kind}:${hit.id}`"
        interactive
        @click="choose(hit)"
      >
        <DkStack direction="row" align="center" gap="sm">
          <DkMediaThumb v-if="hit.coverUrl" :src="hit.coverUrl" :alt="hit.title" :width="48" :height="34" rounded="sm" />
          <DkStack gap="xs">
            <DkText variant="body-strong">{{ hit.title }}</DkText>
            <DkStack direction="row" align="center" gap="xs" wrap>
              <DkBadge size="sm" tone="neutral">{{ hit.kind }}</DkBadge>
              <DkText as="code" variant="mono" tone="muted">{{ hit.id }}</DkText>
              <DkText v-if="hit.authorUid" variant="caption" tone="muted">UID {{ hit.authorUid }}</DkText>
            </DkStack>
          </DkStack>
        </DkStack>
      </DkTonalRow>
    </DkStack>
  </DkStack>
</template>

<style scoped>
.dk-work-picker__selected {
  justify-content: space-between;
}

.dk-work-picker__results {
  max-height: 240px;
  overflow-y: auto;
}
</style>
