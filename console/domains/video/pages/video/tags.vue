<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import {
  AdminAssetUploader,
  AdminWorkPicker,
  reportApiErrorToast,
  useUrlTableState,
  type PickedAdminWork,
} from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkWorkPage,
  DkBadge,
  DkBanner,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkDialog,
  DkQueryError,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIcon,
  DkMasterDetailLayout,
  DkMediaThumb,
  DkQueueItem,
  DkRefreshVeil,
  DkSection,
  DkSelect,
  DkSkeleton,
  DkSkeletonForm,
  DkSkeletonKeyValue,
  DkStack,
  DkStageTransition,
  DkTabs,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
} from '~/ui'
import { computed, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  type TagFeaturedWorkInput,
  type TagItem,
  type TagLocalizedName,
  type TagMergeResult,
} from '../../api/videoApi.ts'
import {
  useTagFeaturedWorksQuery,
  useTagsSearchPagedQuery,
  useTagWikiQuery,
  useTagWikiRevisionsQuery,
  useVideoApi,
} from '../../composables/useVideoQueries.ts'

interface DraftFeaturedWork {
  kind: string
  id: string
  order: number
  title?: string
}

const LOCALE_CODES = ['en', 'zh-Hans', 'zh-Hant', 'ja', 'ko'] as const
type LocaleCode = (typeof LOCALE_CODES)[number]

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const route = useRoute()
const toast = useToast()
const api = useVideoApi()

const canModerateTags = computed(() => can({ allOf: ['admin.tags.moderate'] }))

const urlState = useUrlTableState({
  pageSize: 20,
  filters: {
    tagId: '',
  },
})

function parsePositiveId(raw: unknown): number | null {
  const text = Array.isArray(raw) ? String(raw[0] ?? '') : raw !== undefined && raw !== null ? String(raw) : ''
  const trimmed = text.trim()
  if (!/^\d+$/.test(trimmed)) return null
  const num = Number.parseInt(trimmed, 10)
  return Number.isSafeInteger(num) && num > 0 ? num : null
}

const lastMergeResult = ref<TagMergeResult | null>(null)
const selectedTagId = ref<number | null>(parsePositiveId(urlState.state.filters.tagId))

watch(
  () => route.query.tagId,
  (raw) => {
    const parsed = parsePositiveId(raw)
    if (parsed !== null) {
      selectedTagId.value = parsed
      urlState.state.filters.tagId = String(parsed)
    }
  },
  { immediate: true },
)

const searchQueryIsId = computed(() => parsePositiveId(urlState.state.q))

const tagsSearchQuery = useTagsSearchPagedQuery({
  query: () => (searchQueryIsId.value !== null ? '' : urlState.state.q),
  ids: () => (searchQueryIsId.value !== null ? String(searchQueryIsId.value) : ''),
  page: () => urlState.state.page,
  pageSize: () => urlState.state.pageSize,
})

const tagList = computed<readonly TagItem[]>(() => tagsSearchQuery.data.value?.items ?? [])
const totalTags = computed(() => tagsSearchQuery.data.value?.total ?? tagList.value.length)
const hasMoreTags = computed(() => Boolean(tagsSearchQuery.data.value?.hasMore))

watch(
  tagList,
  (list) => {
    if (selectedTagId.value === null && list.length > 0) {
      selectTag(list[0]!.tagId)
    }
  },
  { immediate: true },
)

const tagWikiQuery = useTagWikiQuery(selectedTagId)
const tagFeaturedWorksQuery = useTagFeaturedWorksQuery(selectedTagId)
const showRevisions = ref(false)
const tagWikiRevisionsQuery = useTagWikiRevisionsQuery(selectedTagId, showRevisions)

const directTagItemFallback = ref<TagItem | null>(null)
const activeTagWiki = computed(() => tagWikiQuery.data.value ?? null)
const hasSwitchedTag = ref(false)

function selectTag(tagId: number) {
  if (!Number.isInteger(tagId) || tagId <= 0) return
  if (selectedTagId.value !== null && selectedTagId.value !== tagId) {
    hasSwitchedTag.value = true
  }
  selectedTagId.value = tagId
  urlState.state.filters.tagId = String(tagId)
  directTagItemFallback.value = null
  lastMergeResult.value = null
}

async function refreshSelectedTag() {
  await Promise.all([
    tagsSearchQuery.refetch(),
    tagWikiQuery.refetch(),
    tagFeaturedWorksQuery.refetch(),
    showRevisions.value ? tagWikiRevisionsQuery.refetch() : Promise.resolve(),
  ])
}

// ---------------------------------------------------------------------------
// 0. Create Tag & Edit Localized Names/Aliases Dialogs
// ---------------------------------------------------------------------------
function makeEmptyLocaleMap(): Record<LocaleCode, { primaryName: string; aliases: string }> {
  return {
    en: { primaryName: '', aliases: '' },
    'zh-Hans': { primaryName: '', aliases: '' },
    'zh-Hant': { primaryName: '', aliases: '' },
    ja: { primaryName: '', aliases: '' },
    ko: { primaryName: '', aliases: '' },
  }
}

const localeOptions = computed<DkSelectOption[]>(() =>
  LOCALE_CODES.map(code => ({ value: code, label: code })),
)

const createTagOpen = ref(false)
const creatingTag = ref(false)
const createForm = reactive({
  defaultLocale: 'zh-Hans' as LocaleCode,
  entries: makeEmptyLocaleMap(),
})

function openCreateTagDialog() {
  createForm.defaultLocale = 'zh-Hans'
  Object.assign(createForm.entries, makeEmptyLocaleMap())
  createTagOpen.value = true
}

function buildLocalizedNamesPayload(
  entries: Record<LocaleCode, { primaryName: string; aliases: string }>,
): TagLocalizedName[] {
  const out: TagLocalizedName[] = []
  for (const loc of LOCALE_CODES) {
    const primary = entries[loc].primaryName.trim()
    if (!primary) continue
    const aliases = entries[loc].aliases
      .split(/[,，\n]/)
      .map(s => s.trim())
      .filter(Boolean)
    out.push({
      locale: loc,
      primaryName: primary,
      ...(aliases.length > 0 ? { aliases } : {}),
    })
  }
  return out
}

async function submitCreateTag() {
  const names = buildLocalizedNamesPayload(createForm.entries)
  if (names.length === 0) {
    toast.warning(t('video.tags.atLeastOneLocale'))
    return
  }
  creatingTag.value = true
  try {
    const created = await api.createTag({
      defaultLocale: createForm.defaultLocale,
      names,
    })
    createTagOpen.value = false
    toast.success(t('video.tags.createSuccess', { id: created.tagId, name: created.displayName }))
    await tagsSearchQuery.refetch()
    selectTag(created.tagId)
  } catch (err) {
    reportApiErrorToast(err, t('video.tags.createFailed'))
  } finally {
    creatingTag.value = false
  }
}

const editNamesOpen = ref(false)
const savingNames = ref(false)
const editNamesForm = reactive({
  defaultLocale: 'en' as LocaleCode,
  entries: makeEmptyLocaleMap(),
})

