<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkElevatedCard,
  DkField,
  DkSelect,
  DkSwitch,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import type {
  CommunityAgeRating,
  DiscoveryKind,
  DiscoveryPartition,
  DiscoveryWeeklyPickIssue,
  DiscoveryWeeklyPickItemInput,
} from '../api/communityApi.ts'
import { parseCsvStrings, useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canWritePartitions = computed(() => can({ allOf: ['admin.partitions.write'] }))
const canCurate = computed(() => can({ allOf: ['admin.discovery.curate'] }))

// ---------------------------------------------------------------------------
// 1. Partitions CRUD (3 endpoints: POST/PATCH/DELETE /api/v1/admin/partitions)
// ---------------------------------------------------------------------------

const partitionsQ = useQuery({
  enabled: canWritePartitions,
  queryKey: ['community', 'discovery', 'partitions'],
  queryFn: ({ signal }) => api.listPartitions(true, signal),
})

const flatPartitions = computed<DiscoveryPartition[]>(() => {
  const roots = partitionsQ.data.value ?? []
  const out: DiscoveryPartition[] = []
  for (const p of roots) {
    out.push(p)
    if (p.children?.length) {
      out.push(...p.children)
    }
  }
  return out
})

const partitionColumns = computed<DkTableColumn<DiscoveryPartition>[]>(() => [
  { key: 'slug', label: t('community.discovery.colSlug'), width: '160px' },
  { key: 'titles', label: t('community.discovery.colTitles'), minWidth: '200px' },
  { key: 'level', label: t('community.discovery.colLevel'), width: '80px', align: 'center' },
  { key: 'sortOrder', label: t('community.common.sortOrder'), width: '90px', align: 'right' },
  { key: 'visible', label: t('community.common.visibility'), width: '100px' },
  { key: 'actions', label: t('community.common.actions'), width: '140px', align: 'right' },
])

const partDialogOpen = ref(false)
const editingPartSlug = ref<string | null>(null)
const partSaving = ref(false)
const partForm = reactive({
  slug: '',
  parentSlug: '',
  titleEn: '',
  titleZhHans: '',
  description: '',
  icon: '',
  sortOrder: '0',
  visible: true,
  ageRating: 'all' as CommunityAgeRating,
})

const ageRatingOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.ageRating.all') },
  { value: 'teen', label: t('community.ageRating.teen') },
  { value: 'mature', label: t('community.ageRating.mature') },
  { value: 'adult', label: t('community.ageRating.adult') },
])

function openCreatePartition() {
  editingPartSlug.value = null
  partForm.slug = ''
  partForm.parentSlug = ''
  partForm.titleEn = ''
  partForm.titleZhHans = ''
  partForm.description = ''
  partForm.icon = ''
  partForm.sortOrder = '0'
  partForm.visible = true
  partForm.ageRating = 'all'
  partDialogOpen.value = true
}

function openEditPartition(p: DiscoveryPartition) {
  editingPartSlug.value = p.slug
  partForm.slug = p.slug
  partForm.parentSlug = p.parentSlug ?? ''
  partForm.titleEn = p.titles.en ?? ''
  partForm.titleZhHans = p.titles['zh-Hans'] ?? ''
  partForm.description = p.description ?? ''
  partForm.icon = p.icon ?? ''
  partForm.sortOrder = String(p.sortOrder)
  partForm.visible = p.visible
  partForm.ageRating = p.ageRating || 'all'
  partDialogOpen.value = true
}

