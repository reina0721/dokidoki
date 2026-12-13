<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkLinearProgress,
  DkQueryError,
  DkElevatedCard,
  DkField,
  DkSelect,
  DkSkeleton,
  DkSwitch,
  DkTonalRow,
  useToast,
  type DkSelectOption,
} from '@dokidoki/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import {
  SEARCH_DOCUMENT_KINDS,
  type SearchDocumentKind,
  type SearchSynonymGroupInput,
} from '../api/communityApi.ts'
import { parseCsvStrings, useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.search.manage'] }))

// 1. Schema Sync (POST /api/v1/admin/search/schema/sync)
const syncing = ref(false)
const lastSyncCount = ref<number | null>(null)

async function runSchemaSync() {
  syncing.value = true
  try {
    const res = await api.syncSearchSchema()
    lastSyncCount.value = res.synonymRulesCount
    toast.success(t('community.searchOps.syncSuccess', { count: res.synonymRulesCount }))
  } catch (err) {
    reportApiErrorToast(err, t('community.searchOps.syncFailed'))
  } finally {
    syncing.value = false
  }
}

// 2. Synonyms Editor (GET/PUT /api/v1/admin/search/synonyms)
const synonymsQ = useQuery({
  queryKey: ['community', 'search', 'synonyms'],
  queryFn: ({ signal }) => api.listSearchSynonyms(signal),
})

interface EditableSynonymRow {
  groupId: string
  termsCsv: string
  enabled: boolean
}

const synonymRows = ref<EditableSynonymRow[]>([])
const savingSynonyms = ref(false)
const confirmSynonyms = ref(false)
const localEdits = ref(false)

watch(
  () => synonymsQ.data.value,
  (data) => {
    if (!data || localEdits.value) return
    synonymRows.value = data.groups.map(g => ({
      groupId: g.groupId,
      termsCsv: g.terms.join(', '),
      enabled: g.enabled,
    }))
  },
  { immediate: true },
)

function addSynonymRow() {
  localEdits.value = true
  synonymRows.value.push({ groupId: '', termsCsv: '', enabled: true })
}

function removeSynonymRow(idx: number) {
  localEdits.value = true
  synonymRows.value.splice(idx, 1)
}

async function saveSynonyms() {
  if (!synonymsQ.isSuccess.value || savingSynonyms.value || !localEdits.value) return
  const payload: SearchSynonymGroupInput[] = []
  for (const row of synonymRows.value) {
    const terms = parseCsvStrings(row.termsCsv)
    if (terms.length < 2) {
      toast.warning(t('community.searchOps.synonymMinTerms'))
      return
    }
    payload.push({
      groupId: row.groupId.trim() || undefined,
      terms,
      enabled: row.enabled,
    })
  }
  savingSynonyms.value = true
  try {
    await api.updateSearchSynonyms(payload)
    localEdits.value = false
    confirmSynonyms.value = false
    toast.success(t('community.searchOps.synonymsSaved'))
    await synonymsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.searchOps.synonymsSaveFailed'))
  } finally {
    savingSynonyms.value = false
  }
}

// 3. Hot Terms Curation (GET /api/v1/search/hot + PUT /api/v1/admin/search/hot-terms)
const hotQ = useQuery({
  queryKey: ['community', 'search', 'hot'],
  queryFn: ({ signal }) => api.getHotSearchBoard(50, signal),
})

const hotMutation = reactive({
  query: '',
  pinned: false,
  pinOrder: '1',
  blocked: false,
  boost: '0',
  remove: false,
})
const savingHot = ref(false)

async function submitHotTermMutation() {
  if (!hotMutation.query.trim()) return
  savingHot.value = true
  try {
    await api.updateSearchHotTerms([
      {
        query: hotMutation.query.trim(),
        pinned: hotMutation.pinned,
        pinOrder: hotMutation.pinned ? Number.parseInt(hotMutation.pinOrder, 10) || 1 : undefined,
        blocked: hotMutation.blocked,
        boost: Number.parseFloat(hotMutation.boost) || 0,
        remove: hotMutation.remove,
      },
    ])
    toast.success(t('community.searchOps.hotTermSaved'))
    hotMutation.query = ''
    await hotQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.searchOps.hotTermFailed'))
  } finally {
    savingHot.value = false
  }
}

// 4. Document Upsert & Delete (POST /api/v1/admin/search/documents/upsert, DELETE /api/v1/admin/search/documents/{kind}/{id})
const kindOptions: readonly DkSelectOption[] = SEARCH_DOCUMENT_KINDS.map(k => ({ label: k, value: k }))

const docUpsert = reactive({
  kind: 'video' as SearchDocumentKind,
  id: '',
  title: '',
  body: '',
  tagsCsv: '',
  partition: '',
  async: false,
})
const upsertingDoc = ref(false)

async function submitDocumentUpsert() {
  if (!docUpsert.id.trim() || !docUpsert.title.trim()) return
  upsertingDoc.value = true
  try {
    const res = await api.upsertSearchDocument({
      kind: docUpsert.kind,
      id: docUpsert.id.trim(),
      title: docUpsert.title.trim(),
      body: docUpsert.body.trim() || undefined,
      tags: parseCsvStrings(docUpsert.tagsCsv),
      partition: docUpsert.partition.trim() || undefined,
      async: docUpsert.async,
    })
    toast.success(t('community.searchOps.docUpsertSuccess', { key: res.docKey }))
    docUpsert.id = ''
    docUpsert.title = ''
    docUpsert.body = ''
  } catch (err) {
    reportApiErrorToast(err, t('community.searchOps.docUpsertFailed'))
  } finally {
    upsertingDoc.value = false
  }
}

const docDelete = reactive({
  kind: 'video' as SearchDocumentKind,
  id: '',
})
const deleteDocConfirmOpen = ref(false)
const deletingDoc = ref(false)

async function confirmDeleteDocument() {
  if (!docDelete.id.trim()) return
  deletingDoc.value = true
  try {
    await api.deleteSearchDocument(docDelete.kind, docDelete.id.trim())
    toast.success(t('community.searchOps.docDeleteSuccess'))
    deleteDocConfirmOpen.value = false
    docDelete.id = ''
  } catch (err) {
    reportApiErrorToast(err, t('community.searchOps.docDeleteFailed'))
  } finally {
    deletingDoc.value = false
  }
}
</script>

<template>
  <div class="dk-tab-pane">
    <!-- Schema Sync Card -->
    <DkElevatedCard padding="md">
      <div class="dk-section-header">
        <div>
          <h3 class="dk-card-heading">{{ t('community.searchOps.schemaSyncTitle') }}</h3>
          <p class="dk-muted-copy">{{ t('community.searchOps.schemaSyncDesc') }}</p>
        </div>
        <div class="dk-inline-actions">
          <DkBadge v-if="lastSyncCount !== null" tone="success" size="sm">
            {{ t('community.searchOps.syncedRulesBadge', { count: lastSyncCount }) }}
          </DkBadge>
          <DkButton v-if="canManage" variant="filled" size="sm" icon="refresh" :loading="syncing" @click="runSchemaSync">
            {{ t('community.searchOps.syncSchemaBtn') }}
          </DkButton>
        </div>
      </div>
    </DkElevatedCard>

    <!-- Synonyms Editor -->
    <DkElevatedCard class="dk-progress-card" padding="md" :aria-busy="synonymsQ.isFetching.value || undefined">
      <DkLinearProgress v-if="synonymsQ.isFetching.value && !synonymsQ.isLoading.value" attached="top" />
      <div class="dk-section-header">
        <div>
          <h3 class="dk-card-heading">{{ t('community.searchOps.synonymsTitle') }}</h3>
          <p class="dk-muted-copy">{{ t('community.searchOps.synonymsDesc') }}</p>
        </div>
        <div v-if="canManage" class="dk-inline-actions">
          <DkButton variant="tonal" size="sm" icon="plus" :disabled="!synonymsQ.isSuccess.value" @click="addSynonymRow">
            {{ t('community.searchOps.addSynonymGroup') }}
          </DkButton>
          <DkButton variant="filled" size="sm" icon="check" :disabled="!synonymsQ.isSuccess.value || !localEdits" :loading="savingSynonyms" @click="confirmSynonyms = true">
            {{ t('community.common.save') }}
          </DkButton>
        </div>
      </div>

      <DkSkeleton v-if="synonymsQ.isLoading.value" variant="queue" :lines="3" />
      <DkQueryError v-else-if="synonymsQ.isError.value" @retry="synonymsQ.refetch()" />
      <div v-else-if="synonymsQ.isSuccess.value && synonymRows.length === 0" class="dk-muted-copy">
        {{ t('community.searchOps.emptySynonyms') }}
      </div>
      <div v-else class="dk-tonal-list">
        <DkTonalRow v-for="(row, idx) in synonymRows" :key="row.groupId || idx" class="dk-synonym-row">
          <div class="dk-synonym-fields">
            <DkField v-model="row.termsCsv" @update:model-value="localEdits = true" :label="t('community.searchOps.termsLabel')" placeholder="anime, 动画, 番剧" />
            <DkSwitch v-model="row.enabled" @update:model-value="localEdits = true" :label="t('community.common.enabled')" />
          </div>
          <DkIconButton v-if="canManage" icon="trash" :label="t('community.common.delete')" @click="removeSynonymRow(idx)" />
        </DkTonalRow>
      </div>
    </DkElevatedCard>

    <!-- Hot Search Terms Curation -->
    <DkElevatedCard class="dk-progress-card" padding="md" :aria-busy="hotQ.isFetching.value || undefined">
      <DkLinearProgress v-if="hotQ.isFetching.value && !hotQ.isLoading.value" attached="top" />
      <div class="dk-section-header">
        <div>
          <h3 class="dk-card-heading">{{ t('community.searchOps.hotTermsTitle') }}</h3>
          <p class="dk-muted-copy">{{ t('community.searchOps.hotTermsDesc') }}</p>
        </div>
        <DkButton variant="tonal" size="sm" icon="refresh" :loading="hotQ.isFetching.value" @click="hotQ.refetch()">
          {{ t('community.common.refresh') }}
        </DkButton>
      </div>

      <div v-if="canManage" class="dk-form-stack">
        <div class="dk-form-row">
          <DkField v-model="hotMutation.query" :label="t('community.searchOps.hotQueryLabel')" :required="true" />
          <DkField v-model="hotMutation.pinOrder" type="number" :label="t('community.searchOps.pinOrderLabel')" />
          <DkField v-model="hotMutation.boost" type="number" :label="t('community.searchOps.boostLabel')" />
        </div>
        <div class="dk-footer-inline">
          <div class="dk-switch-cluster">
            <DkSwitch v-model="hotMutation.pinned" :label="t('community.searchOps.pinnedLabel')" />
            <DkSwitch v-model="hotMutation.blocked" :label="t('community.searchOps.blockedLabel')" />
            <DkSwitch v-model="hotMutation.remove" :label="t('community.searchOps.removeLabel')" />
          </div>
          <DkButton
            variant="filled"
            size="sm"
            icon="check"
            :loading="savingHot"
            :disabled="!hotMutation.query.trim()"
            @click="submitHotTermMutation"
          >
            {{ t('community.searchOps.applyHotTermBtn') }}
          </DkButton>
        </div>
      </div>

      <DkSkeleton v-if="hotQ.isLoading.value" class="dk-mt-md" variant="queue" :lines="3" />
      <DkQueryError v-else-if="hotQ.isError.value" class="dk-mt-md" @retry="hotQ.refetch()" />
      <div v-else-if="(hotQ.data.value?.items ?? []).length > 0" class="dk-tonal-list dk-mt-md">
        <DkTonalRow v-for="term in hotQ.data.value!.items" :key="term.normalizedQuery">
          <div class="dk-inline-actions">
            <span class="dk-tabular">#{{ term.rank }}</span>
            <strong>{{ term.query }}</strong>
            <DkBadge v-if="term.pinned" tone="primary" size="sm">{{ t('community.searchOps.pinnedLabel') }}</DkBadge>
            <DkBadge v-if="term.blocked" tone="danger" size="sm">{{ t('community.searchOps.blockedLabel') }}</DkBadge>
          </div>
          <span class="dk-muted-copy dk-tabular">
            {{ formatNumber(Math.round(term.score)) }} · {{ formatNumber(term.uniqueActors) }}
          </span>
        </DkTonalRow>
      </div>
    </DkElevatedCard>

    <!-- Index Document Upsert & Delete -->
    <div v-if="canManage" class="dk-two-col">
      <DkElevatedCard padding="md">
        <h3 class="dk-card-heading">{{ t('community.searchOps.docUpsertTitle') }}</h3>
        <div class="dk-form-stack">
          <div class="dk-form-row">
            <DkSelect v-model="docUpsert.kind" :label="t('community.searchOps.docKindLabel')" :options="kindOptions" />
            <DkField v-model="docUpsert.id" :label="t('community.searchOps.docIdLabel')" :required="true" />
          </div>
          <DkField v-model="docUpsert.title" :label="t('community.common.title')" :required="true" />
          <DkField v-model="docUpsert.body" type="textarea" :rows="3" :label="t('community.searchOps.docBodyLabel')" />
          <div class="dk-form-row">
            <DkField v-model="docUpsert.tagsCsv" :label="t('community.common.tagsCsv')" />
            <DkField v-model="docUpsert.partition" :label="t('community.discovery.partitionSlug')" />
          </div>
          <div class="dk-footer-inline">
            <DkSwitch v-model="docUpsert.async" :label="t('community.searchOps.asyncIndexLabel')" />
            <DkButton
              variant="filled"
              size="sm"
              icon="upload"
              :loading="upsertingDoc"
              :disabled="!docUpsert.id.trim() || !docUpsert.title.trim()"
              @click="submitDocumentUpsert"
            >
              {{ t('community.searchOps.upsertDocBtn') }}
            </DkButton>
          </div>
        </div>
      </DkElevatedCard>

      <DkElevatedCard padding="md">
        <h3 class="dk-card-heading">{{ t('community.searchOps.docDeleteTitle') }}</h3>
        <p class="dk-muted-copy">{{ t('community.searchOps.docDeleteDesc') }}</p>
        <div class="dk-form-stack">
          <DkSelect v-model="docDelete.kind" :label="t('community.searchOps.docKindLabel')" :options="kindOptions" />
          <DkField v-model="docDelete.id" :label="t('community.searchOps.docIdLabel')" :required="true" />
          <div class="dk-inline-actions">
            <DkButton
              variant="danger"
              size="sm"
              icon="trash"
              :disabled="!docDelete.id.trim()"
              @click="deleteDocConfirmOpen = true"
            >
              {{ t('community.searchOps.deleteDocBtn') }}
            </DkButton>
          </div>
        </div>
      </DkElevatedCard>
    </div>

    <DkConfirmDangerDialog
      v-model:open="confirmSynonyms" :title="t('community.searchOps.synonymsTitle')"
      :impact-summary="t('community.searchOps.replaceGroups', { count: synonymRows.length })" :require-reason="false"
      :confirm-label="t('community.common.save')" :cancel-label="t('community.common.cancel')" :loading="savingSynonyms" @confirm="saveSynonyms"
    />
    <DkConfirmDangerDialog
      v-model:open="deleteDocConfirmOpen"
      :title="t('community.searchOps.docDeleteTitle')"
      :impact-summary="t('community.searchOps.docDeleteImpact', { kind: docDelete.kind, id: docDelete.id })"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="deletingDoc"
      @confirm="confirmDeleteDocument"
    />
  </div>
</template>

<style scoped>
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
  margin-bottom: 10px;
}

.dk-progress-card {
  position: relative;
  overflow: hidden;
}

.dk-card-heading {
  margin: 0 0 4px;
  font-size: 15px;
  font-weight: 600;
}

.dk-muted-copy {
  margin: 0 0 8px;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-inline-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-tonal-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-synonym-fields {
  display: flex;
  flex: 1 1 auto;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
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

.dk-switch-cluster {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
}

.dk-mt-md {
  margin-top: 14px;
}

.dk-two-col {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
  gap: 16px;
}
</style>
