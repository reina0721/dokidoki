<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { AdminUserPicker, AdminWorkPicker, reportApiErrorToast, useUrlTableState, type PickedAdminWork } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIconButton,
  DkSection,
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
import type {
  CommunityAgeRating,
  DiscoveryItem,
  DiscoveryKind,
  DiscoveryPartition,
  DiscoveryWeeklyPickIssue,
  DiscoveryWeeklyPickItemInput,
} from '../api/communityApi.ts'
import { parseCsvStrings, useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canWritePartitions = computed(() => can({ allOf: ['admin.partitions.write'] }))
const canCurate = computed(() => can({ allOf: ['admin.discovery.curate'] }))

// ---------------------------------------------------------------------------
// 1. Partitions CRUD (5-Locale Safe + L1 Parent Select)
// ---------------------------------------------------------------------------

const partitionsQ = useQuery({
  enabled: computed(() => canWritePartitions.value || canCurate.value),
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

const l1ParentOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.discovery.parentRootOption') },
  ...flatPartitions.value
    .filter(p => p.level === 1 && p.slug !== editingPartSlug.value)
    .map(p => ({
      value: p.slug,
      label: `${p.titles['zh-Hans'] || p.titles.en || p.slug} (${p.slug})`,
    })),
])

const allPartitionFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.common.all') },
  ...flatPartitions.value.map(p => ({
    value: p.slug,
    label: `${p.level === 2 ? '↳ ' : ''}${p.titles['zh-Hans'] || p.titles.en || p.slug} (${p.slug})`,
  })),
])

const partitionColumns = computed<DkTableColumn<DiscoveryPartition>[]>(() => [
  { key: 'slug', label: t('community.discovery.colSlug'), width: '160px' },
  { key: 'titles', label: t('community.discovery.colTitles'), minWidth: '220px' },
  { key: 'level', label: t('community.discovery.colLevel'), width: '80px', align: 'center' },
  { key: 'sortOrder', label: t('community.common.sortOrder'), width: '90px', align: 'right' },
  { key: 'visible', label: t('community.common.visibility'), width: '100px' },
  { key: 'actions', label: t('community.common.actions'), width: '140px', align: 'right' },
])

