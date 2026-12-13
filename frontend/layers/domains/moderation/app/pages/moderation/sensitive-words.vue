<script setup lang="ts">
import { reportApiErrorToast, useUrlTableState } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIcon,
  DkSection,
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { computed, reactive, ref } from 'vue'
import {
  parseSensitiveWordsImport,
  SENSITIVE_WORD_TIERS,
  type EffectiveSensitiveTier,
  type ModerationSensitiveWord,
  type ModerationSensitiveWordDryRun,
  type SensitiveWordTier,
} from '../../composables/moderationTypes.ts'
import {
  useCreateSensitiveWordMutation,
  useDeleteSensitiveWordMutation,
  useImportSensitiveWordsMutation,
  useSensitiveWordsQuery,
  useTestSensitiveWordsMutation,
  useUpdateSensitiveWordMutation,
} from '../../composables/useModerationApi.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const toast = useToast()

const { state: tableState, hasActiveFilters, reset: resetTable } = useUrlTableState({
  pageSize: 20,
  filters: {
    tier: '',
    category: '',
    enabled: '',
  },
})

const wordsQ = useSensitiveWordsQuery(() => ({
  tier: tableState.filters.tier as SensitiveWordTier | '',
  category: tableState.filters.category,
  q: tableState.q,
  enabled: tableState.filters.enabled as '' | 'true' | 'false',
  page: tableState.page,
  pageSize: tableState.pageSize,
}))

const createMut = useCreateSensitiveWordMutation()
const updateMut = useUpdateSensitiveWordMutation()
const deleteMut = useDeleteSensitiveWordMutation()
const importMut = useImportSensitiveWordsMutation()
const testMut = useTestSensitiveWordsMutation()

// Sandbox dry-run panel
const sandboxInput = ref('')
const sandboxResult = ref<ModerationSensitiveWordDryRun | null>(null)

async function runSandboxTest() {
  if (!sandboxInput.value.trim()) {
    toast.warning(t('moderation.sensitiveWords.sandboxEmptyWarn'))
    return
  }
  try {
    sandboxResult.value = await testMut.mutateAsync(sandboxInput.value)
  } catch (err) {
    reportApiErrorToast(err, t('moderation.sensitiveWords.sandboxFailed'))
  }
}

// Create / Edit rule dialog
const editorOpen = ref(false)
const editingWordId = ref<string | null>(null)
const editorForm = reactive({
  word: '',
  tier: 'mask',
  category: 'general',
  replacement: '***',
  enabled: true,
})

function openCreateDialog() {
  editingWordId.value = null
  editorForm.word = ''
  editorForm.tier = 'mask'
  editorForm.category = 'general'
  editorForm.replacement = '***'
  editorForm.enabled = true
  editorOpen.value = true
}

function openEditDialog(row: ModerationSensitiveWord) {
  editingWordId.value = row.wordId
  editorForm.word = row.word
  editorForm.tier = row.tier
  editorForm.category = row.category
  editorForm.replacement = row.replacement
  editorForm.enabled = row.enabled
  editorOpen.value = true
}

async function submitEditor() {
  if (!editorForm.word.trim()) {
    toast.warning(t('moderation.sensitiveWords.wordRequired'))
    return
  }
  try {
    if (editingWordId.value) {
      await updateMut.mutateAsync({
        wordId: editingWordId.value,
        payload: {
          word: editorForm.word.trim(),
          tier: editorForm.tier as SensitiveWordTier,
          category: editorForm.category.trim() || 'general',
          replacement: editorForm.replacement,
          enabled: editorForm.enabled,
        },
      })
      toast.success(t('moderation.sensitiveWords.updatedSuccess'))
    } else {
      await createMut.mutateAsync({
        word: editorForm.word.trim(),
        tier: editorForm.tier as SensitiveWordTier,
        category: editorForm.category.trim() || 'general',
        replacement: editorForm.replacement,
        enabled: editorForm.enabled,
      })
      toast.success(t('moderation.sensitiveWords.createdSuccess'))
    }
    editorOpen.value = false
  } catch (err) {
    reportApiErrorToast(err, t('moderation.sensitiveWords.saveFailed'))
  }
}

async function toggleEnabled(row: ModerationSensitiveWord, nextEnabled: boolean) {
  try {
    await updateMut.mutateAsync({
      wordId: row.wordId,
      payload: { enabled: nextEnabled },
    })
    toast.success(t('moderation.sensitiveWords.updatedSuccess'))
  } catch (err) {
    reportApiErrorToast(err, t('moderation.sensitiveWords.saveFailed'))
  }
}

// Delete confirm dialog
const deleteTarget = ref<ModerationSensitiveWord | null>(null)
const deleteOpen = ref(false)