async function savePartition() {
  const titles: Record<string, string> = {}
  if (partForm.titleEn.trim()) titles.en = partForm.titleEn.trim()
  if (partForm.titleZhHans.trim()) titles['zh-Hans'] = partForm.titleZhHans.trim()
  if (Object.keys(titles).length === 0) {
    toast.warning(t('community.discovery.titleRequired'))
    return
  }

  partSaving.value = true
  try {
    if (editingPartSlug.value) {
      await api.updatePartition(editingPartSlug.value, {
        parentSlug: partForm.parentSlug.trim() || undefined,
        titles,
        description: partForm.description.trim() || undefined,
        icon: partForm.icon.trim() || undefined,
        sortOrder: Number.parseInt(partForm.sortOrder, 10) || 0,
        visible: partForm.visible,
        ageRating: partForm.ageRating,
      })
      toast.success(t('community.discovery.partitionUpdateSuccess'))
    } else {
      if (!partForm.slug.trim()) return
      await api.createPartition({
        slug: partForm.slug.trim(),
        parentSlug: partForm.parentSlug.trim() || undefined,
        level: partForm.parentSlug.trim() ? 2 : 1,
        titles,
        description: partForm.description.trim() || undefined,
        icon: partForm.icon.trim() || undefined,
        sortOrder: Number.parseInt(partForm.sortOrder, 10) || 0,
        visible: partForm.visible,
        ageRating: partForm.ageRating,
      })
      toast.success(t('community.discovery.partitionCreateSuccess'))
    }
    partDialogOpen.value = false
    await partitionsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.discovery.partitionSaveFailed'))
  } finally {
    partSaving.value = false
  }
}

const deletePartOpen = ref(false)
const deletePartTarget = ref<DiscoveryPartition | null>(null)
const partDeleting = ref(false)

async function confirmDeletePartition() {
  if (!deletePartTarget.value) return
  partDeleting.value = true
  try {
    await api.deletePartition(deletePartTarget.value.slug)
    toast.success(t('community.discovery.partitionDeleteSuccess'))
    deletePartOpen.value = false
    deletePartTarget.value = null
    await partitionsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.discovery.partitionDeleteFailed'))
  } finally {
    partDeleting.value = false
  }
}

// ---------------------------------------------------------------------------
// 2. Weekly Picks CRUD (3 endpoints)
// ---------------------------------------------------------------------------

const picksPage = ref(1)
const picksQ = useQuery({
  enabled: canCurate,
  queryKey: ['community', 'discovery', 'weekly-picks', picksPage],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listWeeklyPicks({ includeDraft: true, page: picksPage.value, pageSize: 20 }, signal),
})

const picksColumns = computed<DkTableColumn<DiscoveryWeeklyPickIssue>[]>(() => [
  { key: 'issueNumber', label: t('community.discovery.colIssue'), width: '90px' },
  { key: 'title', label: t('community.common.title'), minWidth: '220px' },
  { key: 'status', label: t('community.common.status'), width: '110px' },
  { key: 'itemsCount', label: t('community.discovery.colItems'), width: '90px', align: 'right' },
  { key: 'updatedAt', label: t('community.common.updatedAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '140px', align: 'right' },
])

const pickDialogOpen = ref(false)
const editingIssueNum = ref<number | null>(null)
const pickSaving = ref(false)
const MAX_PICK_ITEMS = 100
const MAX_BLURB_RUNES = 600
let nextPickRowId = 0
type PickRow = { rowId: number; kind: string; targetId: string; editorialBlurb: string; badge: string; sortOrder: string }
const pickForm = reactive({
  issueNumber: '1',
  title: '',
  subtitle: '',
  coverUrl: '',
  status: 'draft' as 'draft' | 'published',
  items: [] as PickRow[],
})

const pickStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'draft', label: t('community.status.draft') },
  { value: 'published', label: t('community.status.published') },
])

function addPickItem() {
  if (!canCurate.value || pickForm.items.length >= MAX_PICK_ITEMS) return
  const nextOrder = Math.max(0, ...pickForm.items.map(row => Number(row.sortOrder) || 0)) + 1
  pickForm.items.push({ rowId: ++nextPickRowId, kind: 'video', targetId: '', editorialBlurb: '', badge: '', sortOrder: String(nextOrder) })
}