const partDialogOpen = ref(false)
const editingPartSlug = ref<string | null>(null)
const editingExtraTitles = ref<Record<string, string>>({})
const partSaving = ref(false)
const partForm = reactive({
  slug: '',
  parentSlug: '',
  titleEn: '',
  titleZhHans: '',
  titleZhHant: '',
  titleJa: '',
  titleKo: '',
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
  editingExtraTitles.value = {}
  partForm.slug = ''
  partForm.parentSlug = ''
  partForm.titleEn = ''
  partForm.titleZhHans = ''
  partForm.titleZhHant = ''
  partForm.titleJa = ''
  partForm.titleKo = ''
  partForm.description = ''
  partForm.icon = ''
  partForm.sortOrder = '0'
  partForm.visible = true
  partForm.ageRating = 'all'
  partDialogOpen.value = true
}

function openEditPartition(p: DiscoveryPartition) {
  editingPartSlug.value = p.slug
  const knownKeys = new Set(['en', 'zh-Hans', 'zh-Hant', 'ja', 'ko'])
  const extras: Record<string, string> = {}
  for (const [k, v] of Object.entries(p.titles)) {
    if (!knownKeys.has(k) && v) extras[k] = v
  }
  editingExtraTitles.value = extras
  partForm.slug = p.slug
  partForm.parentSlug = p.parentSlug ?? ''
  partForm.titleEn = p.titles.en ?? ''
  partForm.titleZhHans = p.titles['zh-Hans'] ?? ''
  partForm.titleZhHant = p.titles['zh-Hant'] ?? ''
  partForm.titleJa = p.titles.ja ?? ''
  partForm.titleKo = p.titles.ko ?? ''
  partForm.description = p.description ?? ''
  partForm.icon = p.icon ?? ''
  partForm.sortOrder = String(p.sortOrder)
  partForm.visible = p.visible
  partForm.ageRating = p.ageRating || 'all'
  partDialogOpen.value = true
}

async function savePartition() {
  const titles: Record<string, string> = { ...editingExtraTitles.value }
  if (partForm.titleEn.trim()) titles.en = partForm.titleEn.trim()
  if (partForm.titleZhHans.trim()) titles['zh-Hans'] = partForm.titleZhHans.trim()
  if (partForm.titleZhHant.trim()) titles['zh-Hant'] = partForm.titleZhHant.trim()
  if (partForm.titleJa.trim()) titles.ja = partForm.titleJa.trim()
  if (partForm.titleKo.trim()) titles.ko = partForm.titleKo.trim()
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
// 2. Weekly Picks CRUD (with AdminWorkPicker)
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
interface PickRow { rowId: number; kind: string; targetId: string; editorialBlurb: string; badge: string; sortOrder: string }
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

function searchKindForDiscovery(kind: string): string | undefined {
  if (kind === 'circle_post') return 'post'
  if (kind === 'activity') return undefined
  return kind
}

function validKind(kind: string): kind is DiscoveryKind {
  return kindOptions.value.some(option => option.value === kind)
}
const pickItemsValid = computed(() => pickForm.items.length <= MAX_PICK_ITEMS && pickForm.items.every(row =>
  validKind(row.kind) && row.targetId.trim() && Array.from(row.editorialBlurb.trim()).length <= MAX_BLURB_RUNES
  && (!row.sortOrder.trim() || Number.isSafeInteger(Number(row.sortOrder))),
))
const canSavePick = computed(() => canCurate.value && pickItemsValid.value && Boolean(pickForm.title.trim())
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
// 3. Discovery Candidate Pool Table (GET / POST / DELETE /api/v1/admin/discovery/items)
// ---------------------------------------------------------------------------

const kindOptions = computed<DkSelectOption[]>(() => [
  { value: 'video', label: t('community.discovery.kindLabels.video') },
  { value: 'article', label: t('community.discovery.kindLabels.article') },
  { value: 'moment', label: t('community.discovery.kindLabels.moment') },
  { value: 'circle_post', label: t('community.discovery.kindLabels.circle_post') },
  { value: 'activity', label: t('community.discovery.kindLabels.activity') },
])

const kindFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.common.all') },
  ...kindOptions.value,
])

const itemStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'active', label: t('community.status.active') },
  { value: 'hidden', label: t('community.common.hidden') },
  { value: 'archived', label: t('community.discovery.statusArchived') },
])

const itemStatusFilterOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  ...itemStatusOptions.value,
])

const { state: poolState } = useUrlTableState({
  pageSize: 20,
  filters: {
    poolKind: '' as DiscoveryKind | '',
    poolPartition: '',
    poolStatus: 'all' as 'all' | 'active' | 'hidden' | 'archived',
  },
})
const poolPage = toRef(poolState, 'page')
const poolPageSize = toRef(poolState, 'pageSize')
const poolSearch = toRef(poolState, 'q')
const poolKind = toRef(poolState.filters, 'poolKind')
const poolPartition = toRef(poolState.filters, 'poolPartition')
const poolStatus = toRef(poolState.filters, 'poolStatus')

const poolQ = useQuery({
  enabled: canCurate,
  queryKey: ['community', 'discovery', 'items', poolKind, poolPartition, poolStatus, poolSearch, poolPage, poolPageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminDiscoveryItems(
      {
        kind: poolKind.value,
        partition: poolPartition.value,
        status: poolStatus.value,
        q: poolSearch.value,
        page: poolPage.value,
        pageSize: poolPageSize.value,
      },
      signal,
    ),
})

const poolColumns = computed<DkTableColumn<DiscoveryItem>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '220px' },
  { key: 'kind', label: t('community.discovery.itemKind'), width: '110px' },
  { key: 'partition', label: t('community.discovery.partitionSlug'), width: '140px' },
  { key: 'status', label: t('community.common.status'), width: '100px' },
  { key: 'views', label: t('community.discovery.colPopularity'), width: '100px', align: 'right' },
  { key: 'actions', label: t('community.common.actions'), width: '140px', align: 'right' },
])