function openEditNamesDialog() {
  const src = activeTagWiki.value ?? directTagItemFallback.value
  if (!src) return
  const fresh = makeEmptyLocaleMap()
  for (const item of src.names ?? []) {
    if (item.locale in fresh) {
      const code = item.locale as LocaleCode
      fresh[code] = {
        primaryName: item.primaryName,
        aliases: (item.aliases ?? []).join(', '),
      }
    }
  }
  editNamesForm.defaultLocale = (LOCALE_CODES.includes(src.defaultLocale as LocaleCode)
    ? src.defaultLocale
    : 'en') as LocaleCode
  Object.assign(editNamesForm.entries, fresh)
  editNamesOpen.value = true
}

async function submitEditNames() {
  const id = selectedTagId.value
  if (!id || savingNames.value) return
  const names = buildLocalizedNamesPayload(editNamesForm.entries)
  if (names.length === 0) {
    toast.warning(t('video.tags.atLeastOneLocale'))
    return
  }
  savingNames.value = true
  try {
    await api.updateTag(id, {
      defaultLocale: editNamesForm.defaultLocale,
      names,
    })
    editNamesOpen.value = false
    toast.success(t('video.tags.namesUpdated'))
    await refreshSelectedTag()
  } catch (err) {
    reportApiErrorToast(err, t('video.tags.namesUpdateFailed'))
  } finally {
    savingNames.value = false
  }
}

// ---------------------------------------------------------------------------
// 0b. Multilingual Tag Wiki Editor & Revisions
// ---------------------------------------------------------------------------
const wikiLocaleTab = ref<LocaleCode>('zh-Hans')
const wikiLocaleTabs = computed<DkTabItem[]>(() =>
  LOCALE_CODES.map(code => ({ id: code, label: code })),
)
const wikiForm = reactive({
  summaries: { en: '', 'zh-Hans': '', 'zh-Hant': '', ja: '', ko: '' } as Record<LocaleCode, string>,
  descriptions: { en: '', 'zh-Hans': '', 'zh-Hant': '', ja: '', ko: '' } as Record<LocaleCode, string>,
  coverKey: '',
  editComment: '',
})
const savingWiki = ref(false)

watch(
  activeTagWiki,
  (wiki) => {
    for (const loc of LOCALE_CODES) {
      wikiForm.summaries[loc] = wiki?.wikiSummaries?.[loc] ?? ''
      wikiForm.descriptions[loc] = wiki?.wikiDescriptions?.[loc] ?? ''
    }
    wikiForm.coverKey = wiki?.coverKey ?? ''
    wikiForm.editComment = ''
  },
  { immediate: true },
)

async function handleSaveWiki() {
  const id = selectedTagId.value
  if (!id || savingWiki.value) return
  savingWiki.value = true
  try {
    const wikiSummary: Record<string, string> = {}
    const wikiDescription: Record<string, string> = {}
    for (const loc of LOCALE_CODES) {
      if (wikiForm.summaries[loc].trim()) wikiSummary[loc] = wikiForm.summaries[loc].trim()
      if (wikiForm.descriptions[loc].trim()) wikiDescription[loc] = wikiForm.descriptions[loc].trim()
    }
    await api.updateTagWiki(id, {
      wikiSummary,
      wikiDescription,
      coverKey: wikiForm.coverKey.trim(),
      editComment: wikiForm.editComment.trim() || undefined,
    })
    wikiForm.editComment = ''
    toast.success(t('video.tags.wikiSaved'))
    await refreshSelectedTag()
  } catch (err) {
    reportApiErrorToast(err, t('video.tags.wikiSaveFailed'))
  } finally {
    savingWiki.value = false
  }
}

// ---------------------------------------------------------------------------
// 1. Lock / Unlock Tag
// ---------------------------------------------------------------------------
const lockReasonInput = ref('')
const lockBusy = ref(false)
const lockReasonRunes = computed(() => Array.from(lockReasonInput.value.trim()).length)

async function handleLockTag() {
  const id = selectedTagId.value
  if (!id || !canModerateTags.value) return
  if (lockReasonRunes.value > 200) {
    toast.warning(t('video.tags.lockReasonTooLong'))
    return
  }
  lockBusy.value = true
  try {
    await api.lockTag(id, { reason: lockReasonInput.value.trim() || undefined })
    lockReasonInput.value = ''
    toast.success(t('video.tags.lockSuccess', { id }))
    await refreshSelectedTag()
  } catch (err) {
    reportApiErrorToast(err, t('video.tags.lockFailed'))
  } finally {
    lockBusy.value = false
  }
}

async function handleUnlockTag() {
  const id = selectedTagId.value
  if (!id || !canModerateTags.value) return
  lockBusy.value = true
  try {
    await api.unlockTag(id)
    toast.success(t('video.tags.unlockSuccess', { id }))
    await refreshSelectedTag()
  } catch (err) {
    reportApiErrorToast(err, t('video.tags.unlockFailed'))
  } finally {
    lockBusy.value = false
  }
}

// ---------------------------------------------------------------------------
// 2. Synonym Merge / Unmerge (with searchable Tag Picker)
// ---------------------------------------------------------------------------
const mergeSearchInput = ref('')
const pickedMergeTarget = ref<TagItem | null>(null)
const mergeSearchQ = useTagsSearchPagedQuery({
  query: () => (parsePositiveId(mergeSearchInput.value) === null ? mergeSearchInput.value : ''),
  ids: () => {
    const n = parsePositiveId(mergeSearchInput.value)
    return n !== null ? String(n) : ''
  },
  page: 1,
  pageSize: 6,
  enabled: () => Boolean(mergeSearchInput.value.trim()) && !pickedMergeTarget.value,
})
const mergeCandidates = computed(() =>
  (mergeSearchQ.data.value?.items ?? []).filter(item => item.tagId !== selectedTagId.value),
)

const mergeBusy = ref(false)
const mergeOpen = ref(false)
const mergeRequest = ref<{ source: number; target: number } | null>(null)

function requestMerge() {
  const source = selectedTagId.value
  const target = pickedMergeTarget.value?.tagId ?? parsePositiveId(mergeSearchInput.value)
  if (!source || !canModerateTags.value || mergeBusy.value) return
  if (!target || source === target) {
    toast.warning(t('video.tags.invalidMergeTarget'))
    return
  }
  mergeRequest.value = { source, target }
  mergeOpen.value = true
}

async function handleMergeTag() {
  if (!mergeRequest.value || !mergeOpen.value || mergeBusy.value || !canModerateTags.value) return
  const { source: id, target: targetId } = mergeRequest.value
  mergeBusy.value = true
  try {
    const res = await api.mergeTag(id, { targetTagId: targetId })
    mergeOpen.value = false
    lastMergeResult.value = selectedTagId.value === id ? res : null
    mergeSearchInput.value = ''
    pickedMergeTarget.value = null
    toast.success(t('video.tags.mergeSuccess', { source: res.sourceTagId, target: res.canonicalTagId }))
    await refreshSelectedTag()
  } catch (err) {
    reportApiErrorToast(err, t('video.tags.mergeFailed'))
  } finally {
    mergeBusy.value = false
  }
}