function validKind(kind: string): kind is DiscoveryKind {
  return kindOptions.value.some(option => option.value === kind)
}
const pickItemsValid = computed(() => pickForm.items.length <= MAX_PICK_ITEMS && pickForm.items.every(row =>
  validKind(row.kind) && row.targetId.trim() && Array.from(row.editorialBlurb.trim()).length <= MAX_BLURB_RUNES
  && (!row.sortOrder.trim() || Number.isSafeInteger(Number(row.sortOrder))),
))
const canSavePick = computed(() => canCurate.value && pickItemsValid.value && !!pickForm.title.trim()
  && Number.isSafeInteger(Number(pickForm.issueNumber)) && Number(pickForm.issueNumber) >= 1)

function openCreatePick() {
  editingIssueNum.value = null
  pickForm.issueNumber = String(Math.max(0, ...(picksQ.data.value?.items ?? []).map(issue => issue.issueNumber)) + 1)
  pickForm.title = ''
  pickForm.subtitle = ''
  pickForm.coverUrl = ''
  pickForm.status = 'draft'
  pickForm.items = []
  pickDialogOpen.value = true
}

function openEditPick(issue: DiscoveryWeeklyPickIssue) {
  editingIssueNum.value = issue.issueNumber
  pickForm.issueNumber = String(issue.issueNumber)
  pickForm.title = issue.title
  pickForm.subtitle = issue.subtitle ?? ''
  pickForm.coverUrl = issue.coverUrl ?? ''
  pickForm.status = issue.status
  pickForm.items = (issue.items ?? []).map(item => ({
    rowId: ++nextPickRowId, kind: item.kind, targetId: item.targetId,
    editorialBlurb: item.editorialBlurb ?? '', badge: item.badge ?? '', sortOrder: String(item.sortOrder ?? ''),
  }))
  pickDialogOpen.value = true
}

async function saveWeeklyPick() {
  if (!canSavePick.value || pickSaving.value) return
  const items: DiscoveryWeeklyPickItemInput[] = []
  for (const row of pickForm.items) {
    if (!validKind(row.kind)) return
    items.push({
      kind: row.kind, targetId: row.targetId.trim(), editorialBlurb: row.editorialBlurb.trim() || undefined,
      badge: row.badge.trim() || undefined, sortOrder: row.sortOrder.trim() ? Number(row.sortOrder) : undefined,
    })
  }
  pickSaving.value = true
  try {
    if (editingIssueNum.value !== null) {
      await api.updateWeeklyPickIssue(editingIssueNum.value, {
        title: pickForm.title.trim() || undefined,
        subtitle: pickForm.subtitle.trim() || undefined,
        coverUrl: pickForm.coverUrl.trim() || undefined,
        status: pickForm.status,
        items,
      })
      toast.success(t('community.discovery.pickUpdateSuccess'))
    } else {
      const num = Number.parseInt(pickForm.issueNumber, 10)
      if (!Number.isSafeInteger(num) || num < 1 || !pickForm.title.trim()) return
      await api.createWeeklyPickIssue({
        issueNumber: num,
        title: pickForm.title.trim(),
        subtitle: pickForm.subtitle.trim() || undefined,
        coverUrl: pickForm.coverUrl.trim() || undefined,
        status: pickForm.status,
        items,
      })
      toast.success(t('community.discovery.pickCreateSuccess'))
    }
    pickDialogOpen.value = false
    await picksQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.discovery.pickSaveFailed'))
  } finally {
    pickSaving.value = false
  }
}

const deletePickOpen = ref(false)
const deletePickTarget = ref<DiscoveryWeeklyPickIssue | null>(null)
const pickDeleting = ref(false)

async function confirmDeletePick() {
  if (!deletePickTarget.value) return
  pickDeleting.value = true
  try {
    await api.deleteWeeklyPickIssue(deletePickTarget.value.issueNumber)
    toast.success(t('community.discovery.pickDeleteSuccess'))
    deletePickOpen.value = false
    deletePickTarget.value = null
    await picksQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.discovery.pickDeleteFailed'))
  } finally {
    pickDeleting.value = false
  }
}