const itemDialogOpen = ref(false)
const editingItemKey = ref<string | null>(null)
const upsertingItem = ref(false)
const upsertForm = reactive({
  kind: 'video' as DiscoveryKind,
  targetId: '',
  title: '',
  summary: '',
  partition: '',
  subPartition: '',
  authorUid: null as number | null,
  tagsCsv: '',
  ageRating: 'all' as CommunityAgeRating,
  youthApproved: true,
  status: 'active' as 'active' | 'hidden' | 'archived',
})

function openCreateCandidate() {
  editingItemKey.value = null
  upsertForm.kind = 'video'
  upsertForm.targetId = ''
  upsertForm.title = ''
  upsertForm.summary = ''
  upsertForm.partition = ''
  upsertForm.subPartition = ''
  upsertForm.authorUid = null
  upsertForm.tagsCsv = ''
  upsertForm.ageRating = 'all'
  upsertForm.youthApproved = true
  upsertForm.status = 'active'
  itemDialogOpen.value = true
}

function openEditCandidate(item: DiscoveryItem) {
  editingItemKey.value = `${item.kind}:${item.targetId}`
  upsertForm.kind = (['video', 'article', 'moment', 'circle_post', 'activity'].includes(item.kind) ? item.kind : 'video') as DiscoveryKind
  upsertForm.targetId = item.targetId
  upsertForm.title = item.title
  upsertForm.summary = item.summary ?? ''
  upsertForm.partition = item.partition ?? ''
  upsertForm.subPartition = item.subPartition ?? ''
  upsertForm.authorUid = item.authorUid && item.authorUid > 0 ? item.authorUid : null
  upsertForm.tagsCsv = (item.tags ?? []).join(', ')
  upsertForm.ageRating = (item.ageRating || 'all') as CommunityAgeRating
  upsertForm.youthApproved = Boolean(item.youthApproved)
  upsertForm.status = (item.status || 'active') as 'active' | 'hidden' | 'archived'
  itemDialogOpen.value = true
}

function onCandidateWorkPicked(hit: PickedAdminWork | null) {
  if (!hit) return
  if (!upsertForm.title.trim()) upsertForm.title = hit.title
  if (!upsertForm.partition && hit.partition) upsertForm.partition = hit.partition
  if (!upsertForm.authorUid && hit.authorUid) upsertForm.authorUid = hit.authorUid
  if (!upsertForm.tagsCsv && hit.tags?.length) upsertForm.tagsCsv = hit.tags.join(', ')
}

async function submitDiscoveryItemUpsert() {
  if (!upsertForm.targetId.trim() || !upsertForm.title.trim()) return
  upsertingItem.value = true
  try {
    await api.upsertDiscoveryItem({
      kind: upsertForm.kind,
      targetId: upsertForm.targetId.trim(),
      title: upsertForm.title.trim(),
      summary: upsertForm.summary.trim() || undefined,
      partition: upsertForm.partition.trim() || undefined,
      subPartition: upsertForm.subPartition.trim() || undefined,
      authorUid: upsertForm.authorUid && upsertForm.authorUid > 0 ? upsertForm.authorUid : undefined,
      tags: parseCsvStrings(upsertForm.tagsCsv),
      ageRating: upsertForm.ageRating,
      youthApproved: upsertForm.youthApproved,
      status: upsertForm.status,
    })
    toast.success(t('community.discovery.upsertItemSuccess'))
    itemDialogOpen.value = false
    await poolQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.discovery.upsertItemFailed'))
  } finally {
    upsertingItem.value = false
  }
}

const deleteItemOpen = ref(false)
const deleteItemTarget = ref<DiscoveryItem | null>(null)
const itemDeleting = ref(false)

async function confirmDeleteItem() {
  if (!deleteItemTarget.value) return
  itemDeleting.value = true
  try {
    await api.deleteDiscoveryItem(deleteItemTarget.value.kind, deleteItemTarget.value.targetId)
    toast.success(t('community.discovery.deleteItemSuccess'))
    deleteItemOpen.value = false
    deleteItemTarget.value = null
    await poolQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.discovery.deleteItemFailed'))
  } finally {
    itemDeleting.value = false
  }
}
</script>

