<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkAsyncBoundary,
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkField,
  DkGrid,
  DkIconButton,
  DkSection,
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
} from '~/ui'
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

const hotItems = computed(() => hotQ.data.value?.items ?? [])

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
const kindOptions = computed<DkSelectOption[]>(() =>
  SEARCH_DOCUMENT_KINDS.map(k => ({ value: k, label: t(`community.searchOps.docKind_${k}`) })),
)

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
  <DkStack gap="lg">
    <!-- Schema Sync Card -->
    <DkSection
      :title="t('community.searchOps.schemaSyncTitle')"
      :description="t('community.searchOps.schemaSyncDesc')"
    >
      <template #actions>
        <DkBadge v-if="lastSyncCount !== null" tone="success" size="sm">
          {{ t('community.searchOps.syncedRulesBadge', { count: lastSyncCount }) }}
        </DkBadge>
        <DkButton v-if="canManage" variant="filled" size="sm" icon="refresh" :loading="syncing" @click="runSchemaSync">
          {{ t('community.searchOps.syncSchemaBtn') }}
        </DkButton>
      </template>
    </DkSection>

    <!-- Synonyms Editor -->
    <DkSection
      :title="t('community.searchOps.synonymsTitle')"
      :description="t('community.searchOps.synonymsDesc')"
      :busy="synonymsQ.isFetching.value && synonymsQ.data.value !== undefined"
    >
      <template v-if="canManage" #actions>
        <DkButton variant="tonal" size="sm" icon="plus" :disabled="!synonymsQ.isSuccess.value" @click="addSynonymRow">
          {{ t('community.searchOps.addSynonymGroup') }}
        </DkButton>
        <DkButton
          variant="filled"
          size="sm"
          icon="check"
          :disabled="!synonymsQ.isSuccess.value || !localEdits"
          :loading="savingSynonyms"
          @click="confirmSynonyms = true"
        >
          {{ t('community.common.save') }}
        </DkButton>
      </template>

      <DkAsyncBoundary
        :loading="synonymsQ.isFetching.value"
        :failed="synonymsQ.isError.value"
        :resolved="synonymsQ.data.value !== undefined"
        :has-data="synonymRows.length > 0"
        :empty="synonymRows.length === 0"
        :show-progress="false"
        skeleton-variant="queue"
        :skeleton-lines="3"
        empty-icon="search"
        :empty-title="t('community.searchOps.emptySynonyms')"
        @retry="synonymsQ.refetch()"
      >
        <DkStack gap="sm">
          <DkTonalRow v-for="(row, idx) in synonymRows" :key="row.groupId || idx">
            <DkGrid min-item-width="200px" gap="md" class="dk-flex-fill">
              <DkField
                v-model="row.termsCsv"
                :label="t('community.searchOps.termsLabel')"
                placeholder="anime, 动画, 番剧"
                @update:model-value="localEdits = true"
              />
              <DkSwitch
                v-model="row.enabled"
                :label="t('community.common.enabled')"
                @update:model-value="localEdits = true"
              />
            </DkGrid>
            <DkIconButton v-if="canManage" icon="trash" :label="t('community.common.delete')" @click="removeSynonymRow(idx)" />
          </DkTonalRow>
        </DkStack>
      </DkAsyncBoundary>
    </DkSection>

    <!-- Hot Search Terms Curation -->
    <DkSection
      :title="t('community.searchOps.hotTermsTitle')"
      :description="t('community.searchOps.hotTermsDesc')"
      :busy="hotQ.isFetching.value && hotQ.data.value !== undefined"
    >
      <template #actions>
        <DkButton variant="tonal" size="sm" icon="refresh" :loading="hotQ.isFetching.value" @click="hotQ.refetch()">
          {{ t('community.common.refresh') }}
        </DkButton>
      </template>

      <DkStack v-if="canManage" gap="md">
        <DkGrid min-item-width="170px" gap="md">
          <DkField v-model="hotMutation.query" :label="t('community.searchOps.hotQueryLabel')" :required="true" />
          <DkField v-model="hotMutation.pinOrder" type="number" :label="t('community.searchOps.pinOrderLabel')" />
          <DkField v-model="hotMutation.boost" type="number" :label="t('community.searchOps.boostLabel')" />
        </DkGrid>
        <DkStack direction="row" align="center" justify="between" wrap gap="sm">
          <DkStack direction="row" gap="md" align="center" wrap>
            <DkSwitch v-model="hotMutation.pinned" :label="t('community.searchOps.pinnedLabel')" />
            <DkSwitch v-model="hotMutation.blocked" :label="t('community.searchOps.blockedLabel')" />
            <DkSwitch v-model="hotMutation.remove" :label="t('community.searchOps.removeLabel')" />
          </DkStack>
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
        </DkStack>
      </DkStack>

      <DkAsyncBoundary
        :loading="hotQ.isFetching.value"
        :failed="hotQ.isError.value"
        :resolved="hotQ.data.value !== undefined"
        :has-data="hotItems.length > 0"
        :empty="hotItems.length === 0"
        :show-progress="false"
        skeleton-variant="queue"
        :skeleton-lines="3"
        @retry="hotQ.refetch()"
      >
        <template #empty>
          <span />
        </template>

        <DkStack gap="sm">
          <DkTonalRow v-for="term in hotItems" :key="term.normalizedQuery">
            <DkStack direction="row" gap="sm" align="center" wrap>
              <DkText variant="body" tabular>#{{ term.rank }}</DkText>
              <DkText variant="body-strong">{{ term.query }}</DkText>
              <DkBadge v-if="term.pinned" tone="primary" size="sm">{{ t('community.searchOps.pinnedLabel') }}</DkBadge>
              <DkBadge v-if="term.blocked" tone="danger" size="sm">{{ t('community.searchOps.blockedLabel') }}</DkBadge>
            </DkStack>
            <DkText variant="caption" tone="muted" tabular>
              {{ formatNumber(Math.round(term.score)) }} · {{ formatNumber(term.uniqueActors) }}
            </DkText>
          </DkTonalRow>
        </DkStack>
      </DkAsyncBoundary>
    </DkSection>

    <!-- Index Document Upsert & Delete -->
    <DkGrid v-if="canManage" min-item-width="300px" gap="lg">
      <DkSection :title="t('community.searchOps.docUpsertTitle')">
        <DkStack gap="md">
          <DkGrid min-item-width="170px" gap="md">
            <DkSelect v-model="docUpsert.kind" :label="t('community.searchOps.docKindLabel')" :options="kindOptions" />
            <DkField v-model="docUpsert.id" :label="t('community.searchOps.docIdLabel')" :required="true" />
          </DkGrid>
          <DkField v-model="docUpsert.title" :label="t('community.common.title')" :required="true" />
          <DkField v-model="docUpsert.body" type="textarea" :rows="3" :label="t('community.searchOps.docBodyLabel')" />
          <DkGrid min-item-width="170px" gap="md">
            <DkField v-model="docUpsert.tagsCsv" :label="t('community.common.tagsCsv')" />
            <DkField v-model="docUpsert.partition" :label="t('community.discovery.partitionSlug')" />
          </DkGrid>
          <DkStack direction="row" align="center" justify="between" wrap gap="sm">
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
          </DkStack>
        </DkStack>
      </DkSection>

      <DkSection
        :title="t('community.searchOps.docDeleteTitle')"
        :description="t('community.searchOps.docDeleteDesc')"
      >
        <DkStack gap="md">
          <DkSelect v-model="docDelete.kind" :label="t('community.searchOps.docKindLabel')" :options="kindOptions" />
          <DkField v-model="docDelete.id" :label="t('community.searchOps.docIdLabel')" :required="true" />
        </DkStack>
        <template #footer>
          <DkButton
            variant="danger"
            size="sm"
            icon="trash"
            :disabled="!docDelete.id.trim()"
            @click="deleteDocConfirmOpen = true"
          >
            {{ t('community.searchOps.deleteDocBtn') }}
          </DkButton>
        </template>
      </DkSection>
    </DkGrid>

    <DkConfirmDangerDialog
      v-model:open="confirmSynonyms"
      :title="t('community.searchOps.synonymsTitle')"
      :impact-summary="t('community.searchOps.replaceGroups', { count: synonymRows.length })"
      :require-reason="false"
      :confirm-label="t('community.common.save')"
      :cancel-label="t('community.common.cancel')"
      :loading="savingSynonyms"
      @confirm="saveSynonyms"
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
  </DkStack>
</template>

<style scoped>
.dk-flex-fill {
  flex: 1 1 auto;
}
</style>