async function handleUnmergeTag(targetId?: number) {
  const id = targetId ?? selectedTagId.value
  if (!id || !canModerateTags.value) return
  mergeBusy.value = true
  try {
    await api.unmergeTag(id)
    lastMergeResult.value = null
    toast.success(t('video.tags.unmergeSuccess', { id }))
    await refreshSelectedTag()
  } catch (err) {
    reportApiErrorToast(err, t('video.tags.unmergeFailed'))
  } finally {
    mergeBusy.value = false
  }
}

// ---------------------------------------------------------------------------
// 3. Parent Hierarchy DAG Editor (with searchable Tag Picker)
// ---------------------------------------------------------------------------
const parentSearchInput = ref('')
const pickedParentTag = ref<TagItem | null>(null)
const parentSearchQ = useTagsSearchPagedQuery({
  query: () => (parsePositiveId(parentSearchInput.value) === null ? parentSearchInput.value : ''),
  ids: () => {
    const n = parsePositiveId(parentSearchInput.value)
    return n !== null ? String(n) : ''
  },
  page: 1,
  pageSize: 6,
  enabled: () => Boolean(parentSearchInput.value.trim()) && !pickedParentTag.value,
})
const parentCandidates = computed(() =>
  (parentSearchQ.data.value?.items ?? []).filter(item => item.tagId !== selectedTagId.value),
)
const parentBusy = ref(false)

async function handleAddParent() {
  const id = selectedTagId.value
  if (!id || !canModerateTags.value) return
  const parentId = pickedParentTag.value?.tagId ?? parsePositiveId(parentSearchInput.value)
  if (parentId === null || parentId === id) {
    toast.warning(t('video.tags.invalidParentId'))
    return
  }
  parentBusy.value = true
  try {
    await api.addTagParent(id, parentId)
    parentSearchInput.value = ''
    pickedParentTag.value = null
    toast.success(t('video.tags.parentAdded', { parentId }))
    await refreshSelectedTag()
  } catch (err) {
    reportApiErrorToast(err, t('video.tags.parentAddFailed'))
  } finally {
    parentBusy.value = false
  }
}

async function handleRemoveParent(parentTagId: number) {
  const id = selectedTagId.value
  if (!id || !canModerateTags.value) return
  parentBusy.value = true
  try {
    await api.removeTagParent(id, parentTagId)
    toast.success(t('video.tags.parentRemoved', { parentId: parentTagId }))
    await refreshSelectedTag()
  } catch (err) {
    reportApiErrorToast(err, t('video.tags.parentRemoveFailed'))
  } finally {
    parentBusy.value = false
  }
}

// ---------------------------------------------------------------------------
// 4. Featured Works Curation (with AdminWorkPicker)
// ---------------------------------------------------------------------------
const draftFeaturedWorks = ref<DraftFeaturedWork[]>([])
const featuredSaving = ref(false)
const removingWorkKey = ref<string | null>(null)
const pickedFeaturedWorkId = ref('')
const pickedFeaturedWork = ref<PickedAdminWork | null>(null)

watch(
  () => tagFeaturedWorksQuery.data.value,
  (items) => {
    if (!items) {
      draftFeaturedWorks.value = []
      return
    }
    draftFeaturedWorks.value = items.map((w, idx) => ({
      kind: w.kind,
      id: w.id,
      order: w.order ?? idx + 1,
      title: w.title,
    }))
  },
  { immediate: true },
)

function addPickedFeaturedWork() {
  const hit = pickedFeaturedWork.value
  if (!hit) return
  const kind = hit.kind.trim().toLowerCase()
  const id = hit.id.trim()
  if (!kind || !id) return
  const existingIdx = draftFeaturedWorks.value.findIndex(w => w.kind === kind && w.id === id)
  if (existingIdx < 0) {
    draftFeaturedWorks.value.push({
      kind,
      id,
      order: draftFeaturedWorks.value.length + 1,
      title: hit.title,
    })
  }
  pickedFeaturedWorkId.value = ''
  pickedFeaturedWork.value = null
}

function moveFeaturedItem(index: number, delta: number) {
  const nextIndex = index + delta
  if (nextIndex < 0 || nextIndex >= draftFeaturedWorks.value.length) return
  const list = [...draftFeaturedWorks.value]
  const [moved] = list.splice(index, 1)
  if (!moved) return
  list.splice(nextIndex, 0, moved)
  draftFeaturedWorks.value = list.map((item, idx) => ({ ...item, order: idx + 1 }))
}

async function handleSaveFeaturedWorks() {
  const id = selectedTagId.value
  if (!id || !canModerateTags.value) return
  if (!tagFeaturedWorksQuery.isSuccess.value || tagFeaturedWorksQuery.isFetching.value || featuredSaving.value) return
  featuredSaving.value = true
  try {
    const works: TagFeaturedWorkInput[] = draftFeaturedWorks.value.map((item, idx) => ({
      kind: item.kind,
      id: item.id,
      order: Number.isInteger(item.order) && item.order > 0 ? item.order : idx + 1,
    }))
    const res = await api.setTagFeaturedWorks(id, { works })
    draftFeaturedWorks.value = res.featuredWorks.map(w => ({
      kind: w.kind,
      id: w.id,
      order: w.order,
    }))
    toast.success(t('video.tags.featuredSaved', { count: res.featuredWorks.length }))
    await refreshSelectedTag()
  } catch (err) {
    reportApiErrorToast(err, t('video.tags.featuredSaveFailed'))
  } finally {
    featuredSaving.value = false
  }
}

const removeFeaturedOpen = ref(false)
const removeFeaturedTarget = ref<{ id: number; kind: string; workId: string } | null>(null)

function requestRemoveFeatured(kind: string, workId: string) {
  if (!selectedTagId.value || !canModerateTags.value) return
  removeFeaturedTarget.value = { id: selectedTagId.value, kind, workId }
  removeFeaturedOpen.value = true
}

async function confirmRemoveFeatured() {
  if (!removeFeaturedTarget.value || !canModerateTags.value || removingWorkKey.value) return
  const { id, kind, workId } = removeFeaturedTarget.value
  const key = `${kind}:${workId}`
  removingWorkKey.value = key
  try {
    await api.removeTagFeaturedWork(id, kind, workId)
    removeFeaturedOpen.value = false
    if (id === selectedTagId.value) draftFeaturedWorks.value = draftFeaturedWorks.value.filter(w => !(w.kind === kind && w.id === workId))
    toast.success(t('video.tags.featuredRemoved', { kind, id: workId }))
    await refreshSelectedTag()
  } catch (err) {
    reportApiErrorToast(err, t('video.tags.featuredRemoveFailed'))
  } finally {
    removingWorkKey.value = null
  }
}

// ---------------------------------------------------------------------------
// 5. Delete Tag
// ---------------------------------------------------------------------------
const deleteTagDialogOpen = ref(false)
const deletingTag = ref(false)