function promptDelete(row: ModerationSensitiveWord) {
  deleteTarget.value = row
  deleteOpen.value = true
}

async function confirmDelete() {
  if (!deleteTarget.value) return
  try {
    await deleteMut.mutateAsync(deleteTarget.value.wordId)
    toast.success(t('moderation.sensitiveWords.deletedSuccess'))
    deleteOpen.value = false
    deleteTarget.value = null
  } catch (err) {
    reportApiErrorToast(err, t('moderation.sensitiveWords.deleteFailed'))
  }
}

// Bulk import dialog
const importOpen = ref(false)
const importRaw = ref('')
const importDefaultTier = ref('mask')
const importDefaultCategory = ref('general')

const importParseState = computed(() => {
  if (!importRaw.value.trim()) {
    return { items: [], error: '' }
  }
  try {
    return {
      items: parseSensitiveWordsImport(
        importRaw.value,
        importDefaultTier.value as SensitiveWordTier,
        importDefaultCategory.value,
      ),
      error: '',
    }
  } catch (err) {
    return {
      items: [],
      error: err instanceof Error ? err.message : String(err),
    }
  }
})

const parsedImportPreview = computed(() => importParseState.value.items)
const importParseError = computed(() => importParseState.value.error)

async function submitImport() {
  const items = parsedImportPreview.value
  if (items.length === 0) {
    toast.warning(t('moderation.sensitiveWords.importEmptyWarn'))
    return
  }
  try {
    const res = await importMut.mutateAsync({ items })
    toast.success(
      t('moderation.sensitiveWords.importSuccess', {
        created: res.created,
        updated: res.updated,
      }),
    )
    importRaw.value = ''
    importOpen.value = false
  } catch (err) {
    reportApiErrorToast(err, t('moderation.sensitiveWords.importFailed'))
  }
}

const tierFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('moderation.sensitiveWords.allTiers') },
  ...SENSITIVE_WORD_TIERS.map(tier => ({
    value: tier,
    label: t(`moderation.tier.${tier}`),
  })),
])

const tierOptions = computed<DkSelectOption[]>(() =>
  SENSITIVE_WORD_TIERS.map(tier => ({
    value: tier,
    label: t(`moderation.tier.${tier}`),
  })),
)

const enabledFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('moderation.sensitiveWords.allEnabled') },
  { value: 'true', label: t('moderation.sensitiveWords.enabledOnly') },
  { value: 'false', label: t('moderation.sensitiveWords.disabledOnly') },
])

const columns = computed<DkTableColumn<ModerationSensitiveWord>[]>(() => [
  { key: 'word', label: t('moderation.sensitiveWords.colWord'), minWidth: '160px' },
  { key: 'tier', label: t('moderation.sensitiveWords.colTier'), width: '150px' },
  { key: 'category', label: t('moderation.sensitiveWords.colCategory'), width: '130px' },
  { key: 'replacement', label: t('moderation.sensitiveWords.colReplacement'), width: '120px' },
  { key: 'enabled', label: t('moderation.sensitiveWords.colEnabled'), width: '100px' },
  { key: 'updatedAt', label: t('moderation.sensitiveWords.colUpdatedAt'), width: '160px' },
  { key: 'actions', label: t('moderation.common.actions'), width: '150px', align: 'right' },
])

function tierTone(tier: EffectiveSensitiveTier): 'success' | 'danger' | 'warning' | 'info' | 'neutral' {
  switch (tier) {
    case 'allow':
      return 'success'
    case 'reject':
      return 'danger'
    case 'mask':
      return 'warning'
    case 'post_then_review':
      return 'info'
    default:
      return 'neutral'
  }
}
</script>