// ---------------------------------------------------------------------------
// 3. Discovery Candidate Catalog Upsert (1 endpoint)
// ---------------------------------------------------------------------------

const kindOptions = computed<DkSelectOption[]>(() => [
  { value: 'video', label: t('community.discovery.kindLabels.video') },
  { value: 'article', label: t('community.discovery.kindLabels.article') },
  { value: 'moment', label: t('community.discovery.kindLabels.moment') },
  { value: 'circle_post', label: t('community.discovery.kindLabels.circle_post') },
  { value: 'activity', label: t('community.discovery.kindLabels.activity') },
])

const itemStatusOptions: readonly DkSelectOption[] = [
  { value: 'active', label: 'active' },
  { value: 'hidden', label: 'hidden' },
  { value: 'archived', label: 'archived' },
]

const upsertForm = reactive({
  kind: 'video' as DiscoveryKind,
  targetId: '',
  title: '',
  summary: '',
  partition: '',
  subPartition: '',
  authorUid: '',
  tagsCsv: '',
  ageRating: 'all' as CommunityAgeRating,
  youthApproved: true,
  status: 'active' as 'active' | 'hidden' | 'archived',
})
const upsertingItem = ref(false)

async function submitDiscoveryItemUpsert() {
  if (!upsertForm.targetId.trim() || !upsertForm.title.trim()) return
  upsertingItem.value = true
  try {
    const authorUid = Number.parseInt(upsertForm.authorUid.trim(), 10)
    await api.upsertDiscoveryItem({
      kind: upsertForm.kind,
      targetId: upsertForm.targetId.trim(),
      title: upsertForm.title.trim(),
      summary: upsertForm.summary.trim() || undefined,
      partition: upsertForm.partition.trim() || undefined,
      subPartition: upsertForm.subPartition.trim() || undefined,
      authorUid: Number.isSafeInteger(authorUid) && authorUid > 0 ? authorUid : undefined,
      tags: parseCsvStrings(upsertForm.tagsCsv),
      ageRating: upsertForm.ageRating,
      youthApproved: upsertForm.youthApproved,
      status: upsertForm.status,
    })
    toast.success(t('community.discovery.upsertItemSuccess'))
    upsertForm.targetId = ''
    upsertForm.title = ''
    upsertForm.summary = ''
  } catch (err) {
    reportApiErrorToast(err, t('community.discovery.upsertItemFailed'))
  } finally {
    upsertingItem.value = false
  }
}
</script>

