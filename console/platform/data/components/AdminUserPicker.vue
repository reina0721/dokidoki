<script setup lang="ts">
import type { components } from '~/sdk'
import { useConsoleI18n } from '~/platform/i18n'
import { DkAvatar, DkBadge, DkButton, DkField, DkStack, DkText, DkTonalRow } from '~/ui'
import { onBeforeUnmount, ref, watch } from 'vue'
import { useApiClient } from '../composables/useApiClient.ts'

export type PickedAdminUser = components['schemas']['ProfilesProfileData']

const props = withDefaults(
  defineProps<{
    modelValue?: number | null
    label?: string
    placeholder?: string
    disabled?: boolean
    selectedUser?: PickedAdminUser | null
  }>(),
  {
    modelValue: null,
    label: undefined,
    placeholder: undefined,
    disabled: false,
    selectedUser: null,
  },
)

const emit = defineEmits<{
  'update:modelValue': [uid: number | null]
  select: [user: PickedAdminUser | null]
}>()

const { t } = useConsoleI18n()
const client = useApiClient()

const query = ref('')
const searching = ref(false)
const results = ref<PickedAdminUser[]>([])
const picked = ref<PickedAdminUser | null>(props.selectedUser ?? null)
let debounceTimer: ReturnType<typeof setTimeout> | null = null
let activeAbort: AbortController | null = null

watch(
  () => props.selectedUser,
  val => {
    if (val !== undefined) picked.value = val
  },
)

watch(
  () => props.modelValue,
  uid => {
    if (!uid) {
      picked.value = null
      return
    }
    if (picked.value && picked.value.uid === uid) return
    void hydrateByUid(uid)
  },
  { immediate: true },
)

async function hydrateByUid(uid: number) {
  try {
    const page = await client.requestList<PickedAdminUser>('/api/v1/admin/users', {
      query: { q: String(uid), page: 1, pageSize: 5 },
    })
    const exact = page.items.find(u => u.uid === uid)
    if (exact) {
      picked.value = exact
      emit('select', exact)
    }
  } catch {
    // Keep UID value without blocking manual entry
  }
}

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
  }, 220)
})

async function runSearch(q: string) {
  activeAbort?.abort()
  const ac = new AbortController()
  activeAbort = ac
  searching.value = true
  try {
    const page = await client.requestList<PickedAdminUser>('/api/v1/admin/users', {
      query: { q, page: 1, pageSize: 8 },
      signal: ac.signal,
    })
    if (!ac.signal.aborted) {
      results.value = [...page.items]
    }
  } catch {
    if (!ac.signal.aborted) results.value = []
  } finally {
    if (activeAbort === ac) {
      searching.value = false
    }
  }
}

function choose(user: PickedAdminUser) {
  picked.value = user
  query.value = ''
  results.value = []
  emit('update:modelValue', user.uid)
  emit('select', user)
}

function clearSelection() {
  picked.value = null
  query.value = ''
  results.value = []
  emit('update:modelValue', null)
  emit('select', null)
}

onBeforeUnmount(() => {
  if (debounceTimer) clearTimeout(debounceTimer)
  activeAbort?.abort()
})
</script>

<template>
  <DkStack gap="xs" class="dk-user-picker">
    <DkTonalRow v-if="picked" class="dk-user-picker__selected">
      <DkStack direction="row" align="center" gap="sm">
        <DkAvatar :src="picked.avatar" :name="picked.nickname || picked.username" size="md" />
        <DkStack gap="xs" class="dk-user-picker__meta">
          <DkStack direction="row" align="center" gap="xs" wrap>
            <DkText variant="body-strong">{{ picked.nickname || picked.username }}</DkText>
            <DkText variant="caption" tone="muted">@{{ picked.username }}</DkText>
            <DkBadge size="sm" tone="neutral">UID {{ picked.uid }}</DkBadge>
          </DkStack>
          <DkText v-if="picked.email" variant="caption" tone="muted">{{ picked.email }}</DkText>
        </DkStack>
      </DkStack>
      <DkButton
        v-if="!disabled"
        size="sm"
        variant="text"
        icon="x"
        @click="clearSelection"
      >
        {{ t('data.userPickerClear') }}
      </DkButton>
    </DkTonalRow>

    <DkField
      v-else
      v-model="query"
      type="search"
      appearance="search"
      :label="label"
      :disabled="disabled"
      :placeholder="placeholder ?? t('data.userPickerPlaceholder')"
    />

    <DkText v-if="searching" variant="caption" tone="muted">
      {{ t('data.userPickerSearching') }}
    </DkText>

    <DkStack v-else-if="!picked && query.trim() && results.length === 0" gap="xs">
      <DkText variant="caption" tone="muted">{{ t('data.userPickerEmpty') }}</DkText>
    </DkStack>

    <DkStack v-else-if="!picked && results.length > 0" gap="xs" class="dk-user-picker__results">
      <DkTonalRow
        v-for="user in results"
        :key="user.accountId"
        interactive
        @click="choose(user)"
      >
        <DkStack direction="row" align="center" gap="sm">
          <DkAvatar :src="user.avatar" :name="user.nickname || user.username" size="sm" />
          <DkStack gap="xs">
            <DkStack direction="row" align="center" gap="xs" wrap>
              <DkText variant="body-strong">{{ user.nickname || user.username }}</DkText>
              <DkText variant="caption" tone="muted">@{{ user.username }}</DkText>
            </DkStack>
            <DkText v-if="user.email" variant="caption" tone="muted">{{ user.email }}</DkText>
          </DkStack>
        </DkStack>
        <DkBadge size="sm" tone="primary">UID {{ user.uid }}</DkBadge>
      </DkTonalRow>
    </DkStack>
  </DkStack>
</template>

<style scoped>
.dk-user-picker__selected {
  justify-content: space-between;
}

.dk-user-picker__meta {
  min-width: 0;
}

.dk-user-picker__results {
  max-height: 240px;
  overflow-y: auto;
}
</style>
