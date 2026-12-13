<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast, useUrlTableState } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkWorkPage,
  DkBadge,
  DkBanner,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkQueryError,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIcon,
  DkRefreshVeil,
  DkSection,
  DkSelect,
  DkSkeleton,
  DkSkeletonForm,
  DkSkeletonKeyValue,
  DkSplitReviewPane,
  DkStack,
  DkStageTransition,
  DkText,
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
  TAG_WORK_KINDS.map(k => ({ value: k, label: te(null, k) })),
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
              </template>
              <template v-if="canModerateTags" #actions>
                <DkButton
                  variant="danger"
                  size="sm"
                  icon="trash"
                  @click="deleteTagDialogOpen = true"
                >
                  {{ t('video.tags.deleteTagAction') }}
                </DkButton>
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

              <!-- 2. Alias Merge / Unmerge -->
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

            <!-- 3. Parent Hierarchy DAG Editor -->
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

            <!-- 4. Featured Works Curation -->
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
                      <DkText as="code" variant="mono" class="dk-break-all">{{ work.id }}</DkText>
                      <DkText v-if="work.title" variant="caption" tone="muted" truncate>{{ work.title }}</DkText>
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
  background: var(--md-sys-color-surface-container-low);
  font-size: var(--dk-text-body);
  line-height: var(--dk-leading-normal);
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

.dk-break-all {
  word-break: break-all;
}

@media (max-width: 1080px) {
  .dk-featured-add-row {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