<template>
  <div class="dk-tab-pane">
    <!-- Partitions Section -->
    <DkElevatedCard v-if="canWritePartitions" padding="md">
      <div class="dk-section-header">
        <div>
          <h3 class="dk-card-heading">{{ t('community.discovery.partitionsTitle') }}</h3>
          <p class="dk-muted-copy">{{ t('community.discovery.partitionsDesc') }}</p>
        </div>
        <div class="dk-header-actions">
          <DkButton variant="tonal" size="sm" icon="refresh" :loading="partitionsQ.isFetching.value" @click="partitionsQ.refetch()">
            {{ t('community.common.refresh') }}
          </DkButton>
          <DkButton v-if="canWritePartitions" variant="filled" size="sm" icon="plus" @click="openCreatePartition">
            {{ t('community.discovery.createPartition') }}
          </DkButton>
        </div>
      </div>

      <DkDataTable
        :rows="flatPartitions"
        :columns="partitionColumns"
        row-key="slug"
        :failed="partitionsQ.isError.value"
        @retry="partitionsQ.refetch()"
        :loading="partitionsQ.isFetching.value"
        :stale="partitionsQ.isPlaceholderData.value"
        :max-height="300"
        :empty-title="t('community.discovery.emptyPartitions')"
      >
        <template #cell-slug="{ row }">
          <span :class="{ 'dk-indent': row.level === 2 }">{{ row.slug }}</span>
        </template>
        <template #cell-titles="{ row }">
          <span>{{ row.titles['zh-Hans'] || row.titles.en || Object.values(row.titles)[0] || '—' }}</span>
        </template>
        <template #cell-level="{ row }">
          <DkBadge :tone="row.level === 1 ? 'primary' : 'neutral'" size="sm">L{{ row.level }}</DkBadge>
        </template>
        <template #cell-visible="{ row }">
          <DkBadge :tone="row.visible ? 'success' : 'neutral'" size="sm">
            {{ row.visible ? t('community.common.visible') : t('community.common.hidden') }}
          </DkBadge>
        </template>
        <template #cell-actions="{ row }">
          <div v-if="canWritePartitions" class="dk-row-actions" @click.stop>
            <DkButton variant="tonal" size="sm" icon="sliders" @click="openEditPartition(row)">
              {{ t('community.common.edit') }}
            </DkButton>
            <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deletePartTarget = row; deletePartOpen = true }" />
          </div>
        </template>
      </DkDataTable>
    </DkElevatedCard>

    <!-- Weekly Picks Section -->
    <DkElevatedCard v-if="canCurate" padding="md">
      <div class="dk-section-header">
        <div>
          <h3 class="dk-card-heading">{{ t('community.discovery.weeklyPicksTitle') }}</h3>
          <p class="dk-muted-copy">{{ t('community.discovery.weeklyPicksDesc') }}</p>
        </div>
        <div class="dk-header-actions">
          <DkButton variant="tonal" size="sm" icon="refresh" :loading="picksQ.isFetching.value" @click="picksQ.refetch()">
            {{ t('community.common.refresh') }}
          </DkButton>
          <DkButton v-if="canCurate" variant="filled" size="sm" icon="plus" @click="openCreatePick">
            {{ t('community.discovery.createPick') }}
          </DkButton>
        </div>
      </div>

      <DkDataTable
        :rows="[...(picksQ.data.value?.items ?? [])]"
        :columns="picksColumns"
        row-key="issueNumber"
        :failed="picksQ.isError.value"
        @retry="picksQ.refetch()"
        :loading="picksQ.isFetching.value"
        :stale="picksQ.isPlaceholderData.value"
        :page="picksPage"
        :max-height="300"
        :page-meta="
          picksQ.data.value
            ? {
              page: picksQ.data.value.page,
              pageSize: picksQ.data.value.pageSize,
              total: picksQ.data.value.total,
              hasMore: picksQ.data.value.hasMore,
            }
            : null
        "
        :empty-title="t('community.discovery.emptyPicks')"
        @update:page="p => { picksPage = p }"
      >
        <template #cell-issueNumber="{ row }">
          <span class="dk-tabular">#{{ row.issueNumber }}</span>
        </template>
        <template #cell-status="{ row }">
          <DkBadge :tone="row.status === 'published' ? 'success' : 'warning'" size="sm">{{ row.status }}</DkBadge>
        </template>
        <template #cell-itemsCount="{ row }">
          <span class="dk-tabular">{{ row.items.length }}</span>
        </template>
        <template #cell-updatedAt="{ row }">
          <span class="dk-muted-copy dk-tabular">{{ formatDateTime(row.updatedAt) }}</span>
        </template>
        <template #cell-actions="{ row }">
          <div v-if="canCurate" class="dk-row-actions" @click.stop>
            <DkButton variant="tonal" size="sm" icon="sliders" @click="openEditPick(row)">
              {{ t('community.common.edit') }}
            </DkButton>
            <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deletePickTarget = row; deletePickOpen = true }" />
          </div>
        </template>
      </DkDataTable>
    </DkElevatedCard>

    <!-- Candidate Item Upsert Section -->
    <DkElevatedCard v-if="canCurate" padding="md">
      <h3 class="dk-card-heading">{{ t('community.discovery.upsertItemTitle') }}</h3>
      <p class="dk-muted-copy">{{ t('community.discovery.upsertItemDesc') }}</p>
      <div class="dk-form-stack">
        <div class="dk-form-row">
          <DkSelect v-model="upsertForm.kind" :label="t('community.discovery.itemKind')" :options="kindOptions" />
          <DkField v-model="upsertForm.targetId" :label="t('community.discovery.targetId')" :required="true" />
          <DkSelect v-model="upsertForm.status" :label="t('community.common.status')" :options="itemStatusOptions" />
        </div>
        <div class="dk-form-row">
          <DkField v-model="upsertForm.title" :label="t('community.common.title')" :required="true" :maxlength="200" />
          <DkField v-model="upsertForm.partition" :label="t('community.discovery.partitionSlug')" />
          <DkField v-model="upsertForm.subPartition" :label="t('community.discovery.subPartitionSlug')" />
        </div>
        <div class="dk-form-row">
          <DkField v-model="upsertForm.authorUid" type="number" :label="t('community.common.authorUid')" />
          <DkField v-model="upsertForm.tagsCsv" :label="t('community.common.tagsCsv')" />
          <DkSelect v-model="upsertForm.ageRating" :label="t('community.common.ageRating')" :options="ageRatingOptions" />
        </div>
        <DkField v-model="upsertForm.summary" :label="t('community.common.summary')" />
        <div class="dk-footer-inline">
          <DkSwitch v-model="upsertForm.youthApproved" :label="t('community.common.youthPoolApproved')" />
          <DkButton
            variant="filled"
            size="sm"
            icon="upload"
            :loading="upsertingItem"
            :disabled="!upsertForm.targetId.trim() || !upsertForm.title.trim()"
            @click="submitDiscoveryItemUpsert"
          >
            {{ t('community.discovery.upsertAction') }}
          </DkButton>
        </div>
      </div>
    </DkElevatedCard>

    <!-- Partition Dialog -->
    <DkDialog
      v-model:open="partDialogOpen"
      :title="editingPartSlug ? t('community.discovery.editPartition') : t('community.discovery.createPartition')"
      size="md"
    >
      <div class="dk-form-stack">
        <div class="dk-form-row">
          <DkField
            v-model="partForm.slug"
            :label="t('community.discovery.colSlug')"
            :disabled="Boolean(editingPartSlug)"
            :required="true"
          />
          <DkField v-model="partForm.parentSlug" :label="t('community.discovery.parentSlugOptional')" />
        </div>
        <div class="dk-form-row">
          <DkField v-model="partForm.titleEn" :label="t('community.discovery.titleEn')" :required="true" />
          <DkField v-model="partForm.titleZhHans" :label="t('community.discovery.titleZh')" />
        </div>
        <DkField v-model="partForm.description" :label="t('community.common.description')" :maxlength="500" />
        <div class="dk-form-row">
          <DkField v-model="partForm.icon" :label="t('community.discovery.iconField')" />
          <DkField v-model="partForm.sortOrder" type="number" :label="t('community.common.sortOrder')" />
          <DkSelect v-model="partForm.ageRating" :label="t('community.common.ageRating')" :options="ageRatingOptions" />
        </div>
        <DkSwitch v-model="partForm.visible" :label="t('community.common.visible')" />
      </div>
      <template #footer>
        <DkButton variant="text" @click="partDialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="partSaving" @click="savePartition">
          {{ t('community.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Weekly Pick Dialog -->
    <DkDialog
      v-model:open="pickDialogOpen"
      :title="editingIssueNum !== null ? t('community.discovery.editPick') : t('community.discovery.createPick')"
      size="lg"
    >
      <div class="dk-form-stack">
        <div class="dk-form-row">
          <DkField
            v-model="pickForm.issueNumber"
            type="number"
            :label="t('community.discovery.colIssue')"
            :disabled="editingIssueNum !== null"
            :required="true"
          />
          <DkSelect v-model="pickForm.status" :label="t('community.common.status')" :options="pickStatusOptions" />
        </div>
        <DkField v-model="pickForm.title" :label="t('community.common.title')" :required="true" :maxlength="200" />
        <DkField v-model="pickForm.subtitle" :label="t('community.discovery.pickSubtitle')" :maxlength="500" />
        <DkField v-model="pickForm.coverUrl" type="url" :label="t('community.discovery.coverUrl')" />
        <section class="dk-pick-items" :aria-label="t('community.discovery.pickItems')">
          <header class="dk-section-header">
            <div>
              <h3 class="dk-card-heading">{{ t('community.discovery.pickItems') }}</h3>
              <p class="dk-muted-copy">{{ t('community.discovery.pickCount', { count: pickForm.items.length, max: MAX_PICK_ITEMS }) }}</p>
            </div>
            <DkButton variant="tonal" icon="plus" :disabled="!canCurate || pickForm.items.length >= MAX_PICK_ITEMS" @click="addPickItem">{{ t('community.discovery.addPickItem') }}</DkButton>
          </header>
          <p v-if="!pickForm.items.length" class="dk-muted-copy">{{ t('community.discovery.emptyPickItems') }}</p>
          <fieldset v-for="(row, index) in pickForm.items" :key="row.rowId" class="dk-pick-row">
            <legend>{{ t('community.discovery.pickRow', { number: index + 1 }) }}</legend>
            <div class="dk-form-row">
              <DkSelect v-model="row.kind" :label="t('community.discovery.itemKind')" :options="kindOptions" />
              <DkField v-model="row.targetId" :label="t('community.discovery.targetId')" required />
              <DkField v-model="row.sortOrder" type="number" step="1" :label="t('community.common.sortOrder')" />
            </div>
            <div class="dk-form-row">
              <DkField v-model="row.editorialBlurb" :label="t('community.discovery.editNote')" :error="Array.from(row.editorialBlurb.trim()).length > MAX_BLURB_RUNES ? t('community.discovery.noteTooLong', { max: MAX_BLURB_RUNES }) : undefined" />
              <DkField v-model="row.badge" :label="t('community.discovery.pickBadge')" />
            </div>
            <DkButton variant="text" size="sm" icon="trash" @click="pickForm.items.splice(index, 1)">{{ t('community.discovery.removePickItem') }}</DkButton>
          </fieldset>
        </section>
      </div>
      <template #footer>
        <DkButton variant="text" @click="pickDialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="pickSaving" :disabled="!canSavePick" @click="saveWeeklyPick">
          {{ t('community.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Delete Partition Confirm -->
    <DkConfirmDangerDialog
      v-model:open="deletePartOpen"
      :title="t('community.discovery.deletePartitionTitle')"
      :impact-summary="deletePartTarget ? t('community.discovery.deletePartitionImpact', { slug: deletePartTarget.slug }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="partDeleting"
      @confirm="confirmDeletePartition"
    />

    <!-- Delete Weekly Pick Confirm -->
    <DkConfirmDangerDialog
      v-model:open="deletePickOpen"
      :title="t('community.discovery.deletePickTitle')"
      :impact-summary="deletePickTarget ? t('community.discovery.deletePickImpact', { issue: deletePickTarget.issueNumber }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="pickDeleting"
      @confirm="confirmDeletePick"
    />
  </div>
</template>

<style scoped>
.dk-pick-items, .dk-pick-row { min-inline-size: 0; display: grid; gap: 12px; }
.dk-pick-items .dk-section-header, .dk-pick-items .dk-muted-copy { margin: 0; }
.dk-pick-row { margin: 0; padding: 10px 12px 12px; border: 0; border-radius: var(--dk-radius-md); background: var(--md-sys-color-surface-container-low); }
.dk-pick-row legend { padding-inline: 4px; font-size: .8125rem; font-weight: 650; }
.dk-pick-row > :last-child { justify-self: end; }

.dk-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.dk-section-header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}

.dk-header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-card-heading {
  margin: 0 0 4px;
  font-size: 15px;
  font-weight: 600;
}

.dk-muted-copy {
  margin: 0 0 10px;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-indent {
  padding-left: 16px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(170px, 100%), 1fr));
  gap: 10px;
  align-items: center;
}

.dk-footer-inline {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
</style>
