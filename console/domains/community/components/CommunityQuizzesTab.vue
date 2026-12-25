<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIconButton,
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, toRef } from 'vue'
import type { DiscoveryPartition, GrowthAdminQuizQuestionData, GrowthQuizDifficulty } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.growth.manage'] }))

const partitionsQ = useQuery({
  queryKey: ['community', 'discovery', 'partitions'],
  queryFn: ({ signal }) => api.listPartitions(true, signal),
})

const flatPartitions = computed<DiscoveryPartition[]>(() => {
  const roots = partitionsQ.data.value ?? []
  const out: DiscoveryPartition[] = []
  for (const p of roots) {
    out.push(p)
    if (p.children?.length) out.push(...p.children)
  }
  return out
})

const categoryOptions = computed<DkSelectOption[]>(() => {
  const base: DkSelectOption[] = [
    { value: 'formal_member', label: t('community.quizzes.catFormalMember') },
  ]
  const seen = new Set<string>(['formal_member'])
  for (const p of flatPartitions.value) {
    if (seen.has(p.slug)) continue
    seen.add(p.slug)
    base.push({
      value: p.slug,
      label: `${p.titles['zh-Hans'] || p.titles.en || p.slug} (${p.slug})`,
    })
  }
  if (form.category && !seen.has(form.category)) {
    base.push({ value: form.category, label: form.category })
  }
  return base
})

const categoryFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.common.all') },
  ...categoryOptions.value,
])

function categoryLabel(cat: string): string {
  const found = categoryOptions.value.find(o => o.value === cat)
  return found ? found.label : te(null, cat)
}

const { state: tableState } = useUrlTableState({
  pageSize: 20,
  filters: {
    category: '',
    active: '',
  },
})
const page = toRef(tableState, 'page')
const pageSize = toRef(tableState, 'pageSize')
const filterCategory = toRef(tableState.filters, 'category')
const filterActive = toRef(tableState.filters, 'active')

const questionsQ = useQuery({
  queryKey: ['community', 'growth', 'quizzes', filterCategory, filterActive, page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listQuizQuestions(
      {
        category: filterCategory.value.trim() || undefined,
        active: filterActive.value === '' ? undefined : filterActive.value === 'true',
        page: page.value,
        pageSize: pageSize.value,
      },
      signal,
    ),
})

const activeFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.common.all') },
  { value: 'true', label: t('community.common.enabled') },
  { value: 'false', label: t('community.common.disabled') },
])

const difficultyOptions = computed<DkSelectOption[]>(() => [
  { value: 'easy', label: t('community.quizzes.diffEasy') },
  { value: 'medium', label: t('community.quizzes.diffMedium') },
  { value: 'hard', label: t('community.quizzes.diffHard') },
])

