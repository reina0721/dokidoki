<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast, useUrlTableState } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkQueryError,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkIcon,
  DkLinearProgress,
  DkSelect,
  DkSkeleton,
  DkSplitReviewPane,
  DkStageTransition,
  DkTonalRow,
  useToast,
  type DkSelectOption,
} from '@dokidoki/ui'
import { computed, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  isValidWorkKind,
  TAG_WORK_KINDS,
  type TagFeaturedWorkInput,
  type TagItem,
  type TagMergeResult,
} from '../../api/videoApi.ts'
import {
  useTagFeaturedWorksQuery,
  useTagsSearchPagedQuery,
  useTagWikiQuery,
  useVideoApi,
} from '../../composables/useVideoQueries.ts'

interface DraftFeaturedWork {
  kind: string
  id: string
  order: number
  title?: string
}

const { t, formatDateTime, formatNumber } = useConsoleI18n()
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

const directTagIdJumpInput = ref('')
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

const tagList = computed<TagItem[]>(() => [...(tagsSearchQuery.data.value?.items ?? [])])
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

async function jumpToTagById() {
  const id = parsePositiveId(directTagIdJumpInput.value)
  if (id === null) {
    toast.warning(t('video.tags.invalidTagId'))
    return
  }
  try {
    const fetched = await api.getTagById(id)
    selectTag(fetched.tagId)
    directTagItemFallback.value = fetched
    directTagIdJumpInput.value = ''
  } catch (err) {
    reportApiErrorToast(err, t('video.tags.lookupFailed'))
  }
}

async function refreshSelectedTag() {
  await Promise.all([
    tagsSearchQuery.refetch(),
    tagWikiQuery.refetch(),
    tagFeaturedWorksQuery.refetch(),
  ])
}

// ---------------------------------------------------------------------------
// 1. Lock / Unlock Tag (PUT & DELETE /api/v1/admin/tags/{tagId}/lock)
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
// 2. Synonym Merge / Unmerge (POST & DELETE /api/v1/admin/tags/{tagId}/merge)
// ---------------------------------------------------------------------------
const mergeTargetIdInput = ref('')
const mergeBusy = ref(false)
const mergeOpen = ref(false)
const mergeRequest = ref<{ source: number; target: number } | null>(null)