<template>
  <DkStack gap="lg">
    <!-- Partitions Section -->
    <DkSection
      v-if="canWritePartitions"
      :title="t('community.discovery.partitionsTitle')"
      :description="t('community.discovery.partitionsDesc')"
    >
      <template #actions>
        <DkButton variant="tonal" size="sm" icon="refresh" :loading="partitionsQ.isFetching.value" @click="partitionsQ.refetch()">
          {{ t('community.common.refresh') }}
        </DkButton>
        <DkButton v-if="canWritePartitions" variant="filled" size="sm" icon="plus" @click="openCreatePartition">
          {{ t('community.discovery.createPartition') }}
        </DkButton>
      </template>

      <DkDataTable
        :rows="flatPartitions"
        :columns="partitionColumns"
        row-key="slug"
        :failed="partitionsQ.isError.value"
        :loading="partitionsQ.isFetching.value"
        :stale="partitionsQ.isPlaceholderData.value"
        :max-height="300"
        :empty-title="t('community.discovery.emptyPartitions')"
        @retry="partitionsQ.refetch()"
      >
        <template #cell-slug="{ row }">
          <DkText as="code" variant="mono" :tone="row.level === 2 ? 'muted' : 'default'" :class="{ 'dk-indent': row.level === 2 }">
            {{ row.slug }}
          </DkText>
        </template>
        <template #cell-titles="{ row }">
          <DkCellMeta
            :primary="row.titles['zh-Hans'] || row.titles.en || Object.values(row.titles)[0] || '—'"
            :secondary="Object.keys(row.titles).join(' · ')"
          />
        </template>
        <template #cell-level="{ row }">
          <DkBadge :tone="row.level === 1 ? 'primary' : 'neutral'" size="sm">L{{ row.level }}</DkBadge>
        </template>
        <template #cell-sortOrder="{ row }">
          <DkText variant="body" tabular>{{ row.sortOrder }}</DkText>
        </template>
        <template #cell-visible="{ row }">
          <DkBadge :tone="row.visible ? 'success' : 'neutral'" size="sm">
            {{ row.visible ? t('community.common.visible') : t('community.common.hidden') }}
          </DkBadge>
        </template>
        <template #cell-actions="{ row }">
          <DkStack v-if="canWritePartitions" direction="row" gap="xs" align="center" justify="end" @click.stop>
            <DkButton variant="tonal" size="sm" icon="sliders" @click="openEditPartition(row)">
              {{ t('community.common.edit') }}
            </DkButton>
            <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deletePartTarget = row; deletePartOpen = true }" />
          </DkStack>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Weekly Picks Section -->
    <DkSection
      v-if="canCurate"
      :title="t('community.discovery.weeklyPicksTitle')"
      :description="t('community.discovery.weeklyPicksDesc')"
    >
      <template #actions>
        <DkButton variant="tonal" size="sm" icon="refresh" :loading="picksQ.isFetching.value" @click="picksQ.refetch()">
          {{ t('community.common.refresh') }}
        </DkButton>
        <DkButton v-if="canCurate" variant="filled" size="sm" icon="plus" @click="openCreatePick">
          {{ t('community.discovery.createPick') }}
        </DkButton>
      </template>

      <DkDataTable
        :rows="picksQ.data.value?.items ?? []"
        :columns="picksColumns"
        row-key="issueNumber"
        :failed="picksQ.isError.value"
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
        @retry="picksQ.refetch()"
        @update:page="p => { picksPage = p }"
      >
        <template #cell-issueNumber="{ row }">
          <DkText variant="body-strong" tabular>#{{ row.issueNumber }}</DkText>
        </template>
        <template #cell-status="{ row }">
          <DkBadge :tone="row.status === 'published' ? 'success' : 'warning'" size="sm">{{ te(null, row.status) }}</DkBadge>
        </template>
        <template #cell-itemsCount="{ row }">
          <DkText variant="body" tabular>{{ row.items.length }}</DkText>
        </template>
        <template #cell-updatedAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkStack v-if="canCurate" direction="row" gap="xs" align="center" justify="end" @click.stop>
            <DkButton variant="tonal" size="sm" icon="sliders" @click="openEditPick(row)">
              {{ t('community.common.edit') }}
            </DkButton>
            <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deletePickTarget = row; deletePickOpen = true }" />
          </DkStack>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Discovery Candidate Pool Table -->
    <DkSection
      v-if="canCurate"
      :title="t('community.discovery.poolTitle')"
      :description="t('community.discovery.poolDesc')"
    >
      <DkDataTable
        :rows="poolQ.data.value?.items ?? []"
        :columns="poolColumns"
        row-key="itemKey"
        :failed="poolQ.isError.value"
        :loading="poolQ.isFetching.value"
        :stale="poolQ.isPlaceholderData.value"
        :page="poolPage"
        :page-size="poolPageSize"
        :max-height="360"
        :page-meta="
          poolQ.data.value
            ? {
              page: poolQ.data.value.page,
              pageSize: poolQ.data.value.pageSize,
              total: poolQ.data.value.total,
              hasMore: poolQ.data.value.hasMore,
            }
            : null
        "
        :empty-title="t('community.discovery.emptyPool')"
        :row-action-label="t('community.common.edit')"
        @retry="poolQ.refetch()"
        @row-click="openEditCandidate"
        @update:page="p => { poolPage = p }"
        @update:page-size="s => { poolPageSize = s; poolPage = 1 }"
      >
        <template #toolbar>
          <DkFilterBar
            v-model:search="poolSearch"
            :search-placeholder="t('community.discovery.poolSearchPlaceholder')"
            :show-reset="Boolean(poolSearch || poolKind || poolPartition || poolStatus !== 'all')"
            :loading="poolQ.isFetching.value"
            :reset-label="t('community.common.reset')"
            :refresh-label="t('community.common.refresh')"
            @reset="() => { poolSearch = ''; poolKind = ''; poolPartition = ''; poolStatus = 'all'; poolPage = 1 }"
            @refresh="poolQ.refetch()"
          >
            <DkSelect v-model="poolKind" :label="t('community.discovery.itemKind')" :options="kindFilterOptions" @update:model-value="poolPage = 1" />
            <DkSelect v-model="poolPartition" :label="t('community.discovery.partitionSlug')" :options="allPartitionFilterOptions" @update:model-value="poolPage = 1" />
            <DkSelect v-model="poolStatus" :label="t('community.common.status')" :options="itemStatusFilterOptions" @update:model-value="poolPage = 1" />
            <template #actions>
              <DkButton variant="filled" size="sm" icon="plus" @click="openCreateCandidate">
                {{ t('community.discovery.upsertAction') }}
              </DkButton>
            </template>
          </DkFilterBar>
        </template>

        <template #cell-title="{ row }">
          <DkCellMeta :primary="row.title" :secondary="row.targetId" mono-secondary />
        </template>
        <template #cell-kind="{ row }">
          <DkBadge tone="info" size="sm">{{ t(`community.discovery.kindLabels.${row.kind}`) }}</DkBadge>
        </template>
        <template #cell-partition="{ row }">
          <DkText variant="caption" tone="muted">{{ row.partition || '—' }}</DkText>
        </template>
        <template #cell-status="{ row }">
          <DkBadge :tone="(row.status ?? 'active') === 'active' ? 'success' : row.status === 'hidden' ? 'warning' : 'neutral'" size="sm">
            {{ te(null, row.status ?? 'active') }}
          </DkBadge>
        </template>
        <template #cell-views="{ row }">
          <DkText variant="body" tabular>{{ formatNumber(row.views ?? 0) }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkStack direction="row" gap="xs" align="center" justify="end" @click.stop>
            <DkButton variant="tonal" size="sm" icon="sliders" @click="openEditCandidate(row)">
              {{ t('community.common.edit') }}
            </DkButton>
            <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deleteItemTarget = row; deleteItemOpen = true }" />
          </DkStack>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Partition Dialog (5-Locale Complete) -->
    <DkDialog
      v-model:open="partDialogOpen"
      :title="editingPartSlug ? t('community.discovery.editPartition') : t('community.discovery.createPartition')"
      size="lg"
    >
      <DkStack gap="md">
        <DkGrid min-item-width="170px" gap="md">
          <DkField
            v-model="partForm.slug"
            :label="t('community.discovery.colSlug')"
            :disabled="Boolean(editingPartSlug)"
            :required="true"
          />
          <DkSelect
            v-model="partForm.parentSlug"
            :label="t('community.discovery.parentSlugOptional')"
            :options="l1ParentOptions"
          />
        </DkGrid>
        <DkGrid min-item-width="170px" gap="md">
          <DkField v-model="partForm.titleEn" :label="t('community.discovery.titleEn')" :required="true" />
          <DkField v-model="partForm.titleZhHans" :label="t('community.discovery.titleZh')" />
          <DkField v-model="partForm.titleZhHant" :label="t('community.discovery.titleZhHant')" />
        </DkGrid>
        <DkGrid min-item-width="170px" gap="md">
          <DkField v-model="partForm.titleJa" :label="t('community.discovery.titleJa')" />
          <DkField v-model="partForm.titleKo" :label="t('community.discovery.titleKo')" />
        </DkGrid>
        <DkField v-model="partForm.description" :label="t('community.common.description')" :maxlength="500" />
        <DkGrid min-item-width="170px" gap="md">
          <DkField v-model="partForm.icon" :label="t('community.discovery.iconField')" />
          <DkField v-model="partForm.sortOrder" type="number" :label="t('community.common.sortOrder')" />
          <DkSelect v-model="partForm.ageRating" :label="t('community.common.ageRating')" :options="ageRatingOptions" />
        </DkGrid>
        <DkSwitch v-model="partForm.visible" :label="t('community.common.visible')" />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="partDialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="partSaving" @click="savePartition">
          {{ t('community.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Weekly Pick Dialog (with AdminWorkPicker) -->
    <DkDialog
      v-model:open="pickDialogOpen"
      :title="editingIssueNum !== null ? t('community.discovery.editPick') : t('community.discovery.createPick')"
      size="lg"
    >
      <DkStack gap="md">
        <DkGrid min-item-width="170px" gap="md">
          <DkField
            v-model="pickForm.issueNumber"
            type="number"
            :label="t('community.discovery.colIssue')"
            :disabled="editingIssueNum !== null"
            :required="true"
          />
          <DkSelect v-model="pickForm.status" :label="t('community.common.status')" :options="pickStatusOptions" />
        </DkGrid>
        <DkField v-model="pickForm.title" :label="t('community.common.title')" :required="true" :maxlength="200" />
        <DkField v-model="pickForm.subtitle" :label="t('community.discovery.pickSubtitle')" :maxlength="500" />
        <DkField v-model="pickForm.coverUrl" type="url" :label="t('community.discovery.coverUrl')" />
        <DkSection
          surface="plain"
          padding="none"
          :aria-label="t('community.discovery.pickItems')"
          :title="t('community.discovery.pickItems')"
          :description="t('community.discovery.pickCount', { count: pickForm.items.length, max: MAX_PICK_ITEMS })"
        >
          <template #actions>
            <DkButton variant="tonal" icon="plus" :disabled="!canCurate || pickForm.items.length >= MAX_PICK_ITEMS" @click="addPickItem">
              {{ t('community.discovery.addPickItem') }}
            </DkButton>
          </template>

          <DkText v-if="!pickForm.items.length" as="p" variant="caption" tone="muted">
            {{ t('community.discovery.emptyPickItems') }}
          </DkText>
          <div
            v-for="(row, index) in pickForm.items"
            :key="row.rowId"
            role="group"
            :aria-labelledby="`dk-pick-row-title-${row.rowId}`"
            class="dk-pick-row"
          >
            <div :id="`dk-pick-row-title-${row.rowId}`" class="dk-pick-row__title">
              {{ t('community.discovery.pickRow', { number: index + 1 }) }}
            </div>
            <DkGrid min-item-width="170px" gap="md">
              <DkSelect v-model="row.kind" :label="t('community.discovery.itemKind')" :options="kindOptions" />
              <DkField v-model="row.sortOrder" type="number" step="1" :label="t('community.common.sortOrder')" />
            </DkGrid>
            <AdminWorkPicker
              v-model="row.targetId"
              :kind="searchKindForDiscovery(row.kind)"
              :label="t('community.discovery.targetId')"
            />
            <DkGrid min-item-width="170px" gap="md">
              <DkField
                v-model="row.editorialBlurb"
                :label="t('community.discovery.editNote')"
                :error="Array.from(row.editorialBlurb.trim()).length > MAX_BLURB_RUNES ? t('community.discovery.noteTooLong', { max: MAX_BLURB_RUNES }) : undefined"
              />
              <DkField v-model="row.badge" :label="t('community.discovery.pickBadge')" />
            </DkGrid>
            <DkStack direction="row" justify="end">
              <DkButton variant="text" size="sm" icon="trash" @click="pickForm.items.splice(index, 1)">
                {{ t('community.discovery.removePickItem') }}
              </DkButton>
            </DkStack>
          </div>
        </DkSection>
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="pickDialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="pickSaving" :disabled="!canSavePick" @click="saveWeeklyPick">
          {{ t('community.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Discovery Candidate Upsert / Edit Dialog -->
    <DkDialog
      v-model:open="itemDialogOpen"
      :title="editingItemKey ? t('community.discovery.editCandidateTitle') : t('community.discovery.upsertItemTitle')"
      size="lg"
    >
      <DkStack gap="md">
        <DkGrid min-item-width="170px" gap="md">
          <DkSelect v-model="upsertForm.kind" :label="t('community.discovery.itemKind')" :options="kindOptions" :disabled="Boolean(editingItemKey)" />
          <DkSelect v-model="upsertForm.status" :label="t('community.common.status')" :options="itemStatusOptions" />
          <DkSelect v-model="upsertForm.ageRating" :label="t('community.common.ageRating')" :options="ageRatingOptions" />
        </DkGrid>
        <AdminWorkPicker
          v-model="upsertForm.targetId"
          :kind="searchKindForDiscovery(upsertForm.kind)"
          :label="t('community.discovery.targetId')"
          :disabled="Boolean(editingItemKey)"
          @select="onCandidateWorkPicked"
        />
        <DkField v-model="upsertForm.title" :label="t('community.common.title')" :required="true" :maxlength="200" />
        <DkField v-model="upsertForm.summary" :label="t('community.common.summary')" />
        <DkGrid min-item-width="170px" gap="md">
          <DkSelect v-model="upsertForm.partition" :label="t('community.discovery.partitionSlug')" :options="allPartitionFilterOptions" />
          <DkField v-model="upsertForm.subPartition" :label="t('community.discovery.subPartitionSlug')" />
        </DkGrid>
        <AdminUserPicker v-model="upsertForm.authorUid" :label="t('community.common.author')" />
        <DkField v-model="upsertForm.tagsCsv" :label="t('community.common.tagsCsv')" />
        <DkSwitch v-model="upsertForm.youthApproved" :label="t('community.common.youthPoolApproved')" />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="itemDialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="check"
          :loading="upsertingItem"
          :disabled="!upsertForm.targetId.trim() || !upsertForm.title.trim()"
          @click="submitDiscoveryItemUpsert"
        >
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

    <!-- Delete Discovery Item Confirm -->
    <DkConfirmDangerDialog
      v-model:open="deleteItemOpen"
      :title="t('community.discovery.deleteItemTitle')"
      :impact-summary="deleteItemTarget ? t('community.discovery.deleteItemImpact', { title: deleteItemTarget.title }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="itemDeleting"
      @confirm="confirmDeleteItem"
    />
  </DkStack>
</template>

<style scoped>
.dk-indent {
  padding-inline-start: var(--dk-space-4);
}

.dk-pick-row {
  min-inline-size: 0;
  padding: 10px 12px 12px;
  display: grid;
  gap: var(--dk-space-3);
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
}

.dk-pick-row__title {
  padding-inline: var(--dk-space-1);
  font-size: var(--dk-text-body);
  font-weight: var(--dk-weight-semibold);
}
</style>