const columns = computed<DkTableColumn<GrowthAdminQuizQuestionData>[]>(() => [
  { key: 'category', label: t('community.common.category'), width: '160px' },
  { key: 'prompt', label: t('community.quizzes.colPrompt'), minWidth: '250px' },
  { key: 'difficulty', label: t('community.quizzes.colDifficulty'), width: '100px' },
  { key: 'active', label: t('community.common.status'), width: '100px' },
  { key: 'updatedAt', label: t('community.common.updatedAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '140px', align: 'right' },
])

const dialogOpen = ref(false)
const editingId = ref<string | null>(null)
const saving = ref(false)
const form = reactive({
  category: 'formal_member',
  prompt: '',
  optionsLines: '',
  correctIndex: '0',
  difficulty: 'easy' as GrowthQuizDifficulty,
  active: true,
})

function openCreate() {
  editingId.value = null
  form.category = filterCategory.value || 'formal_member'
  form.prompt = ''
  form.optionsLines = ''
  form.correctIndex = '0'
  form.difficulty = 'easy'
  form.active = true
  dialogOpen.value = true
}

function openEdit(item: GrowthAdminQuizQuestionData) {
  editingId.value = item.questionId
  form.category = item.category
  form.prompt = item.prompt
  form.optionsLines = item.options.join('\n')
  form.correctIndex = String(item.correctIndex)
  form.difficulty = item.difficulty
  form.active = item.active
  dialogOpen.value = true
}

async function saveQuestion() {
  const options = form.optionsLines
    .split('\n')
    .map(s => s.trim())
    .filter(Boolean)
  const correctIndex = Number.parseInt(form.correctIndex, 10)
  if (options.length < 2 || options.length > 6 || !Number.isSafeInteger(correctIndex) || correctIndex < 0 || correctIndex >= options.length) {
    toast.warning(t('community.quizzes.invalidOptions'))
    return
  }
  if (!form.category.trim() || !form.prompt.trim()) return

  saving.value = true
  try {
    const body = {
      category: form.category.trim(),
      prompt: form.prompt.trim(),
      options,
      correctIndex,
      difficulty: form.difficulty,
      active: form.active,
    }
    if (editingId.value) {
      await api.updateQuizQuestion(editingId.value, body)
      toast.success(t('community.quizzes.updateSuccess'))
    } else {
      await api.createQuizQuestion(body)
      toast.success(t('community.quizzes.createSuccess'))
    }
    dialogOpen.value = false
    await questionsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.quizzes.saveFailed'))
  } finally {
    saving.value = false
  }
}

const deleteOpen = ref(false)
const deleteTarget = ref<GrowthAdminQuizQuestionData | null>(null)
const deleting = ref(false)

async function confirmDelete() {
  if (!deleteTarget.value) return
  deleting.value = true
  try {
    await api.deleteQuizQuestion(deleteTarget.value.questionId)
    toast.success(t('community.quizzes.deleteSuccess'))
    deleteOpen.value = false
    deleteTarget.value = null
    await questionsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.quizzes.deleteFailed'))
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <DkStack gap="md">
    <DkDataTable
      :rows="questionsQ.data.value?.items ?? []"
      :columns="columns"
      row-key="questionId"
      :failed="questionsQ.isError.value"
      :loading="questionsQ.isFetching.value"
      :stale="questionsQ.isPlaceholderData.value"
      :page="page"
      :page-size="pageSize"
      :page-meta="
        questionsQ.data.value
          ? {
            page: questionsQ.data.value.page,
            pageSize: questionsQ.data.value.pageSize,
            total: questionsQ.data.value.total,
            hasMore: questionsQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('community.quizzes.emptyTitle')"
      :row-action-label="t('community.common.edit')"
      @retry="questionsQ.refetch()"
      @row-click="openEdit"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          :show-search="false"
          :show-reset="Boolean(filterCategory || filterActive)"
          :loading="questionsQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="() => { filterCategory = ''; filterActive = ''; page = 1 }"
          @refresh="questionsQ.refetch()"
        >
          <DkSelect
            v-model="filterCategory"
            :label="t('community.common.category')"
            :options="categoryFilterOptions"
            @update:model-value="page = 1"
          />
          <DkSelect
            v-model="filterActive"
            :label="t('community.common.status')"
            :options="activeFilterOptions"
            @update:model-value="page = 1"
          />
          <template #actions>
            <DkButton v-if="canManage" variant="filled" size="sm" icon="plus" @click="openCreate">
              {{ t('community.quizzes.createBtn') }}
            </DkButton>
          </template>
        </DkFilterBar>
      </template>

      <template #cell-category="{ row }">
        <DkBadge tone="info" size="sm">{{ categoryLabel(row.category) }}</DkBadge>
      </template>

      <template #cell-prompt="{ row }">
        <DkText variant="body" truncate>{{ row.prompt }}</DkText>
      </template>

      <template #cell-difficulty="{ row }">
        <DkBadge :tone="row.difficulty === 'hard' ? 'danger' : row.difficulty === 'medium' ? 'warning' : 'success'" size="sm">
          {{ te(null, row.difficulty) }}
        </DkBadge>
      </template>

      <template #cell-active="{ row }">
        <DkBadge :tone="row.active ? 'success' : 'neutral'" size="sm">
          {{ row.active ? t('community.common.enabled') : t('community.common.disabled') }}
        </DkBadge>
      </template>

      <template #cell-updatedAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
      </template>

      <template #cell-actions="{ row }">
        <DkStack v-if="canManage" direction="row" gap="xs" align="center" justify="end" @click.stop>
          <DkButton variant="tonal" size="sm" icon="sliders" @click="openEdit(row)">
            {{ t('community.common.edit') }}
          </DkButton>
          <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deleteTarget = row; deleteOpen = true }" />
        </DkStack>
      </template>
    </DkDataTable>

    <DkDialog
      v-model:open="dialogOpen"
      :title="editingId ? t('community.quizzes.editTitle') : t('community.quizzes.createBtn')"
      size="lg"
    >
      <DkStack gap="md">
        <DkGrid min-item-width="160px" gap="md">
          <DkSelect v-model="form.category" :label="t('community.common.category')" :options="categoryOptions" />
          <DkSelect v-model="form.difficulty" :label="t('community.quizzes.colDifficulty')" :options="difficultyOptions" />
          <DkField v-model="form.correctIndex" type="number" :label="t('community.quizzes.correctIndexLabel')" />
        </DkGrid>
        <DkField v-model="form.prompt" type="textarea" :rows="2" :label="t('community.quizzes.colPrompt')" :required="true" :maxlength="500" />
        <DkField
          v-model="form.optionsLines"
          type="textarea"
          :rows="4"
          :label="t('community.quizzes.optionsLabel')"
          :supporting-text="t('community.quizzes.optionsHint')"
          :required="true"
        />
        <DkSwitch v-model="form.active" :label="t('community.common.enabled')" />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="dialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="saving" @click="saveQuestion">
          {{ t('community.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('community.quizzes.deleteTitle')"
      :impact-summary="deleteTarget ? t('community.quizzes.deleteImpact', { id: deleteTarget.questionId }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="deleting"
      @confirm="confirmDelete"
    />
  </DkStack>
</template>