function requestMerge() {
  const source = selectedTagId.value
  const target = parsePositiveId(mergeTargetIdInput.value)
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
    mergeTargetIdInput.value = ''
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
// 3. Parent Hierarchy DAG Editor (PUT & DELETE /api/v1/admin/tags/{tagId}/parents/{parentTagId})
// ---------------------------------------------------------------------------
const parentTagIdInput = ref('')
const parentBusy = ref(false)

async function handleAddParent() {
  const id = selectedTagId.value
  if (!id || !canModerateTags.value) return
  const parentId = parsePositiveId(parentTagIdInput.value)
  if (parentId === null || parentId === id) {
    toast.warning(t('video.tags.invalidParentId'))
    return
  }
  parentBusy.value = true
  try {
    await api.addTagParent(id, parentId)
    parentTagIdInput.value = ''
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
// 4. Featured Works Curation (PUT /featured & DELETE /featured/{kind}/{workId})
// ---------------------------------------------------------------------------
const draftFeaturedWorks = ref<DraftFeaturedWork[]>([])
const featuredSaving = ref(false)
const removingWorkKey = ref<string | null>(null)

const newFeaturedForm = reactive({
  kind: 'video',
  id: '',
  order: '',
})

const workKindOptions = computed<DkSelectOption[]>(() =>
  TAG_WORK_KINDS.map(k => ({ value: k, label: k })),
)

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

function addFeaturedDraftItem() {
  const kind = newFeaturedForm.kind.trim().toLowerCase()
  const id = newFeaturedForm.id.trim()
  if (!isValidWorkKind(kind) || !id) {
    toast.warning(t('video.tags.invalidFeaturedWork'))
    return
  }
  const existingIdx = draftFeaturedWorks.value.findIndex(w => w.kind === kind && w.id === id)
  const orderParsed = Number.parseInt(newFeaturedForm.order.trim(), 10)
  const order = Number.isInteger(orderParsed) && orderParsed > 0
    ? orderParsed
    : draftFeaturedWorks.value.length + 1

  if (existingIdx >= 0) {
    draftFeaturedWorks.value[existingIdx]!.order = order
  } else {
    draftFeaturedWorks.value.push({ kind, id, order })
  }
  newFeaturedForm.id = ''
  newFeaturedForm.order = ''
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
// 5. Delete Tag (DELETE /api/v1/admin/tags/{tagId})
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
      <div class="dk-jump-box">
        <DkField
          v-model="directTagIdJumpInput"
          type="number"
          :placeholder="t('video.tags.jumpIdPlaceholder')"
          @enter="jumpToTagById"
        />
        <DkButton variant="tonal" size="sm" icon="search" @click="jumpToTagById">
          {{ t('video.tags.jumpAction') }}
        </DkButton>
      </div>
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

    <DkSplitReviewPane list-width="360px" min-height="600px">
      <template #list>
        <DkElevatedCard padding="sm" class="dk-list-card">
          <DkLinearProgress
            v-if="tagsSearchQuery.isFetching.value && tagList.length > 0"
            attached="top"
          />
          <div class="dk-list-card__head">
            <span class="dk-meta-label dk-tabular">
              {{ t('video.tags.listCount', { shown: tagList.length, total: totalTags }) }}
            </span>
          </div>

          <DkQueryError v-if="tagsSearchQuery.isError.value" @retry="tagsSearchQuery.refetch()" />
          <DkSkeleton
            v-else-if="tagsSearchQuery.isLoading.value && tagList.length === 0"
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
            <DkTonalRow
              v-for="tag in tagList"
              :key="tag.tagId"
              interactive
              :action-label="tag.displayName"
              :pressed="selectedTagId === tag.tagId"
              class="dk-tag-list-row"
              :class="{ 'dk-tag-list-row--active': selectedTagId === tag.tagId }"
              @click="selectTag(tag.tagId)"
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
              <div class="dk-tag-list-row__badges">
                <DkBadge v-if="tag.locked" tone="warning" icon="lock" size="sm">
                  {{ t('video.tags.lockedBadge') }}
                </DkBadge>
                <DkBadge v-if="tag.mergedIntoTagId" tone="info" size="sm" class="dk-tabular">
                  → #{{ tag.mergedIntoTagId }}
                </DkBadge>
              </div>
            </DkTonalRow>
          </div>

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
        <DkElevatedCard v-if="!selectedTagId" padding="lg">
          <DkEmptyState
            icon="tag"
            :title="t('video.tags.selectPromptTitle')"
            :description="t('video.tags.selectPromptDesc')"
          />
        </DkElevatedCard>

        <DkSkeleton
          v-else-if="tagWikiQuery.isLoading.value && !activeTagWiki && !directTagItemFallback"
          variant="detail"
          :lines="4"
        />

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
          <div class="dk-tag-detail">
            <!-- Overview & Multilingual Names -->
            <DkElevatedCard padding="md" class="dk-card-stack dk-progress-card">
              <DkLinearProgress v-if="tagWikiQuery.isFetching.value" attached="top" />
              <div class="dk-section-head">
                <div class="dk-detail-title-wrap">
                  <div class="dk-chip-list">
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
                  </div>
                  <h2 class="dk-detail-title">
                    {{ activeTagWiki?.displayName ?? directTagItemFallback?.displayName }}
                  </h2>
                </div>

                <DkButton
                  v-if="canModerateTags"
                  variant="danger"
                  size="sm"
                  icon="trash"
                  @click="deleteTagDialogOpen = true"
                >
                  {{ t('video.tags.deleteTagAction') }}
                </DkButton>
              </div>

              <p v-if="activeTagWiki?.wikiSummary" class="dk-wiki-summary">
                {{ activeTagWiki.wikiSummary }}
              </p>

              <div class="dk-stats-strip">
                <DkTonalRow>
                  <span class="dk-meta-label">{{ t('video.tags.usageLabel') }}</span>
                  <strong class="dk-tabular">{{ formatNumber(activeTagWiki?.usageCount ?? directTagItemFallback?.usageCount ?? 0) }}</strong>
                </DkTonalRow>
                <DkTonalRow>
                  <span class="dk-meta-label">{{ t('video.tags.subscribersLabel') }}</span>
                  <strong class="dk-tabular">{{ formatNumber(activeTagWiki?.subscriberCount ?? directTagItemFallback?.subscriberCount ?? 0) }}</strong>
                </DkTonalRow>
                <DkTonalRow>
                  <span class="dk-meta-label">{{ t('video.tags.featuredCountLabel') }}</span>
                  <strong class="dk-tabular">{{ formatNumber(activeTagWiki?.featuredCount ?? draftFeaturedWorks.length) }}</strong>
                </DkTonalRow>
                <DkTonalRow>
                  <span class="dk-meta-label">{{ t('video.tags.updatedLabel') }}</span>
                  <span>{{ formatDateTime(activeTagWiki?.updatedAt ?? directTagItemFallback?.updatedAt) }}</span>
                </DkTonalRow>
              </div>

              <div class="dk-names-section">
                <span class="dk-meta-label">{{ t('video.tags.localizedNamesLabel') }}</span>
                <div class="dk-names-list">
                  <DkTonalRow
                    v-for="entry in (activeTagWiki?.names ?? directTagItemFallback?.names ?? [])"
                    :key="entry.locale"
                  >
                    <div class="dk-name-entry">
                      <DkBadge tone="neutral" size="sm">{{ entry.locale }}</DkBadge>
                      <strong class="dk-name-entry__primary">{{ entry.primaryName }}</strong>
                    </div>
                    <div v-if="entry.aliases && entry.aliases.length > 0" class="dk-chip-list">
                      <DkBadge v-for="alias in entry.aliases" :key="alias" tone="neutral" size="sm">
                        {{ alias }}
                      </DkBadge>
                    </div>
                  </DkTonalRow>
                </div>
              </div>
            </DkElevatedCard>

            <div class="dk-gov-grid">
              <!-- 1. Lock / Unlock Governance -->
              <DkElevatedCard padding="md" class="dk-card-stack">
                <div class="dk-section-head">
                  <div class="dk-section-head__title">
                    <DkIcon :name="activeTagWiki?.locked ? 'lock' : 'unlock'" :size="17" />
                    <h3 class="dk-section-title">{{ t('video.tags.lockSectionTitle') }}</h3>
                  </div>
                  <DkBadge :tone="activeTagWiki?.locked ? 'warning' : 'success'" size="sm">
                    {{ activeTagWiki?.locked ? t('video.tags.lockedBadge') : t('video.tags.unlockedBadge') }}
                  </DkBadge>
                </div>

                <p v-if="activeTagWiki?.lockReason" class="dk-muted-copy">
                  {{ t('video.tags.lockReasonCurrent', { reason: activeTagWiki.lockReason }) }}
                </p>

                <DkField
                  v-model="lockReasonInput"
                  :label="t('video.tags.lockReasonLabel')"
                  :placeholder="t('video.tags.lockReasonPlaceholder')"
                  :maxlength="200"
                  :disabled="!canModerateTags"
                  :supporting-text="`${lockReasonRunes} / 200`"
                  :error="lockReasonRunes > 200 ? `${lockReasonRunes} / 200` : undefined"
                />

                <div class="dk-btn-row">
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
                </div>
              </DkElevatedCard>

              <!-- 2. Alias Merge / Unmerge -->
              <DkElevatedCard padding="md" class="dk-card-stack">
                <div class="dk-section-head">
                  <div class="dk-section-head__title">
                    <DkIcon name="link" :size="17" />
                    <h3 class="dk-section-title">{{ t('video.tags.mergeSectionTitle') }}</h3>
                  </div>
                </div>

                <div v-if="activeTagWiki?.mergedIntoTagId" class="dk-merge-banner">
                  <span>
                    {{ t('video.tags.mergedRedirectHint', { target: activeTagWiki.mergedIntoTagId }) }}
                  </span>
                  <div class="dk-btn-row">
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
                  </div>
                </div>

                <div class="dk-inline-form">
                  <DkField
                    v-model="mergeTargetIdInput"
                    type="number"
                    :label="t('video.tags.mergeTargetLabel')"
                    :placeholder="t('video.tags.mergeTargetPlaceholder')"
                    :disabled="!canModerateTags"
                    @enter="requestMerge"
                  />
                  <DkButton
                    variant="warning"
                    size="sm"
                    icon="link"
                    :loading="mergeBusy"
                    :disabled="!canModerateTags || !mergeTargetIdInput.trim()"
                    class="dk-inline-btn"
                    @click="requestMerge"
                  >
                    {{ t('video.tags.mergeAction') }}
                  </DkButton>
                </div>

                <p v-if="lastMergeResult" class="dk-success-note">
                  {{
                    t('video.tags.mergeResultNote', {
                      source: lastMergeResult.sourceTagId,
                      target: lastMergeResult.canonicalTagId,
                      aliases: lastMergeResult.repointedAliasCount,
                      subscribers: lastMergeResult.movedSubscribers,
                    })
                  }}
                </p>

                <div v-if="(activeTagWiki?.synonyms?.length ?? 0) > 0" class="dk-sub-section">
                  <span class="dk-meta-label">{{ t('video.tags.synonymsLabel') }}</span>
                  <div class="dk-item-list">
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
                  </div>
                </div>
              </DkElevatedCard>
            </div>

            <!-- 3. Parent Hierarchy DAG Editor -->
            <DkElevatedCard padding="md" class="dk-card-stack">
              <div class="dk-section-head">
                <div class="dk-section-head__title">
                  <DkIcon name="layers" :size="17" />
                  <h3 class="dk-section-title">{{ t('video.tags.hierarchyTitle') }}</h3>
                </div>
                <DkBadge tone="neutral" size="sm" class="dk-tabular">
                  {{ t('video.tags.hierarchySummary', { parents: activeTagWiki?.parents.length ?? 0, children: activeTagWiki?.children.length ?? 0 }) }}
                </DkBadge>
              </div>

              <div class="dk-inline-form">
                <DkField
                  v-model="parentTagIdInput"
                  type="number"
                  :label="t('video.tags.parentIdLabel')"
                  :placeholder="t('video.tags.parentIdPlaceholder')"
                  :disabled="!canModerateTags || Boolean(activeTagWiki?.mergedIntoTagId)"
                  @enter="handleAddParent"
                />
                <DkButton
                  variant="filled"
                  size="sm"
                  icon="plus"
                  :loading="parentBusy"
                  :disabled="!canModerateTags || !parentTagIdInput.trim() || Boolean(activeTagWiki?.mergedIntoTagId)"
                  class="dk-inline-btn"
                  @click="handleAddParent"
                >
                  {{ t('video.tags.addParentAction') }}
                </DkButton>
              </div>

              <div class="dk-hierarchy-cols">
                <div class="dk-sub-section">
                  <span class="dk-meta-label">{{ t('video.tags.parentsLabel') }}</span>
                  <p v-if="(activeTagWiki?.parents.length ?? 0) === 0" class="dk-muted-copy">
                    {{ t('video.tags.noParents') }}
                  </p>
                  <div v-else class="dk-item-list">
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
                  </div>
                </div>

                <div class="dk-sub-section">
                  <span class="dk-meta-label">{{ t('video.tags.childrenLabel') }}</span>
                  <p v-if="(activeTagWiki?.children.length ?? 0) === 0" class="dk-muted-copy">
                    {{ t('video.tags.noChildren') }}
                  </p>
                  <div v-else class="dk-chip-list">
                    <DkButton
                      v-for="child in activeTagWiki!.children"
                      :key="child.tagId"
                      variant="tonal" size="sm"
                      @click="selectTag(child.tagId)"
                    >
                      <span class="dk-tabular">#{{ child.tagId }}</span>
                      <span>{{ child.displayName }}</span>
                    </DkButton>
                  </div>
                </div>
              </div>
            </DkElevatedCard>

            <!-- 4. Featured Works Curation -->
            <DkElevatedCard padding="md" class="dk-card-stack dk-progress-card">
              <DkLinearProgress
                v-if="tagFeaturedWorksQuery.isFetching.value && draftFeaturedWorks.length > 0"
                attached="top"
              />
              <div class="dk-section-head">
                <div class="dk-section-head__title">
                  <DkIcon name="sparkles" :size="17" />
                  <h3 class="dk-section-title">{{ t('video.tags.featuredTitle') }}</h3>
                </div>
                <DkButton
                  v-if="canModerateTags"
                  variant="filled"
                  size="sm"
                  icon="check"
                  :loading="featuredSaving"
                  :disabled="!tagFeaturedWorksQuery.isSuccess.value || tagFeaturedWorksQuery.isFetching.value || Boolean(activeTagWiki?.mergedIntoTagId)"
                  @click="handleSaveFeaturedWorks"
                >
                  {{ t('video.tags.saveFeaturedAction') }}
                </DkButton>
              </div>

              <p class="dk-muted-copy">{{ t('video.tags.featuredDesc') }}</p>

              <div class="dk-featured-add-row">
                <DkSelect
                  v-model="newFeaturedForm.kind"
                  :label="t('video.tags.workKindLabel')"
                  :options="workKindOptions"
                  :disabled="!canModerateTags || Boolean(activeTagWiki?.mergedIntoTagId)"
                />
                <DkField
                  v-model="newFeaturedForm.id"
                  :label="t('video.tags.workIdLabel')"
                  :placeholder="t('video.tags.workIdPlaceholder')"
                  :disabled="!canModerateTags || Boolean(activeTagWiki?.mergedIntoTagId)"
                  @enter="addFeaturedDraftItem"
                />
                <DkField
                  v-model="newFeaturedForm.order"
                  type="number"
                  :label="t('video.tags.workOrderLabel')"
                  placeholder="1"
                  :disabled="!canModerateTags || Boolean(activeTagWiki?.mergedIntoTagId)"
                />
                <DkButton
                  variant="tonal"
                  size="sm"
                  icon="plus"
                  :disabled="!canModerateTags || !newFeaturedForm.id.trim() || Boolean(activeTagWiki?.mergedIntoTagId)"
                  class="dk-inline-btn"
                  @click="addFeaturedDraftItem"
                >
                  {{ t('video.tags.addFeaturedBtn') }}
                </DkButton>
              </div>

              <DkQueryError v-if="tagFeaturedWorksQuery.isError.value" @retry="tagFeaturedWorksQuery.refetch()" />
              <DkSkeleton
                v-else-if="tagFeaturedWorksQuery.isPending.value && draftFeaturedWorks.length === 0"
                variant="queue"
                :lines="2"
              />
              <DkEmptyState
                v-else-if="draftFeaturedWorks.length === 0 && !tagFeaturedWorksQuery.isPending.value"
                icon="sparkles"
                :title="t('video.tags.featuredEmpty')"
              />

              <div v-else class="dk-item-list">
                <DkTonalRow
                  v-for="(work, idx) in draftFeaturedWorks"
                  :key="`${work.kind}:${work.id}`"
                >
                  <div class="dk-featured-row__left">
                    <DkBadge tone="primary" size="sm" class="dk-tabular">#{{ work.order }}</DkBadge>
                    <DkBadge tone="neutral" size="sm">{{ work.kind }}</DkBadge>
                    <div class="dk-featured-row__meta">
                      <code class="dk-mono-code">{{ work.id }}</code>
                      <span v-if="work.title" class="dk-muted-line">{{ work.title }}</span>
                    </div>
                  </div>
                  <div v-if="canModerateTags" class="dk-featured-row__actions">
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
                  </div>
                </DkTonalRow>
              </div>
            </DkElevatedCard>
          </div>
        </DkStageTransition>
      </template>
    </DkSplitReviewPane>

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

.dk-jump-box {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 240px;
}

.dk-list-card,
.dk-card-stack,
.dk-tag-detail {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-list-card,
.dk-progress-card {
  position: relative;
  overflow: hidden;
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

.dk-tag-list-row--active {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 62%, var(--md-sys-color-surface-container-low));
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
  font-size: 11.5px;
  font-weight: 600;
  color: var(--md-sys-color-primary);
}

.dk-tag-name {
  font-size: 13px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-tag-list-row__sub {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 11.5px;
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
  font-size: 12px;
  font-weight: 600;
}

.dk-section-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.dk-section-head__title {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-section-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
}

.dk-detail-title-wrap {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.dk-detail-title {
  margin: 0;
  font-size: 18px;
  font-weight: 700;
}

.dk-wiki-summary {
  margin: 0;
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  font-size: 13px;
  line-height: 1.5;
}

.dk-stats-strip {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.dk-names-section,
.dk-sub-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-names-list,
.dk-item-list {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.dk-name-entry {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-name-entry__primary {
  font-size: 13px;
}

.dk-gov-grid,
.dk-hierarchy-cols {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}

.dk-inline-form {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 10px;
}

.dk-inline-form > :first-child {
  flex: 1 1 180px;
}

.dk-inline-btn {
  margin-top: 6px;
}

.dk-btn-row {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
}

.dk-merge-banner {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-color-info-container);
  color: var(--dk-color-info);
  font-size: 12.5px;
  font-weight: 500;
}

.dk-success-note {
  margin: 0;
  padding: 10px 12px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-color-success-container);
  color: var(--dk-color-success);
  font-size: 12.5px;
}

.dk-chip-list {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.dk-featured-add-row {
  display: grid;
  grid-template-columns: 150px minmax(180px, 1fr) 92px auto;
  gap: 10px;
  align-items: end;
}

.dk-featured-row__left {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: 1 1 auto;
}

.dk-featured-row__meta {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.dk-featured-row__actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.dk-meta-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-muted-copy {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-muted-line {
  font-size: 11.5px;
  color: var(--md-sys-color-on-surface-variant);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-mono-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 11.5px;
  color: var(--md-sys-color-on-surface);
  word-break: break-all;
}

@media (max-width: 1080px) {
  .dk-gov-grid,
  .dk-hierarchy-cols,
  .dk-stats-strip,
  .dk-featured-add-row {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