<template>
  <DkWorkPage class="dk-sw-page" :title="t('moderation.sensitiveWords.title')" :description="t('moderation.sensitiveWords.subtitle')">
    <template #actions>
      <DkStack direction="row" gap="sm" align="center">
        <DkButton variant="tonal" size="sm" icon="upload" @click="importOpen = true">
          {{ t('moderation.sensitiveWords.bulkImport') }}
        </DkButton>
        <DkButton variant="filled" size="sm" icon="plus" @click="openCreateDialog">
          {{ t('moderation.sensitiveWords.addRule') }}
        </DkButton>
      </DkStack>
    </template>

    <!-- Live Hit-Testing Sandbox -->
    <DkSection :busy="testMut.isPending.value">
      <template #header>
        <DkStack direction="row" gap="sm" align="center">
          <DkIcon name="terminal" :size="16" />
          <DkText as="h2" variant="section-title">{{ t('moderation.sensitiveWords.sandboxTitle') }}</DkText>
        </DkStack>
      </template>
      <template #actions>
        <DkButton
          variant="filled"
          size="sm"
          icon="play"
          :loading="testMut.isPending.value"
          @click="runSandboxTest"
        >
          {{ t('moderation.sensitiveWords.sandboxRun') }}
        </DkButton>
      </template>

      <DkGrid :cols="2" gap="md">
        <DkField
          v-model="sandboxInput"
          type="textarea"
          :rows="3"
          :label="t('moderation.sensitiveWords.sandboxInputLabel')"
          :placeholder="t('moderation.sensitiveWords.sandboxInputPlaceholder')"
        />

        <div class="dk-sw-sandbox-output">
          <template v-if="sandboxResult">
            <DkStack direction="row" gap="sm" align="center" wrap>
              <DkText variant="label" tone="muted">{{ t('moderation.sensitiveWords.effectiveTier') }}</DkText>
              <DkBadge :tone="tierTone(sandboxResult.effectiveTier)">
                {{ t(`moderation.tier.${sandboxResult.effectiveTier}`) }}
              </DkBadge>
            </DkStack>
            <DkStack direction="row" gap="sm" align="center" wrap>
              <DkText variant="label" tone="muted">{{ t('moderation.sensitiveWords.normalized') }}</DkText>
              <code class="dk-sw-code">{{ sandboxResult.normalized || '—' }}</code>
            </DkStack>
            <DkStack direction="row" gap="sm" align="center" wrap>
              <DkText variant="label" tone="muted">{{ t('moderation.sensitiveWords.sanitizedPreview') }}</DkText>
              <DkText variant="body" class="dk-sw-sanitized">{{ sandboxResult.sanitized }}</DkText>
            </DkStack>
            <DkStack direction="row" gap="xs" wrap>
              <DkBadge
                v-for="w in sandboxResult.matchedWords"
                :key="w"
                tone="danger"
                size="sm"
              >
                {{ w }}
              </DkBadge>
              <DkBadge
                v-for="cat in sandboxResult.categories"
                :key="cat"
                tone="info"
                size="sm"
              >
                #{{ te(null, cat) }}
              </DkBadge>
            </DkStack>
          </template>
          <DkText v-else as="p" variant="caption" tone="muted">
            {{ t('moderation.sensitiveWords.sandboxHint') }}
          </DkText>
        </div>
      </DkGrid>
    </DkSection>

    <!-- Filter Bar & Sensitive Words Table -->
    <DkDataTable
      :rows="[...(wordsQ.data.value?.items ?? [])]"
      :columns="columns"
      row-key="wordId"
      :failed="wordsQ.isError.value"
      @retry="wordsQ.refetch()"
      :loading="wordsQ.isFetching.value"
      :stale="wordsQ.isPlaceholderData.value"
      :page-meta="wordsQ.data.value ? {
        page: wordsQ.data.value.page,
        pageSize: wordsQ.data.value.pageSize,
        total: wordsQ.data.value.total,
        hasMore: wordsQ.data.value.hasMore,
      } : null"
      :page="tableState.page"
      :page-size="tableState.pageSize"
      :empty-title="t('moderation.sensitiveWords.emptyTitle')"
      :empty-description="t('moderation.sensitiveWords.emptyDesc')"
      @update:page="p => { tableState.page = p }"
      @update:page-size="s => { tableState.pageSize = s; tableState.page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="tableState.q"
          :search-placeholder="t('moderation.sensitiveWords.searchPlaceholder')"
          :show-reset="hasActiveFilters"
          :loading="wordsQ.isFetching.value"
          :reset-label="t('moderation.common.reset')"
          :refresh-label="t('moderation.common.refresh')"
          @reset="resetTable"
          @refresh="wordsQ.refetch()"
        >
          <DkSelect
            v-model="tableState.filters.tier"
            :options="tierFilterOptions"
            @update:model-value="tableState.page = 1"
          />
          <DkSelect
            v-model="tableState.filters.enabled"
            :options="enabledFilterOptions"
            @update:model-value="tableState.page = 1"
          />
          <div class="dk-sw-cat-input">
            <DkField
              v-model="tableState.filters.category"
              :placeholder="t('moderation.sensitiveWords.categoryPlaceholder')"
              @enter="tableState.page = 1"
            />
          </div>
        </DkFilterBar>
      </template>
      <template #cell-word="{ row }">
        <DkText variant="body-strong">{{ row.word }}</DkText>
      </template>
      <template #cell-tier="{ row }">
        <DkBadge :tone="tierTone(row.tier)" size="sm">
          {{ t(`moderation.tier.${row.tier}`) }}
        </DkBadge>
      </template>
      <template #cell-category="{ row }">
        <DkBadge tone="neutral" size="sm">{{ te(null, row.category || 'general') }}</DkBadge>
      </template>
      <template #cell-enabled="{ row }">
        <div @click.stop>
          <DkSwitch
            :aria-label="t('moderation.sensitiveWords.colEnabled') + ' · ' + row.word"
            :model-value="row.enabled"
            @update:model-value="val => toggleEnabled(row, val)"
          />
        </div>
      </template>
      <template #cell-updatedAt="{ row }">
        <span class="dk-tabular">{{ formatDateTime(row.updatedAt) }}</span>
      </template>
      <template #cell-actions="{ row }">
        <DkStack direction="row" gap="xs" align="center" justify="end">
          <DkButton variant="text" size="sm" icon="sliders" @click.stop="openEditDialog(row)">
            {{ t('moderation.common.edit') }}
          </DkButton>
          <DkButton variant="text" size="sm" icon="trash" @click.stop="promptDelete(row)">
            {{ t('moderation.common.delete') }}
          </DkButton>
        </DkStack>
      </template>
    </DkDataTable>

    <!-- Create / Edit Rule Dialog -->
    <DkDialog
      v-model:open="editorOpen"
      :title="
        editingWordId
          ? t('moderation.sensitiveWords.editDialogTitle')
          : t('moderation.sensitiveWords.createDialogTitle')
      "
      size="sm"
    >
      <DkStack gap="md">
        <DkField
          v-model="editorForm.word"
          :label="t('moderation.sensitiveWords.colWord')"
          required
        />
        <DkSelect
          v-model="editorForm.tier"
          :label="t('moderation.sensitiveWords.colTier')"
          :options="tierOptions"
        />
        <DkField
          v-model="editorForm.category"
          :label="t('moderation.sensitiveWords.colCategory')"
          placeholder="general"
        />
        <DkField
          v-model="editorForm.replacement"
          :label="t('moderation.sensitiveWords.colReplacement')"
          placeholder="***"
        />
        <DkSwitch
          v-model="editorForm.enabled"
          :label="t('moderation.sensitiveWords.colEnabled')"
        />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="editorOpen = false">{{ t('moderation.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          :loading="createMut.isPending.value || updateMut.isPending.value"
          @click="submitEditor"
        >
          {{ t('moderation.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Bulk Import Dialog -->
    <DkDialog
      v-model:open="importOpen"
      :title="t('moderation.sensitiveWords.importDialogTitle')"
      :description="t('moderation.sensitiveWords.importDialogDesc')"
      size="md"
    >
      <DkStack gap="md">
        <DkGrid :cols="2" gap="sm">
          <DkSelect
            v-model="importDefaultTier"
            :label="t('moderation.sensitiveWords.defaultTier')"
            :options="tierOptions"
          />
          <DkField
            v-model="importDefaultCategory"
            :label="t('moderation.sensitiveWords.defaultCategory')"
            placeholder="general"
          />
        </DkGrid>
        <DkField
          v-model="importRaw"
          type="textarea"
          :rows="7"
          :label="t('moderation.sensitiveWords.importInputLabel')"
          :placeholder="t('moderation.sensitiveWords.importInputPlaceholder')"
          :error="importParseError || undefined"
          :supporting-text="t('moderation.sensitiveWords.importParsedCount', { count: parsedImportPreview.length })"
        />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="importOpen = false">{{ t('moderation.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          :disabled="parsedImportPreview.length === 0 || Boolean(importParseError)"
          :loading="importMut.isPending.value"
          @click="submitImport"
        >
          {{ t('moderation.sensitiveWords.importSubmit', { count: parsedImportPreview.length }) }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Delete Confirmation Dialog -->
    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('moderation.sensitiveWords.deleteConfirmTitle')"
      :impact-summary="
        deleteTarget
          ? t('moderation.sensitiveWords.deleteConfirmImpact', { word: deleteTarget.word })
          : undefined
      "
      :require-reason="false"
      :confirm-label="t('moderation.common.delete')"
      :cancel-label="t('moderation.common.cancel')"
      :loading="deleteMut.isPending.value"
      @confirm="confirmDelete"
    />
  </DkWorkPage>
</template>

<style scoped>
.dk-sw-sandbox-output {
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 8px;
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-sw-code {
  padding: 2px 7px;
  border-radius: var(--dk-radius-sm);
  background: var(--md-sys-color-surface-container-lowest);
  font-family: var(--dk-font-mono);
  font-size: var(--dk-text-xs);
}

.dk-sw-sanitized {
  word-break: break-word;
}

.dk-sw-cat-input {
  width: 150px;
}
</style>