async function confirmDeleteTag() {
  const id = selectedTagId.value
  if (!id || !canModerateTags.value) return
  deletingTag.value = true
  try {
    await api.deleteTag(id)
    toast.success(t('video.tags.deleteSuccess', { id }))
    deleteTagDialogOpen.value = false
    selectedTagId.value = null
    urlState.state.filters.tagId = ''
    await tagsSearchQuery.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('video.tags.deleteFailed'))
  } finally {
    deletingTag.value = false
  }
}
</script>

<template>
  <DkWorkPage class="dk-tags-page" :title="t('video.tags.title')" :description="t('video.tags.subtitle')">
    <template #actions>
      <DkButton
        v-if="canModerateTags"
        variant="filled"
        size="sm"
        icon="plus"
        @click="openCreateTagDialog"
      >
        {{ t('video.tags.createTagAction') }}
      </DkButton>
    </template>

    <DkFilterBar
      v-model:search="urlState.state.q"
      :search-placeholder="t('video.tags.searchPlaceholder')"
      :show-reset="Boolean(urlState.state.q.trim())"
      :loading="tagsSearchQuery.isFetching.value"
      :reset-label="t('video.common.reset')"
      :refresh-label="t('video.common.refresh')"
      @reset="urlState.state.q = ''; urlState.state.page = 1"
      @refresh="refreshSelectedTag()"
    />

    <DkMasterDetailLayout
      rail-sizing="fluid"
      master-variant="plain"
      master-width="360px"
      min-height="600px"
      :master-aria-label="t('video.tags.title')"
    >
      <template #master>
        <DkElevatedCard padding="sm" class="dk-list-card">
          <div class="dk-list-card__head">
            <DkText variant="label" tone="muted" tabular>
              {{ t('video.tags.listCount', { shown: tagList.length, total: totalTags }) }}
            </DkText>
          </div>

          <DkRefreshVeil :active="tagsSearchQuery.isFetching.value && tagsSearchQuery.data.value !== undefined">
            <DkQueryError v-if="tagsSearchQuery.isError.value" @retry="tagsSearchQuery.refetch()" />
            <DkSkeleton
              v-else-if="tagsSearchQuery.isPending.value && tagsSearchQuery.data.value === undefined"
              variant="queue"
              :lines="6"
            />

            <DkEmptyState
              v-else-if="tagList.length === 0"
              icon="tag"
              :title="t('video.tags.emptyListTitle')"
              :description="t('video.tags.emptyListDesc')"
            />

            <div v-else class="dk-tag-list">
              <DkQueueItem
                v-for="tag in tagList"
                :key="tag.tagId"
                :active="selectedTagId === tag.tagId"
                :action-label="tag.displayName"
                @select="selectTag(tag.tagId)"
              >
                <div class="dk-tag-list-row__main">
                  <div class="dk-tag-list-row__title-line">
                    <span class="dk-tag-id dk-tabular">#{{ tag.tagId }}</span>
                    <span class="dk-tag-name">{{ tag.displayName }}</span>
                  </div>
                  <div class="dk-tag-list-row__sub">
                    <span>{{ tag.displayLocale }}</span>
                    <span class="dk-tabular">
                      {{ t('video.tags.usageInline', { count: formatNumber(tag.usageCount ?? 0) }) }}
                    </span>
                    <span class="dk-tabular">
                      {{ t('video.tags.subscribersInline', { count: formatNumber(tag.subscriberCount ?? 0) }) }}
                    </span>
                  </div>
                </div>
                <template v-if="tag.locked || tag.mergedIntoTagId" #trailing>
                  <div class="dk-tag-list-row__badges">
                    <DkBadge v-if="tag.locked" tone="warning" icon="lock" size="sm">
                      {{ t('video.tags.lockedBadge') }}
                    </DkBadge>
                    <DkBadge v-if="tag.mergedIntoTagId" tone="info" size="sm" class="dk-tabular">
                      → #{{ tag.mergedIntoTagId }}
                    </DkBadge>
                  </div>
                </template>
              </DkQueueItem>
            </div>
          </DkRefreshVeil>

          <footer class="dk-pager">
            <DkIconButton
              variant="tonal"
              icon="chevron-left"
              :label="t('video.common.previousPage')"
              :disabled="urlState.state.page <= 1 || tagsSearchQuery.isFetching.value"
              @click="urlState.state.page = Math.max(1, urlState.state.page - 1)"
            />
            <span class="dk-pager-num dk-tabular">#{{ urlState.state.page }}</span>
            <DkIconButton
              variant="tonal"
              icon="chevron-right"
              :label="t('video.common.nextPage')"
              :disabled="!hasMoreTags || tagsSearchQuery.isFetching.value"
              @click="urlState.state.page = urlState.state.page + 1"
            />
          </footer>
        </DkElevatedCard>
      </template>

      <template #detail>
        <DkStack
          v-if="
            (tagsSearchQuery.isPending.value && tagsSearchQuery.data.value === undefined && !selectedTagId)
              || (Boolean(selectedTagId) && tagWikiQuery.isLoading.value && !activeTagWiki && !directTagItemFallback)
          "
          gap="md"
        >
          <DkSection>
            <DkSkeletonKeyValue :items="4" :columns="2" />
          </DkSection>
          <DkSkeletonForm :fields="3" />
        </DkStack>

        <DkElevatedCard v-else-if="!selectedTagId" padding="lg">
          <DkEmptyState
            icon="tag"
            :title="t('video.tags.selectPromptTitle')"
            :description="t('video.tags.selectPromptDesc')"
          />
        </DkElevatedCard>

        <DkElevatedCard v-else-if="tagWikiQuery.isError.value && !activeTagWiki" padding="lg">
          <DkQueryError @retry="tagWikiQuery.refetch()" />
        </DkElevatedCard>

        <DkElevatedCard v-else-if="!activeTagWiki && !directTagItemFallback" padding="lg">
          <DkEmptyState
            icon="alert-triangle"
            :title="t('video.tags.notFoundTitle', { id: selectedTagId })"
            :action-label="t('video.common.refresh')"
            @action="refreshSelectedTag()"
          />
        </DkElevatedCard>

        <DkStageTransition
          v-else
          :stage-key="selectedTagId ?? 'none'"
          :appear="hasSwitchedTag"
          layout="block"
        >
          <DkStack gap="md" class="dk-tag-detail">
            <!-- Overview & Multilingual Names -->
            <DkSection :busy="tagWikiQuery.isFetching.value">
              <template #header>
                <DkStack direction="row" gap="sm" align="center">
                  <DkMediaThumb
                    v-if="activeTagWiki?.coverKey"
                    :src="activeTagWiki.coverKey"
                    :alt="activeTagWiki.displayName"
                    :width="56"
                    :height="56"
                    rounded="md"
                  />
                  <DkStack gap="xs">
                    <DkStack direction="row" gap="xs" align="center" wrap>
                      <DkBadge tone="primary" size="sm" class="dk-tabular">#{{ activeTagWiki?.tagId ?? directTagItemFallback?.tagId }}</DkBadge>
                      <DkBadge tone="neutral" size="sm">{{ activeTagWiki?.defaultLocale ?? directTagItemFallback?.defaultLocale }}</DkBadge>
                      <DkBadge v-if="activeTagWiki?.manualLocked" tone="warning" icon="lock" size="sm">
                        {{ t('video.tags.manualLockedBadge') }}
                      </DkBadge>
                      <DkBadge v-if="activeTagWiki?.heatLocked" tone="warning" icon="zap" size="sm">
                        {{ t('video.tags.heatLockedBadge') }}
                      </DkBadge>
                      <DkBadge v-if="activeTagWiki?.mergedIntoTagId" tone="info" icon="link" size="sm" class="dk-tabular">
                        {{ t('video.tags.mergedIntoBadge', { target: activeTagWiki.mergedIntoTagId }) }}
                      </DkBadge>
                    </DkStack>
                    <h2 class="dk-detail-title">
                      {{ activeTagWiki?.displayName ?? directTagItemFallback?.displayName }}
                    </h2>
                  </DkStack>
                </DkStack>
              </template>
              <template v-if="canModerateTags" #actions>
                <DkStack direction="row" gap="xs">
                  <DkButton
                    variant="tonal"
                    size="sm"
                    icon="edit"
                    :disabled="Boolean(activeTagWiki?.mergedIntoTagId)"
                    @click="openEditNamesDialog"
                  >
                    {{ t('video.tags.editNamesAction') }}
                  </DkButton>
                  <DkButton
                    variant="danger"
                    size="sm"
                    icon="trash"
                    @click="deleteTagDialogOpen = true"
                  >
                    {{ t('video.tags.deleteTagAction') }}
                  </DkButton>
                </DkStack>
              </template>

              <p v-if="activeTagWiki?.wikiSummary" class="dk-wiki-summary">
                {{ activeTagWiki.wikiSummary }}
              </p>

              <DkGrid :cols="2" gap="sm">
                <DkTonalRow>
                  <DkText variant="label" tone="muted">{{ t('video.tags.usageLabel') }}</DkText>
                  <strong class="dk-tabular">{{ formatNumber(activeTagWiki?.usageCount ?? directTagItemFallback?.usageCount ?? 0) }}</strong>
                </DkTonalRow>
                <DkTonalRow>
                  <DkText variant="label" tone="muted">{{ t('video.tags.subscribersLabel') }}</DkText>
                  <strong class="dk-tabular">{{ formatNumber(activeTagWiki?.subscriberCount ?? directTagItemFallback?.subscriberCount ?? 0) }}</strong>
                </DkTonalRow>
                <DkTonalRow>
                  <DkText variant="label" tone="muted">{{ t('video.tags.featuredCountLabel') }}</DkText>
                  <strong class="dk-tabular">{{ formatNumber(activeTagWiki?.featuredCount ?? draftFeaturedWorks.length) }}</strong>
                </DkTonalRow>
                <DkTonalRow>
                  <DkText variant="label" tone="muted">{{ t('video.tags.updatedLabel') }}</DkText>
                  <span>{{ formatDateTime(activeTagWiki?.updatedAt ?? directTagItemFallback?.updatedAt) }}</span>
                </DkTonalRow>
              </DkGrid>

              <DkStack gap="sm">
                <DkText variant="label" tone="muted">{{ t('video.tags.localizedNamesLabel') }}</DkText>
                <DkStack gap="sm">
                  <DkTonalRow
                    v-for="entry in (activeTagWiki?.names ?? directTagItemFallback?.names ?? [])"
                    :key="entry.locale"
                  >
                    <DkStack direction="row" gap="sm" align="center">
                      <DkBadge tone="neutral" size="sm">{{ entry.locale }}</DkBadge>
                      <DkText as="strong" variant="body-strong">{{ entry.primaryName }}</DkText>
                    </DkStack>
                    <DkStack v-if="entry.aliases && entry.aliases.length > 0" direction="row" gap="xs" align="center" wrap>
                      <DkBadge v-for="alias in entry.aliases" :key="alias" tone="neutral" size="sm">
                        {{ alias }}
                      </DkBadge>
                    </DkStack>
                  </DkTonalRow>
                </DkStack>
              </DkStack>
            </DkSection>

            <!-- Multilingual Tag Wiki Editor & Revisions -->
            <DkSection :busy="savingWiki">
              <template #header>
                <DkStack direction="row" gap="sm" align="center">
                  <DkIcon name="book-open" :size="17" />
                  <DkText as="h3" variant="section-title">{{ t('video.tags.wikiSectionTitle') }}</DkText>
                </DkStack>
              </template>
              <template #actions>
                <DkButton
                  variant="text"
                  size="sm"
                  icon="clock"
                  @click="showRevisions = !showRevisions"
                >
                  {{ showRevisions ? t('video.tags.hideRevisions') : t('video.tags.showRevisions') }}
                </DkButton>
              </template>

              <DkStack gap="md">
                <DkTabs v-model="wikiLocaleTab" :items="wikiLocaleTabs" :label="t('video.tags.wikiSectionTitle')" />
                <DkField
                  v-model="wikiForm.summaries[wikiLocaleTab]"
                  :label="t('video.tags.wikiSummaryLabel', { locale: wikiLocaleTab })"
                  :maxlength="300"
                  :disabled="!canModerateTags || Boolean(activeTagWiki?.mergedIntoTagId)"
                />
                <DkField
                  v-model="wikiForm.descriptions[wikiLocaleTab]"
                  type="textarea"
                  :rows="4"
                  :label="t('video.tags.wikiDescLabel', { locale: wikiLocaleTab })"
                  :maxlength="10000"
                  :disabled="!canModerateTags || Boolean(activeTagWiki?.mergedIntoTagId)"
                />
                <AdminAssetUploader
                  v-model="wikiForm.coverKey"
                  purpose="topic-cover"
                  :label="t('video.tags.wikiCoverLabel')"
                  :disabled="!canModerateTags || Boolean(activeTagWiki?.mergedIntoTagId)"
                />
                <DkField
                  v-model="wikiForm.editComment"
                  :label="t('video.tags.wikiEditCommentLabel')"
                  :placeholder="t('video.tags.wikiEditCommentPlaceholder')"
                  :maxlength="200"
                  :disabled="!canModerateTags || Boolean(activeTagWiki?.mergedIntoTagId)"
                />
                <DkStack direction="row" justify="end">
                  <DkButton
                    variant="filled"
                    size="sm"
                    icon="check"
                    :loading="savingWiki"
                    :disabled="!canModerateTags || Boolean(activeTagWiki?.mergedIntoTagId)"
                    @click="handleSaveWiki"
                  >
                    {{ t('video.tags.saveWikiAction') }}
                  </DkButton>
                </DkStack>

                <DkStack v-if="showRevisions" gap="sm">
                  <DkText variant="label" tone="muted">{{ t('video.tags.revisionsHeading') }}</DkText>
                  <DkSkeleton v-if="tagWikiRevisionsQuery.isFetching.value" variant="queue" :lines="3" />
                  <DkText
                    v-else-if="(tagWikiRevisionsQuery.data.value ?? []).length === 0"
                    variant="caption"
                    tone="muted"
                  >
                    {{ t('video.tags.revisionsEmpty') }}
                  </DkText>
                  <DkTonalRow
                    v-for="rev in (tagWikiRevisionsQuery.data.value ?? [])"
                    :key="rev.revisionNumber"
                  >
                    <DkStack gap="xs">
                      <DkStack direction="row" gap="xs" align="center" wrap>
                        <DkBadge tone="primary" size="sm" class="dk-tabular">r{{ rev.revisionNumber }}</DkBadge>
                        <DkText variant="body-strong">{{ rev.editComment || t('video.tags.noEditComment') }}</DkText>
                      </DkStack>
                      <DkText variant="caption" tone="muted">{{ rev.editorAccountId }}</DkText>
                    </DkStack>
                    <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(rev.createdAt) }}</DkText>
                  </DkTonalRow>
                </DkStack>
              </DkStack>
            </DkSection>

            <DkGrid :cols="2" gap="lg">
              <!-- 1. Lock / Unlock Governance -->
              <DkSection :busy="lockBusy">
                <template #header>
                  <DkStack direction="row" gap="sm" align="center">
                    <DkIcon :name="activeTagWiki?.locked ? 'lock' : 'unlock'" :size="17" />
                    <DkText as="h3" variant="section-title">{{ t('video.tags.lockSectionTitle') }}</DkText>
                  </DkStack>
                </template>
                <template #actions>
                  <DkBadge :tone="activeTagWiki?.locked ? 'warning' : 'success'" size="sm">
                    {{ activeTagWiki?.locked ? t('video.tags.lockedBadge') : t('video.tags.unlockedBadge') }}
                  </DkBadge>
                </template>

                <DkText v-if="activeTagWiki?.lockReason" as="p" variant="caption" tone="muted">
                  {{ t('video.tags.lockReasonCurrent', { reason: activeTagWiki.lockReason }) }}
                </DkText>

                <DkField
                  v-model="lockReasonInput"
                  :label="t('video.tags.lockReasonLabel')"
                  :placeholder="t('video.tags.lockReasonPlaceholder')"
                  :maxlength="200"
                  :disabled="!canModerateTags"
                  :supporting-text="`${lockReasonRunes} / 200`"
                  :error="lockReasonRunes > 200 ? `${lockReasonRunes} / 200` : undefined"
                />

                <DkStack direction="row" gap="sm" justify="end" wrap>
                  <DkButton
                    v-if="activeTagWiki?.locked"
                    variant="tonal"
                    size="sm"
                    icon="unlock"
                    :loading="lockBusy"
                    :disabled="!canModerateTags"
                    @click="handleUnlockTag"
                  >
                    {{ t('video.tags.unlockAction') }}
                  </DkButton>
                  <DkButton
                    variant="filled"
                    size="sm"
                    icon="lock"
                    :loading="lockBusy"
                    :disabled="!canModerateTags || lockReasonRunes > 200"
                    @click="handleLockTag"
                  >
                    {{ t('video.tags.lockAction') }}
                  </DkButton>
                </DkStack>
              </DkSection>

              <!-- 2. Alias Merge / Unmerge (Searchable Tag Picker) -->
              <DkSection :busy="mergeBusy">
                <template #header>
                  <DkStack direction="row" gap="sm" align="center">
                    <DkIcon name="link" :size="17" />
                    <DkText as="h3" variant="section-title">{{ t('video.tags.mergeSectionTitle') }}</DkText>
                  </DkStack>
                </template>

                <DkBanner v-if="activeTagWiki?.mergedIntoTagId" tone="info" icon="link">
                  {{ t('video.tags.mergedRedirectHint', { target: activeTagWiki.mergedIntoTagId }) }}
                  <template #actions>
                    <DkButton
                      variant="text"
                      size="sm"
                      icon="external-link"
                      @click="selectTag(activeTagWiki.mergedIntoTagId!)"
                    >
                      #{{ activeTagWiki.mergedIntoTagId }}
                    </DkButton>
                    <DkButton
                      variant="tonal"
                      size="sm"
                      icon="rotate-ccw"
                      :loading="mergeBusy"
                      :disabled="!canModerateTags"
                      @click="handleUnmergeTag()"
                    >
                      {{ t('video.tags.unmergeAction') }}
                    </DkButton>
                  </template>
                </DkBanner>

                <DkStack gap="xs">
                  <DkTonalRow v-if="pickedMergeTarget">
                    <DkText variant="body-strong">#{{ pickedMergeTarget.tagId }} · {{ pickedMergeTarget.displayName }}</DkText>
                    <DkStack direction="row" gap="xs">
                      <DkButton variant="text" size="sm" icon="x" @click="pickedMergeTarget = null">
                        {{ t('video.common.clear') }}
                      </DkButton>
                      <DkButton variant="warning" size="sm" icon="link" :loading="mergeBusy" @click="requestMerge">
                        {{ t('video.tags.mergeAction') }}
                      </DkButton>
                    </DkStack>
                  </DkTonalRow>
                  <template v-else>
                    <DkField
                      v-model="mergeSearchInput"
                      type="search"
                      :label="t('video.tags.mergeTargetLabel')"
                      :placeholder="t('video.tags.pickTagPlaceholder')"
                      :disabled="!canModerateTags"
                      @enter="requestMerge"
                    />
                    <DkStack v-if="mergeCandidates.length > 0" gap="xs" class="dk-picker-candidates">
                      <DkTonalRow
                        v-for="cand in mergeCandidates"
                        :key="cand.tagId"
                        interactive
                        @click="pickedMergeTarget = cand; mergeSearchInput = ''"
                      >
                        <DkText variant="body">#{{ cand.tagId }} · {{ cand.displayName }}</DkText>
                        <DkBadge tone="neutral" size="sm">{{ cand.displayLocale }}</DkBadge>
                      </DkTonalRow>
                    </DkStack>
                  </template>
                </DkStack>

                <DkBanner v-if="lastMergeResult" tone="success">
                  {{
                    t('video.tags.mergeResultNote', {
                      source: lastMergeResult.sourceTagId,
                      target: lastMergeResult.canonicalTagId,
                      aliases: lastMergeResult.repointedAliasCount,
                      subscribers: lastMergeResult.movedSubscribers,
                    })
                  }}
                </DkBanner>

                <DkStack v-if="(activeTagWiki?.synonyms?.length ?? 0) > 0" gap="sm">
                  <DkText variant="label" tone="muted">{{ t('video.tags.synonymsLabel') }}</DkText>
                  <DkStack gap="sm">
                    <DkTonalRow v-for="syn in activeTagWiki!.synonyms" :key="syn.tagId">
                      <DkButton variant="text" size="sm" @click="selectTag(syn.tagId)">
                        #{{ syn.tagId }} · {{ syn.displayName }}
                      </DkButton>
                      <DkButton
                        v-if="canModerateTags"
                        variant="text"
                        size="sm"
                        icon="rotate-ccw"
                        :loading="mergeBusy"
                        @click="handleUnmergeTag(syn.tagId)"
                      >
                        {{ t('video.tags.unmergeAction') }}
                      </DkButton>
                    </DkTonalRow>
                  </DkStack>
                </DkStack>
              </DkSection>
            </DkGrid>

            <!-- 3. Parent Hierarchy DAG Editor (Searchable Tag Picker) -->
            <DkSection :busy="parentBusy">
              <template #header>
                <DkStack direction="row" gap="sm" align="center">
                  <DkIcon name="layers" :size="17" />
                  <DkText as="h3" variant="section-title">{{ t('video.tags.hierarchyTitle') }}</DkText>
                </DkStack>
              </template>
              <template #actions>
                <DkBadge tone="neutral" size="sm" class="dk-tabular">
                  {{ t('video.tags.hierarchySummary', { parents: activeTagWiki?.parents.length ?? 0, children: activeTagWiki?.children.length ?? 0 }) }}
                </DkBadge>
              </template>

              <DkStack gap="xs">
                <DkTonalRow v-if="pickedParentTag">
                  <DkText variant="body-strong">#{{ pickedParentTag.tagId }} · {{ pickedParentTag.displayName }}</DkText>
                  <DkStack direction="row" gap="xs">
                    <DkButton variant="text" size="sm" icon="x" @click="pickedParentTag = null">
                      {{ t('video.common.clear') }}
                    </DkButton>
                    <DkButton
                      variant="filled"
                      size="sm"
                      icon="plus"
                      :loading="parentBusy"
                      :disabled="!canModerateTags || Boolean(activeTagWiki?.mergedIntoTagId)"
                      @click="handleAddParent"
                    >
                      {{ t('video.tags.addParentAction') }}
                    </DkButton>
                  </DkStack>
                </DkTonalRow>
                <template v-else>
                  <DkField
                    v-model="parentSearchInput"
                    type="search"
                    :label="t('video.tags.parentIdLabel')"
                    :placeholder="t('video.tags.pickTagPlaceholder')"
                    :disabled="!canModerateTags || Boolean(activeTagWiki?.mergedIntoTagId)"
                    @enter="handleAddParent"
                  />
                  <DkStack v-if="parentCandidates.length > 0" gap="xs" class="dk-picker-candidates">
                    <DkTonalRow
                      v-for="cand in parentCandidates"
                      :key="cand.tagId"
                      interactive
                      @click="pickedParentTag = cand; parentSearchInput = ''"
                    >
                      <DkText variant="body">#{{ cand.tagId }} · {{ cand.displayName }}</DkText>
                      <DkBadge tone="neutral" size="sm">{{ cand.displayLocale }}</DkBadge>
                    </DkTonalRow>
                  </DkStack>
                </template>
              </DkStack>

              <DkGrid :cols="2" gap="lg">
                <DkStack gap="sm">
                  <DkText variant="label" tone="muted">{{ t('video.tags.parentsLabel') }}</DkText>
                  <DkText v-if="(activeTagWiki?.parents.length ?? 0) === 0" as="p" variant="caption" tone="muted">
                    {{ t('video.tags.noParents') }}
                  </DkText>
                  <DkStack v-else gap="sm">
                    <DkTonalRow v-for="parent in activeTagWiki!.parents" :key="parent.tagId">
                      <DkButton variant="text" size="sm" @click="selectTag(parent.tagId)">
                        #{{ parent.tagId }} · {{ parent.displayName }}
                      </DkButton>
                      <DkButton
                        v-if="canModerateTags"
                        variant="text"
                        size="sm"
                        icon="x"
                        :loading="parentBusy"
                        @click="handleRemoveParent(parent.tagId)"
                      >
                        {{ t('video.tags.detachParentAction') }}
                      </DkButton>
                    </DkTonalRow>
                  </DkStack>
                </DkStack>

                <DkStack gap="sm">
                  <DkText variant="label" tone="muted">{{ t('video.tags.childrenLabel') }}</DkText>
                  <DkText v-if="(activeTagWiki?.children.length ?? 0) === 0" as="p" variant="caption" tone="muted">
                    {{ t('video.tags.noChildren') }}
                  </DkText>
                  <DkStack v-else direction="row" gap="xs" align="center" wrap>
                    <DkButton
                      v-for="child in activeTagWiki!.children"
                      :key="child.tagId"
                      variant="tonal" size="sm"
                      @click="selectTag(child.tagId)"
                    >
                      <span class="dk-tabular">#{{ child.tagId }}</span>
                      <span>{{ child.displayName }}</span>
                    </DkButton>
                  </DkStack>
                </DkStack>
              </DkGrid>
            </DkSection>

            <!-- 4. Featured Works Curation (AdminWorkPicker) -->
            <DkSection
              :description="t('video.tags.featuredDesc')"
              :busy="tagFeaturedWorksQuery.isFetching.value && tagFeaturedWorksQuery.data.value !== undefined"
            >
              <template #header>
                <DkStack direction="row" gap="sm" align="center">
                  <DkIcon name="sparkles" :size="17" />
                  <DkText as="h3" variant="section-title">{{ t('video.tags.featuredTitle') }}</DkText>
                </DkStack>
              </template>
              <template v-if="canModerateTags" #actions>
                <DkButton
                  variant="filled"
                  size="sm"
                  icon="check"
                  :loading="featuredSaving"
                  :disabled="!tagFeaturedWorksQuery.isSuccess.value || tagFeaturedWorksQuery.isFetching.value || Boolean(activeTagWiki?.mergedIntoTagId)"
                  @click="handleSaveFeaturedWorks"
                >
                  {{ t('video.tags.saveFeaturedAction') }}
                </DkButton>
              </template>

              <DkStack gap="sm">
                <AdminWorkPicker
                  v-model="pickedFeaturedWorkId"
                  :label="t('video.tags.pickFeaturedWorkLabel')"
                  :disabled="!canModerateTags || Boolean(activeTagWiki?.mergedIntoTagId)"
                  @select="hit => { pickedFeaturedWork = hit }"
                />
                <DkStack v-if="pickedFeaturedWork" direction="row" justify="end">
                  <DkButton variant="tonal" size="sm" icon="plus" @click="addPickedFeaturedWork">
                    {{ t('video.tags.addFeaturedBtn') }}
                  </DkButton>
                </DkStack>
              </DkStack>

              <DkQueryError v-if="tagFeaturedWorksQuery.isError.value" @retry="tagFeaturedWorksQuery.refetch()" />
              <DkSkeleton
                v-else-if="tagFeaturedWorksQuery.isPending.value && tagFeaturedWorksQuery.data.value === undefined"
                variant="queue"
                :lines="2"
              />
              <DkEmptyState
                v-else-if="draftFeaturedWorks.length === 0"
                icon="sparkles"
                :title="t('video.tags.featuredEmpty')"
              />

              <DkStack v-else gap="sm">
                <DkTonalRow
                  v-for="(work, idx) in draftFeaturedWorks"
                  :key="`${work.kind}:${work.id}`"
                >
                  <div class="dk-featured-row__left">
                    <DkBadge tone="primary" size="sm" class="dk-tabular">#{{ work.order }}</DkBadge>
                    <DkBadge tone="neutral" size="sm">{{ te(null, work.kind) }}</DkBadge>
                    <DkStack gap="xs">
                      <DkText v-if="work.title" variant="body-strong" truncate>{{ work.title }}</DkText>
                      <DkText as="code" variant="mono" tone="muted" class="dk-break-all">{{ work.id }}</DkText>
                    </DkStack>
                  </div>
                  <DkStack v-if="canModerateTags" direction="row" gap="xs" align="center">
                    <DkIconButton
                      icon="chevron-left"
                      :label="t('video.tags.moveEarlier')"
                      :disabled="idx === 0"
                      @click="moveFeaturedItem(idx, -1)"
                    />
                    <DkIconButton
                      icon="chevron-right"
                      :label="t('video.tags.moveLater')"
                      :disabled="idx === draftFeaturedWorks.length - 1"
                      @click="moveFeaturedItem(idx, 1)"
                    />
                    <DkButton
                      variant="danger"
                      size="sm"
                      icon="trash"
                      :loading="removingWorkKey === `${work.kind}:${work.id}`"
                      @click="requestRemoveFeatured(work.kind, work.id)"
                    >
                      {{ t('video.common.delete') }}
                    </DkButton>
                  </DkStack>
                </DkTonalRow>
              </DkStack>
            </DkSection>
          </DkStack>
        </DkStageTransition>
      </template>
    </DkMasterDetailLayout>

    <!-- Create Multilingual Tag Dialog -->
    <DkDialog
      v-model:open="createTagOpen"
      :title="t('video.tags.createDialogTitle')"
      size="lg"
    >
      <DkStack gap="md">
        <DkSelect
          v-model="createForm.defaultLocale"
          :label="t('video.tags.defaultLocaleLabel')"
          :options="localeOptions"
        />
        <DkStack v-for="loc in LOCALE_CODES" :key="loc" gap="xs">
          <DkText variant="label" tone="muted">{{ loc }}</DkText>
          <DkGrid :cols="2" gap="sm">
            <DkField
              v-model="createForm.entries[loc].primaryName"
              :label="t('video.tags.primaryNameLabel')"
              :maxlength="40"
            />
            <DkField
              v-model="createForm.entries[loc].aliases"
              :label="t('video.tags.aliasesCsvLabel')"
            />
          </DkGrid>
        </DkStack>
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="createTagOpen = false">{{ t('video.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="plus" :loading="creatingTag" @click="submitCreateTag">
          {{ t('video.tags.createTagAction') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Edit 5-Locale Names & Aliases Dialog -->
    <DkDialog
      v-model:open="editNamesOpen"
      :title="t('video.tags.editNamesDialogTitle')"
      size="lg"
    >
      <DkStack gap="md">
        <DkSelect
          v-model="editNamesForm.defaultLocale"
          :label="t('video.tags.defaultLocaleLabel')"
          :options="localeOptions"
        />
        <DkStack v-for="loc in LOCALE_CODES" :key="loc" gap="xs">
          <DkText variant="label" tone="muted">{{ loc }}</DkText>
          <DkGrid :cols="2" gap="sm">
            <DkField
              v-model="editNamesForm.entries[loc].primaryName"
              :label="t('video.tags.primaryNameLabel')"
              :maxlength="40"
            />
            <DkField
              v-model="editNamesForm.entries[loc].aliases"
              :label="t('video.tags.aliasesCsvLabel')"
            />
          </DkGrid>
        </DkStack>
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="editNamesOpen = false">{{ t('video.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="savingNames" @click="submitEditNames">
          {{ t('video.tags.saveNamesAction') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkConfirmDangerDialog
      v-model:open="mergeOpen"
      :title="t('video.tags.mergeAction')"
      :impact-summary="mergeRequest ? t('video.tags.mergeImpact', { source: mergeRequest.source, target: mergeRequest.target }) : ''"
      :require-reason="false"
      :loading="mergeBusy"
      :confirm-label="t('video.tags.mergeAction')"
      :cancel-label="t('video.common.cancel')"
      @confirm="handleMergeTag"
    />
    <DkConfirmDangerDialog
      v-model:open="removeFeaturedOpen"
      :title="t('video.tags.featuredTitle')"
      :description="removeFeaturedTarget ? '#' + removeFeaturedTarget.id + ' · ' + removeFeaturedTarget.kind + '/' + removeFeaturedTarget.workId : ''"
      :require-reason="false"
      :cancel-label="t('video.common.cancel')"
      :confirm-label="t('video.common.delete')"
      :loading="Boolean(removingWorkKey)"
      @confirm="confirmRemoveFeatured"
    />
    <DkConfirmDangerDialog
      v-model:open="deleteTagDialogOpen"
      :title="t('video.tags.deleteConfirmTitle')"
      :impact-summary="t('video.tags.deleteConfirmImpact', { id: selectedTagId ?? 0, name: activeTagWiki?.displayName ?? directTagItemFallback?.displayName ?? '' })"
      confirm-keyword="DELETE"
      :require-reason="false"
      :keyword-label="t('video.common.confirmKeywordLabel')"
      :confirm-label="t('video.tags.deleteTagAction')"
      :cancel-label="t('video.common.cancel')"
      :loading="deletingTag"
      @confirm="confirmDeleteTag"
    />
  </DkWorkPage>
</template>

<style scoped>
.dk-list-card {
  position: relative;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-list-card__head {
  padding: 2px 4px;
}

.dk-tag-list {
  display: flex;
  flex-direction: column;
  gap: 7px;
  max-height: 620px;
  overflow-y: auto;
}

.dk-tag-list-row__main {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
  flex: 1 1 auto;
}

.dk-tag-list-row__title-line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.dk-tag-id {
  font-size: var(--dk-text-2xs);
  font-weight: var(--dk-weight-semibold);
  color: var(--md-sys-color-primary);
}

.dk-tag-name {
  font-size: var(--dk-text-body);
  font-weight: var(--dk-weight-semibold);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-tag-list-row__sub {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  font-size: var(--dk-text-2xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-tag-list-row__badges {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
  flex-shrink: 0;
}

.dk-pager {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}

.dk-pager-num {
  min-width: 28px;
  text-align: center;
  font-size: var(--dk-text-xs);
  font-weight: var(--dk-weight-semibold);
}

.dk-detail-title {
  margin: 0;
  font-size: var(--dk-text-lg);
  font-weight: var(--dk-weight-bold);
}

.dk-wiki-summary {
  margin: 0;
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
  font-size: var(--dk-text-body);
  line-height: var(--dk-leading-normal);
}

.dk-picker-candidates {
  max-height: 200px;
  overflow-y: auto;
}

.dk-featured-row__left {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: 1 1 auto;
}

.dk-break-all {
  word-break: break-all;
}
</style>
