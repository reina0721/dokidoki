<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkAsyncBoundary,
  DkBadge,
  DkBanner,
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
  DkSegmentedControl,
  DkSelect,
  DkStack,
  DkStatCard,
  DkSwitch,
  DkText,
  DkTonalRow,
  useToast,
  type DkSegmentOption,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, toRef, watch } from 'vue'
import {
  SEARCH_DOCUMENT_KINDS,
  type SearchAdminDocument,
  type SearchDocumentKind,
  type SearchHotTerm,
  type SearchKindStat,
  type SearchResponse,
  type SearchSemanticResponse,
  type SearchSuggestResponse,
  type SearchSynonymGroupInput,
} from '../api/communityApi.ts'
import { parseCsvStrings, useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.search.manage'] }))

function kindLabel(kind: string): string {
  const known = SEARCH_DOCUMENT_KINDS.includes(kind as SearchDocumentKind)
  return known ? t(`community.searchOps.docKind_${kind}`) : kind
}

// ============================================================================
// Zone 1: Index Health Telemetry & Per-Kind / Full Reindex
// ============================================================================

const statsQ = useQuery({
  queryKey: ['community', 'search', 'stats'],
  queryFn: ({ signal }) => api.getSearchStats(signal),
})

const stats = computed(() => statsQ.data.value ?? null)
const vectorCoveragePct = computed(() => {
  const s = stats.value
  if (!s || s.totalDocuments <= 0) return '0%'
  return `${Math.round((s.vectorCoveredDocuments / s.totalDocuments) * 100)}%`
})
const imageCoveragePct = computed(() => {
  const s = stats.value
  if (!s || s.totalDocuments <= 0) return '0%'
  return `${Math.round((s.imageCoveredDocuments / s.totalDocuments) * 100)}%`
})

const syncingSchema = ref(false)
const reindexingKind = ref<string | null>(null)
const fullReindexConfirmOpen = ref(false)

async function runSchemaSync(opts: { reindex?: boolean; kind?: string } = {}) {
  if (opts.kind) reindexingKind.value = opts.kind
  else syncingSchema.value = true
  try {
    const res = await api.syncSearchSchema(opts)
    fullReindexConfirmOpen.value = false
    if (opts.reindex) {
      toast.success(
        t('community.searchOps.reindexSuccess', {
          docs: res.reindexedDocuments ?? 0,
          rules: res.synonymRulesCount,
        }),
      )
    } else {
      toast.success(t('community.searchOps.syncSuccess', { count: res.synonymRulesCount }))
    }
    await Promise.all([statsQ.refetch(), catalogQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.searchOps.syncFailed'))
  } finally {
    syncingSchema.value = false
    reindexingKind.value = null
  }
}

const kindStatColumns = computed<DkTableColumn<SearchKindStat>[]>(() => [
  { key: 'kind', label: t('community.searchOps.docKindLabel'), width: '150px' },
  { key: 'documents', label: t('community.searchOps.colIndexedDocs'), width: '120px', align: 'right' },
  { key: 'withEmbedding', label: t('community.searchOps.colVectorDocs'), width: '120px', align: 'right' },
  { key: 'withImageHash', label: t('community.searchOps.colImageDocs'), width: '120px', align: 'right' },
  { key: 'sourceRegistered', label: t('community.searchOps.colSourceLink'), width: '150px' },
  { key: 'actions', label: t('community.common.actions'), width: '150px', align: 'right' },
])

// ============================================================================
// Zone 2: Recall & Ranking Sandbox + Indexed Documents Inspector
// ============================================================================

type SandboxMode = 'lexical' | 'semantic' | 'suggest' | 'catalog'
const sandboxMode = ref<SandboxMode>('lexical')
const sandboxModeOptions = computed<DkSegmentOption[]>(() => [
  { value: 'lexical', label: t('community.searchOps.modeLexical') },
  { value: 'semantic', label: t('community.searchOps.modeSemantic') },
  { value: 'suggest', label: t('community.searchOps.modeSuggest') },
  { value: 'catalog', label: t('community.searchOps.modeCatalog') },
])

const kindFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.common.all') },
  ...SEARCH_DOCUMENT_KINDS.map(k => ({ value: k, label: t(`community.searchOps.docKind_${k}`) })),
])

const sortOptions = computed<DkSelectOption[]>(() => [
  { value: 'relevance', label: t('community.searchOps.sortRelevance') },
  { value: 'latest', label: t('community.searchOps.sortLatest') },
  { value: 'views', label: t('community.searchOps.sortViews') },
  { value: 'favorites', label: t('community.searchOps.sortFavorites') },
])

const sandboxForm = reactive({
  q: '',
  kind: '' as SearchDocumentKind | '',
  sort: 'relevance' as 'relevance' | 'views' | 'latest' | 'danmaku' | 'favorites',
  alpha: '0.5',
})

const sandboxLoading = ref(false)
const lexicalResult = ref<SearchResponse | null>(null)
const semanticResult = ref<SearchSemanticResponse | null>(null)
const suggestResult = ref<SearchSuggestResponse | null>(null)
const reindexingDocKey = ref<string | null>(null)

async function runSandboxQuery() {
  if (sandboxMode.value === 'catalog') {
    await catalogQ.refetch()
    return
  }
  sandboxLoading.value = true
  try {
    if (sandboxMode.value === 'lexical') {
      lexicalResult.value = await api.searchFederated({
        q: sandboxForm.q,
        type: sandboxForm.kind || 'all',
        sort: sandboxForm.sort,
        page: 1,
        pageSize: 20,
      })
    } else if (sandboxMode.value === 'semantic') {
      if (!sandboxForm.q.trim()) {
        toast.warning(t('community.searchOps.queryRequired'))
        return
      }
      const alpha = Number.parseFloat(sandboxForm.alpha)
      semanticResult.value = await api.searchSemantic({
        query: sandboxForm.q.trim(),
        kinds: sandboxForm.kind ? [sandboxForm.kind] : undefined,
        alpha: Number.isFinite(alpha) ? Math.min(1, Math.max(0, alpha)) : 0.5,
        limit: 20,
      })
    } else {
      suggestResult.value = await api.searchSuggest(sandboxForm.q, 15)
    }
  } catch (err) {
    reportApiErrorToast(err, t('community.searchOps.sandboxFailed'))
  } finally {
    sandboxLoading.value = false
  }
}

function testSuggestionInLexical(text: string) {
  sandboxForm.q = text
  sandboxMode.value = 'lexical'
  void runSandboxQuery()
}

// Indexed Documents Catalog (GET /api/v1/admin/search/documents)
const { state: catalogState } = useUrlTableState({
  pageSize: 20,
  filters: {
    docKind: '' as SearchDocumentKind | '',
  },
})
const catalogPage = toRef(catalogState, 'page')
const catalogPageSize = toRef(catalogState, 'pageSize')
const catalogSearch = toRef(catalogState, 'q')
const catalogKind = toRef(catalogState.filters, 'docKind')

const catalogQ = useQuery({
  enabled: () => sandboxMode.value === 'catalog',
  queryKey: ['community', 'search', 'documents', catalogKind, catalogSearch, catalogPage, catalogPageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminSearchDocuments(
      {
        kind: catalogKind.value,
        q: catalogSearch.value,
        page: catalogPage.value,
        pageSize: catalogPageSize.value,
      },
      signal,
    ),
})

const catalogColumns = computed<DkTableColumn<SearchAdminDocument>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '230px' },
  { key: 'kind', label: t('community.searchOps.docKindLabel'), width: '120px' },
  { key: 'coverage', label: t('community.searchOps.colCoverage'), width: '150px' },
  { key: 'updatedAt', label: t('community.common.updatedAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '210px', align: 'right' },
])

async function reindexSingleDocument(kind: string, id: string) {
  const key = `${kind}:${id}`
  reindexingDocKey.value = key
  try {
    const res = await api.reindexSearchDocument(kind as SearchDocumentKind, id)
    toast.success(
      res.sourceRefreshed
        ? t('community.searchOps.docReindexSourceSuccess', { key: res.docKey })
        : t('community.searchOps.docReindexProjectionSuccess', { key: res.docKey }),
    )
    await Promise.all([
      statsQ.refetch(),
      sandboxMode.value === 'catalog' ? catalogQ.refetch() : Promise.resolve(),
    ])
  } catch (err) {
    reportApiErrorToast(err, t('community.searchOps.docReindexFailed'))
  } finally {
    reindexingDocKey.value = null
  }
}

const evictTarget = ref<{ kind: SearchDocumentKind; id: string; title: string } | null>(null)
const evictConfirmOpen = ref(false)
const evictingDoc = ref(false)

function openEvictConfirm(kind: string, id: string, title: string) {
  evictTarget.value = { kind: kind as SearchDocumentKind, id, title }
  evictConfirmOpen.value = true
}

async function confirmEvictDocument() {
  if (!evictTarget.value) return
  evictingDoc.value = true
  try {
    await api.deleteSearchDocument(evictTarget.value.kind, evictTarget.value.id)
    toast.success(t('community.searchOps.docDeleteSuccess'))
    evictConfirmOpen.value = false
    evictTarget.value = null
    await Promise.all([
      statsQ.refetch(),
      sandboxMode.value === 'catalog' ? catalogQ.refetch() : runSandboxQuery(),
    ])
  } catch (err) {
    reportApiErrorToast(err, t('community.searchOps.docDeleteFailed'))
  } finally {
    evictingDoc.value = false
  }
}

// ============================================================================
// Zone 3: Inline Hot-Search Board Operations (GET/PUT /api/v1/admin/search/hot-terms)
// ============================================================================

const hotQ = useQuery({
  queryKey: ['community', 'search', 'admin-hot-terms'],
  queryFn: ({ signal }) => api.listAdminHotTerms(150, signal),
})

const hotFilter = ref<'all' | 'pinned' | 'blocked'>('all')
const hotSearch = ref('')
const hotFilterOptions = computed<DkSegmentOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  { value: 'pinned', label: t('community.searchOps.pinnedLabel') },
  { value: 'blocked', label: t('community.searchOps.blockedLabel') },
])

const filteredHotTerms = computed<readonly SearchHotTerm[]>(() => {
  const list = hotQ.data.value?.items ?? []
  const q = hotSearch.value.trim().toLowerCase()
  return list.filter((item) => {
    if (hotFilter.value === 'pinned' && !item.pinned) return false
    if (hotFilter.value === 'blocked' && !item.blocked) return false
    if (q && !item.query.toLowerCase().includes(q) && !item.normalizedQuery.toLowerCase().includes(q)) return false
    return true
  })
})

const hotColumns = computed<DkTableColumn<SearchHotTerm>[]>(() => [
  { key: 'rank', label: '#', width: '68px' },
  { key: 'query', label: t('community.searchOps.hotQueryLabel'), minWidth: '200px' },
  { key: 'state', label: t('community.common.status'), width: '160px' },
  { key: 'score', label: t('community.searchOps.colHotScore'), width: '140px', align: 'right' },
  { key: 'boost', label: t('community.searchOps.boostLabel'), width: '90px', align: 'right' },
  { key: 'actions', label: t('community.common.actions'), width: '220px', align: 'right' },
])

const hotBusyQuery = ref<string | null>(null)
const hotDialogOpen = ref(false)
const hotDialogEditing = ref(false)
const hotDialogSaving = ref(false)
const hotForm = reactive({
  query: '',
  pinned: true,
  pinOrder: '1',
  boost: '0',
  blocked: false,
})

function openAddPinnedTerm() {
  hotDialogEditing.value = false
  hotForm.query = ''
  hotForm.pinned = true
  hotForm.pinOrder = '1'
  hotForm.boost = '0'
  hotForm.blocked = false
  hotDialogOpen.value = true
}

function openEditHotTerm(term: SearchHotTerm) {
  hotDialogEditing.value = true
  hotForm.query = term.query
  hotForm.pinned = term.pinned
  hotForm.pinOrder = String(term.pinOrder || 1)
  hotForm.boost = String(term.boost ?? 0)
  hotForm.blocked = Boolean(term.blocked)
  hotDialogOpen.value = true
}

async function saveHotDialog() {
  if (!hotForm.query.trim()) return
  hotDialogSaving.value = true
  try {
    await api.updateSearchHotTerms([
      {
        query: hotForm.query.trim(),
        pinned: hotForm.pinned,
        pinOrder: hotForm.pinned ? Math.max(1, Number.parseInt(hotForm.pinOrder, 10) || 1) : 0,
        blocked: hotForm.blocked,
        boost: Number.parseFloat(hotForm.boost) || 0,
      },
    ])
    toast.success(t('community.searchOps.hotTermSaved'))
    hotDialogOpen.value = false
    await Promise.all([hotQ.refetch(), statsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.searchOps.hotTermFailed'))
  } finally {
    hotDialogSaving.value = false
  }
}

async function quickMutateHotTerm(term: SearchHotTerm, patch: Partial<{ pinned: boolean; blocked: boolean; remove: boolean }>) {
  hotBusyQuery.value = term.normalizedQuery
  try {
    const nextPinned = patch.pinned ?? term.pinned
    const nextBlocked = patch.blocked ?? Boolean(term.blocked)
    await api.updateSearchHotTerms([
      {
        query: term.query,
        pinned: patch.remove ? false : nextPinned && !nextBlocked,
        pinOrder: nextPinned && !nextBlocked ? (term.pinOrder || 1) : 0,
        blocked: patch.remove ? false : nextBlocked,
        boost: term.boost ?? 0,
        remove: Boolean(patch.remove),
      },
    ])
    toast.success(t('community.searchOps.hotTermSaved'))
    await Promise.all([hotQ.refetch(), statsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.searchOps.hotTermFailed'))
  } finally {
    hotBusyQuery.value = null
  }
}

// ============================================================================
// Zone 4: Synonym Groups Editor (Discard Unsaved Fix + Live Match Preview)
// ============================================================================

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
const synonymPreviewInput = ref('')

function hydrateSynonymsFromServer() {
  const data = synonymsQ.data.value
  if (!data) return
  synonymRows.value = data.groups.map(g => ({
    groupId: g.groupId,
    termsCsv: g.terms.join(', '),
    enabled: g.enabled,
  }))
  localEdits.value = false
}

watch(
  () => synonymsQ.data.value,
  (data) => {
    if (!data || localEdits.value) return
    hydrateSynonymsFromServer()
  },
  { immediate: true },
)

function discardSynonymEdits() {
  hydrateSynonymsFromServer()
  void synonymsQ.refetch()
}

function addSynonymRow() {
  localEdits.value = true
  synonymRows.value.push({ groupId: '', termsCsv: '', enabled: true })
}

function removeSynonymRow(idx: number) {
  localEdits.value = true
  synonymRows.value.splice(idx, 1)
}

const synonymPreviewMatches = computed(() => {
  const probe = synonymPreviewInput.value.trim().toLowerCase()
  if (!probe) return []
  const tokens = probe.split(/\s+/).filter(Boolean)
  const expanded = new Set<string>()
  for (const row of synonymRows.value) {
    if (!row.enabled) continue
    const terms = parseCsvStrings(row.termsCsv)
    const lowerTerms = terms.map(x => x.toLowerCase())
    if (tokens.some(tok => lowerTerms.includes(tok))) {
      for (const term of terms) expanded.add(term)
    }
  }
  return Array.from(expanded)
})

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
    await Promise.all([synonymsQ.refetch(), statsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.searchOps.synonymsSaveFailed'))
  } finally {
    savingSynonyms.value = false
  }
}
</script>

<template>
  <DkStack gap="lg">
    <!-- Zone 1: Index Health Telemetry & Per-Kind Reindex -->
    <DkStack gap="md">
      <DkGrid min-item-width="190px" gap="md">
        <DkStatCard
          :label="t('community.searchOps.statEngineMode')"
          :value="stats ? (stats.engineMode === 'external' ? t('community.searchOps.engineExternal') : t('community.searchOps.engineLocalFallback')) : '—'"
          :loading="statsQ.isLoading.value"
          :refreshing="statsQ.isFetching.value && !statsQ.isLoading.value"
          icon="server"
          :tone="stats?.engineMode === 'external' ? 'success' : 'warning'"
        />
        <DkStatCard
          :label="t('community.searchOps.statTotalDocs')"
          :value="stats ? formatNumber(stats.totalDocuments) : '—'"
          :loading="statsQ.isLoading.value"
          :refreshing="statsQ.isFetching.value && !statsQ.isLoading.value"
          icon="database"
          tone="primary"
        />
        <DkStatCard
          :label="t('community.searchOps.statCoverage')"
          :value="stats ? `${vectorCoveragePct} / ${imageCoveragePct}` : '—'"
          :loading="statsQ.isLoading.value"
          :refreshing="statsQ.isFetching.value && !statsQ.isLoading.value"
          icon="sparkles"
        />
        <DkStatCard
          :label="t('community.searchOps.statCurated')"
          :value="stats ? `${formatNumber(stats.synonymGroupsCount)} · ${formatNumber(stats.blockedHotTermsCount)}` : '—'"
          :loading="statsQ.isLoading.value"
          :refreshing="statsQ.isFetching.value && !statsQ.isLoading.value"
          icon="flame"
        />
      </DkGrid>

      <DkSection
        :title="t('community.searchOps.telemetryTitle')"
        :description="t('community.searchOps.telemetryDesc')"
      >
        <template #actions>
          <DkButton variant="tonal" size="sm" icon="refresh" :loading="statsQ.isFetching.value" @click="statsQ.refetch()">
            {{ t('community.common.refresh') }}
          </DkButton>
          <template v-if="canManage">
            <DkButton variant="tonal" size="sm" icon="layers" :loading="syncingSchema" @click="runSchemaSync()">
              {{ t('community.searchOps.syncSchemaBtn') }}
            </DkButton>
            <DkButton variant="filled" size="sm" icon="rotate-ccw" :loading="syncingSchema" @click="fullReindexConfirmOpen = true">
              {{ t('community.searchOps.fullReindexBtn') }}
            </DkButton>
          </template>
        </template>

        <DkDataTable
          :rows="stats?.byKind ?? []"
          :columns="kindStatColumns"
          row-key="kind"
          :failed="statsQ.isError.value"
          :loading="statsQ.isFetching.value"
          :max-height="260"
          :empty-title="t('community.searchOps.emptyKindStats')"
          @retry="statsQ.refetch()"
        >
          <template #cell-kind="{ row }">
            <DkBadge tone="info" size="sm">{{ kindLabel(row.kind) }}</DkBadge>
          </template>
          <template #cell-documents="{ row }">
            <DkText variant="body-strong" tabular>{{ formatNumber(row.documents) }}</DkText>
          </template>
          <template #cell-withEmbedding="{ row }">
            <DkText variant="body" tabular>{{ formatNumber(row.withEmbedding) }}</DkText>
          </template>
          <template #cell-withImageHash="{ row }">
            <DkText variant="body" tabular>{{ formatNumber(row.withImageHash) }}</DkText>
          </template>
          <template #cell-sourceRegistered="{ row }">
            <DkBadge :tone="row.sourceRegistered ? 'success' : 'neutral'" size="sm">
              {{ row.sourceRegistered ? t('community.searchOps.sourceBound') : t('community.searchOps.sourceProjectionOnly') }}
            </DkBadge>
          </template>
          <template #cell-actions="{ row }">
            <DkButton
              v-if="canManage"
              variant="tonal"
              size="sm"
              icon="rotate-ccw"
              :loading="reindexingKind === row.kind"
              @click.stop="runSchemaSync({ reindex: true, kind: row.kind })"
            >
              {{ t('community.searchOps.reindexKindBtn') }}
            </DkButton>
          </template>
        </DkDataTable>
      </DkSection>
    </DkStack>

    <!-- Zone 2: Recall & Ranking Sandbox + Indexed Documents Inspector -->
    <DkSection
      :title="t('community.searchOps.sandboxTitle')"
      :description="t('community.searchOps.sandboxDesc')"
    >
      <template #actions>
        <DkSegmentedControl v-model="sandboxMode" :options="sandboxModeOptions" :label="t('community.searchOps.sandboxTitle')" />
      </template>

      <!-- Modes: lexical / semantic / suggest -->
      <DkStack v-if="sandboxMode !== 'catalog'" gap="md">
        <DkGrid min-item-width="180px" gap="md">
          <DkField
            v-model="sandboxForm.q"
            type="search"
            appearance="search"
            :label="t('community.searchOps.sandboxQueryLabel')"
            :placeholder="t('community.searchOps.sandboxQueryPlaceholder')"
            @enter="runSandboxQuery"
          />
          <DkSelect
            v-if="sandboxMode !== 'suggest'"
            v-model="sandboxForm.kind"
            :label="t('community.searchOps.docKindLabel')"
            :options="kindFilterOptions"
          />
          <DkSelect
            v-if="sandboxMode === 'lexical'"
            v-model="sandboxForm.sort"
            :label="t('community.searchOps.sortLabel')"
            :options="sortOptions"
          />
          <DkField
            v-if="sandboxMode === 'semantic'"
            v-model="sandboxForm.alpha"
            type="number"
            :label="t('community.searchOps.alphaLabel')"
          />
        </DkGrid>

        <DkStack direction="row" justify="end">
          <DkButton variant="filled" size="sm" icon="search" :loading="sandboxLoading" @click="runSandboxQuery">
            {{ t('community.searchOps.runSandboxBtn') }}
          </DkButton>
        </DkStack>

        <!-- Lexical Results -->
        <DkStack v-if="sandboxMode === 'lexical' && lexicalResult" gap="sm">
          <DkTonalRow>
            <DkStack direction="row" gap="xs" align="center" wrap>
              <DkBadge tone="primary" size="sm">
                {{ t('community.searchOps.hitsCount', { count: formatNumber(lexicalResult.total) }) }}
              </DkBadge>
              <DkBadge tone="neutral" size="sm">{{ lexicalResult.tookMs }} ms</DkBadge>
              <DkBadge :tone="lexicalResult.degraded ? 'warning' : 'success'" size="sm">
                {{ lexicalResult.source === 'index' ? t('community.searchOps.engineExternal') : t('community.searchOps.engineLocalFallback') }}
              </DkBadge>
              <DkBadge v-if="lexicalResult.parsed.authorUid" tone="info" size="sm">
                UID #{{ lexicalResult.parsed.authorUid }}
              </DkBadge>
              <DkBadge v-for="phrase in lexicalResult.parsed.exactPhrases ?? []" :key="`ex-${phrase}`" tone="info" size="sm">
                "{{ phrase }}"
              </DkBadge>
              <DkBadge v-for="neg in lexicalResult.parsed.excludeTerms ?? []" :key="`neg-${neg}`" tone="danger" size="sm">
                -{{ neg }}
              </DkBadge>
              <DkBadge v-for="topic in lexicalResult.parsed.topics ?? []" :key="`top-${topic}`" tone="primary" size="sm">
                #{{ topic }}
              </DkBadge>
              <DkBadge v-if="lexicalResult.directMatch" tone="success" size="sm">
                {{ t('community.searchOps.directMatchBadge') }}: {{ lexicalResult.directMatch.id }}
              </DkBadge>
            </DkStack>
          </DkTonalRow>

          <DkText v-if="lexicalResult.hits.length === 0" variant="caption" tone="muted">
            {{ t('community.searchOps.emptySandboxHits') }}
          </DkText>

          <DkTonalRow v-for="hit in lexicalResult.hits" :key="`${hit.kind}:${hit.id}`">
            <DkStack gap="xs" class="dk-flex-fill">
              <DkStack direction="row" gap="xs" align="center" wrap>
                <DkBadge tone="info" size="sm">{{ kindLabel(hit.kind) }}</DkBadge>
                <DkText variant="body-strong">{{ hit.title }}</DkText>
                <DkBadge tone="neutral" size="sm">{{ hit.score.toFixed(2) }}</DkBadge>
              </DkStack>
              <DkText v-if="hit.snippet" variant="caption" tone="muted">{{ hit.snippet }}</DkText>
              <DkStack direction="row" gap="sm" align="center" wrap>
                <DkText as="code" variant="mono" tone="muted">{{ hit.id }}</DkText>
                <DkText v-if="hit.authorUid" variant="caption" tone="muted">UID #{{ hit.authorUid }}</DkText>
                <DkText v-if="hit.partition" variant="caption" tone="muted">{{ hit.partition }}</DkText>
              </DkStack>
            </DkStack>
            <DkStack v-if="canManage" direction="row" gap="xs" align="center">
              <DkButton
                variant="tonal"
                size="sm"
                icon="rotate-ccw"
                :loading="reindexingDocKey === `${hit.kind}:${hit.id}`"
                @click="reindexSingleDocument(hit.kind, hit.id)"
              >
                {{ t('community.searchOps.reindexDocBtn') }}
              </DkButton>
              <DkIconButton
                icon="trash"
                :label="t('community.searchOps.evictDocBtn')"
                @click="openEvictConfirm(hit.kind, hit.id, hit.title)"
              />
            </DkStack>
          </DkTonalRow>
        </DkStack>

        <!-- Semantic Results -->
        <DkStack v-else-if="sandboxMode === 'semantic' && semanticResult" gap="sm">
          <DkTonalRow>
            <DkStack direction="row" gap="xs" align="center" wrap>
              <DkBadge tone="primary" size="sm">
                {{ t('community.searchOps.hitsCount', { count: semanticResult.hits.length }) }}
              </DkBadge>
              <DkBadge tone="neutral" size="sm">{{ semanticResult.tookMs }} ms</DkBadge>
              <DkBadge tone="info" size="sm">α={{ semanticResult.alpha.toFixed(2) }} · {{ semanticResult.dimensions }}d</DkBadge>
              <DkBadge v-if="semanticResult.degraded" tone="warning" size="sm">
                {{ t('community.searchOps.degradedBadge') }}
              </DkBadge>
            </DkStack>
          </DkTonalRow>

          <DkText v-if="semanticResult.hits.length === 0" variant="caption" tone="muted">
            {{ t('community.searchOps.emptySandboxHits') }}
          </DkText>

          <DkTonalRow v-for="hit in semanticResult.hits" :key="`sem:${hit.kind}:${hit.id}`">
            <DkStack gap="xs" class="dk-flex-fill">
              <DkStack direction="row" gap="xs" align="center" wrap>
                <DkBadge tone="info" size="sm">{{ kindLabel(hit.kind) }}</DkBadge>
                <DkText variant="body-strong">{{ hit.title }}</DkText>
                <DkBadge tone="primary" size="sm">{{ hit.score.toFixed(3) }}</DkBadge>
                <DkBadge tone="neutral" size="sm">L {{ hit.lexicalScore.toFixed(3) }}</DkBadge>
                <DkBadge tone="success" size="sm">V {{ hit.vectorScore.toFixed(3) }}</DkBadge>
              </DkStack>
              <DkText v-if="hit.snippet" variant="caption" tone="muted">{{ hit.snippet }}</DkText>
              <DkText as="code" variant="mono" tone="muted">{{ hit.id }}</DkText>
            </DkStack>
            <DkStack v-if="canManage" direction="row" gap="xs" align="center">
              <DkButton
                variant="tonal"
                size="sm"
                icon="rotate-ccw"
                :loading="reindexingDocKey === `${hit.kind}:${hit.id}`"
                @click="reindexSingleDocument(hit.kind, hit.id)"
              >
                {{ t('community.searchOps.reindexDocBtn') }}
              </DkButton>
              <DkIconButton
                icon="trash"
                :label="t('community.searchOps.evictDocBtn')"
                @click="openEvictConfirm(hit.kind, hit.id, hit.title)"
              />
            </DkStack>
          </DkTonalRow>
        </DkStack>

        <!-- Suggest Results -->
        <DkStack v-else-if="sandboxMode === 'suggest' && suggestResult" gap="sm">
          <DkBanner v-if="suggestResult.didYouMean" tone="info" icon="sparkles" :title="t('community.searchOps.didYouMeanLabel')">
            <DkButton variant="text" size="sm" @click="testSuggestionInLexical(suggestResult.didYouMean!)">
              {{ suggestResult.didYouMean }}
            </DkButton>
          </DkBanner>
          <DkText v-if="suggestResult.suggestions.length === 0" variant="caption" tone="muted">
            {{ t('community.searchOps.emptySandboxHits') }}
          </DkText>
          <DkTonalRow v-for="sug in suggestResult.suggestions" :key="`${sug.source}:${sug.text}`">
            <DkStack direction="row" gap="xs" align="center" wrap>
              <DkText variant="body-strong">{{ sug.text }}</DkText>
              <DkBadge tone="neutral" size="sm">{{ sug.score.toFixed(2) }}</DkBadge>
            </DkStack>
            <DkButton variant="tonal" size="sm" icon="search" @click="testSuggestionInLexical(sug.text)">
              {{ t('community.searchOps.testInLexicalBtn') }}
            </DkButton>
          </DkTonalRow>
        </DkStack>
      </DkStack>

      <!-- Mode: Indexed Documents Inspector Catalog -->
      <DkDataTable
        v-else
        :rows="catalogQ.data.value?.items ?? []"
        :columns="catalogColumns"
        row-key="docKey"
        :failed="catalogQ.isError.value"
        :loading="catalogQ.isFetching.value"
        :stale="catalogQ.isPlaceholderData.value"
        :page="catalogPage"
        :page-size="catalogPageSize"
        :page-meta="
          catalogQ.data.value
            ? {
              page: catalogQ.data.value.page,
              pageSize: catalogQ.data.value.pageSize,
              total: catalogQ.data.value.total,
              hasMore: catalogQ.data.value.hasMore,
            }
            : null
        "
        :empty-title="t('community.searchOps.emptyCatalog')"
        @retry="catalogQ.refetch()"
        @update:page="p => { catalogPage = p }"
        @update:page-size="s => { catalogPageSize = s; catalogPage = 1 }"
      >
        <template #toolbar>
          <DkFilterBar
            v-model:search="catalogSearch"
            :search-placeholder="t('community.searchOps.catalogSearchPlaceholder')"
            :show-reset="Boolean(catalogSearch || catalogKind)"
            :loading="catalogQ.isFetching.value"
            :reset-label="t('community.common.reset')"
            :refresh-label="t('community.common.refresh')"
            @reset="() => { catalogSearch = ''; catalogKind = ''; catalogPage = 1 }"
            @refresh="catalogQ.refetch()"
          >
            <DkSelect v-model="catalogKind" :label="t('community.searchOps.docKindLabel')" :options="kindFilterOptions" @update:model-value="catalogPage = 1" />
          </DkFilterBar>
        </template>

        <template #cell-title="{ row }">
          <DkCellMeta :primary="row.title" :secondary="row.docKey" mono-secondary />
        </template>
        <template #cell-kind="{ row }">
          <DkBadge tone="info" size="sm">{{ kindLabel(row.kind) }}</DkBadge>
        </template>
        <template #cell-coverage="{ row }">
          <DkStack direction="row" gap="xs" align="center" wrap>
            <DkBadge :tone="row.hasEmbedding ? 'success' : 'neutral'" size="sm">
              {{ t('community.searchOps.badgeVector') }}
            </DkBadge>
            <DkBadge :tone="row.hasImageHash ? 'success' : 'neutral'" size="sm">
              {{ t('community.searchOps.badgeImageHash') }}
            </DkBadge>
          </DkStack>
        </template>
        <template #cell-updatedAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkStack v-if="canManage" direction="row" gap="xs" align="center" justify="end" @click.stop>
            <DkButton
              variant="tonal"
              size="sm"
              icon="rotate-ccw"
              :loading="reindexingDocKey === row.docKey"
              @click="reindexSingleDocument(row.kind, row.id)"
            >
              {{ t('community.searchOps.reindexDocBtn') }}
            </DkButton>
            <DkIconButton
              icon="trash"
              :label="t('community.searchOps.evictDocBtn')"
              @click="openEvictConfirm(row.kind, row.id, row.title)"
            />
          </DkStack>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Zone 3: Inline Hot-Search Board Operations -->
    <DkSection
      :title="t('community.searchOps.hotTermsTitle')"
      :description="t('community.searchOps.hotTermsDesc')"
    >
      <template #actions>
        <DkSegmentedControl v-model="hotFilter" :options="hotFilterOptions" :label="t('community.searchOps.hotTermsTitle')" />
        <DkButton v-if="canManage" variant="filled" size="sm" icon="plus" @click="openAddPinnedTerm">
          {{ t('community.searchOps.addPinnedTermBtn') }}
        </DkButton>
      </template>

      <DkDataTable
        :rows="filteredHotTerms"
        :columns="hotColumns"
        row-key="normalizedQuery"
        :failed="hotQ.isError.value"
        :loading="hotQ.isFetching.value"
        :max-height="360"
        :empty-title="t('community.searchOps.emptyHotTerms')"
        @retry="hotQ.refetch()"
      >
        <template #toolbar>
          <DkFilterBar
            v-model:search="hotSearch"
            :search-placeholder="t('community.searchOps.hotSearchPlaceholder')"
            :show-reset="Boolean(hotSearch)"
            :loading="hotQ.isFetching.value"
            :reset-label="t('community.common.reset')"
            :refresh-label="t('community.common.refresh')"
            @reset="hotSearch = ''"
            @refresh="hotQ.refetch()"
          />
        </template>

        <template #cell-rank="{ row }">
          <DkText variant="body" tabular>#{{ row.rank }}</DkText>
        </template>
        <template #cell-query="{ row }">
          <DkCellMeta :primary="row.query" :secondary="row.normalizedQuery !== row.query ? row.normalizedQuery : undefined" mono-secondary />
        </template>
        <template #cell-state="{ row }">
          <DkStack direction="row" gap="xs" align="center" wrap>
            <DkBadge v-if="row.blocked" tone="danger" size="sm">{{ t('community.searchOps.blockedLabel') }}</DkBadge>
            <DkBadge v-else-if="row.pinned" tone="primary" size="sm">
              {{ t('community.searchOps.pinnedLabel') }} #{{ row.pinOrder || 1 }}
            </DkBadge>
            <DkBadge v-else tone="success" size="sm">{{ t('community.status.active') }}</DkBadge>
          </DkStack>
        </template>
        <template #cell-score="{ row }">
          <DkText variant="caption" tone="muted" tabular>
            {{ formatNumber(Math.round(row.score)) }} · {{ formatNumber(row.uniqueActors) }}
          </DkText>
        </template>
        <template #cell-boost="{ row }">
          <DkText variant="body" tabular>{{ row.boost ?? 0 }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkStack v-if="canManage" direction="row" gap="xs" align="center" justify="end" @click.stop>
            <DkButton
              variant="tonal"
              size="sm"
              icon="sliders"
              :disabled="hotBusyQuery === row.normalizedQuery"
              @click="openEditHotTerm(row)"
            >
              {{ t('community.common.edit') }}
            </DkButton>
            <DkButton
              :variant="row.blocked ? 'tonal' : 'danger'"
              size="sm"
              :icon="row.blocked ? 'check' : 'ban'"
              :loading="hotBusyQuery === row.normalizedQuery"
              @click="quickMutateHotTerm(row, { blocked: !row.blocked })"
            >
              {{ row.blocked ? t('community.searchOps.unblockBtn') : t('community.searchOps.blockBtn') }}
            </DkButton>
            <DkIconButton
              icon="trash"
              :label="t('community.searchOps.removeLabel')"
              :disabled="hotBusyQuery === row.normalizedQuery"
              @click="quickMutateHotTerm(row, { remove: true })"
            />
          </DkStack>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Zone 4: Synonyms Editor with Discard Fix & Live Expansion Preview -->
    <DkSection
      :title="t('community.searchOps.synonymsTitle')"
      :description="t('community.searchOps.synonymsDesc')"
      :busy="synonymsQ.isFetching.value && synonymsQ.data.value !== undefined"
    >
      <template v-if="canManage" #actions>
        <DkButton
          v-if="localEdits"
          variant="text"
          size="sm"
          icon="rotate-ccw"
          @click="discardSynonymEdits"
        >
          {{ t('community.searchOps.discardEditsBtn') }}
        </DkButton>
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

      <DkStack gap="sm">
        <DkField
          v-model="synonymPreviewInput"
          type="search"
          appearance="search"
          :label="t('community.searchOps.synonymPreviewLabel')"
          :placeholder="t('community.searchOps.synonymPreviewPlaceholder')"
        />
        <DkTonalRow v-if="synonymPreviewInput.trim()">
          <DkText variant="caption" tone="muted">{{ t('community.searchOps.synonymExpandedResult') }}</DkText>
          <DkStack direction="row" gap="xs" align="center" wrap>
            <DkBadge v-for="term in synonymPreviewMatches" :key="term" tone="primary" size="sm">{{ term }}</DkBadge>
            <DkText v-if="synonymPreviewMatches.length === 0" variant="caption" tone="muted">
              {{ t('community.searchOps.synonymNoMatch') }}
            </DkText>
          </DkStack>
        </DkTonalRow>
      </DkStack>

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

    <!-- Add / Edit Hot Term Dialog -->
    <DkDialog
      v-model:open="hotDialogOpen"
      :title="hotDialogEditing ? t('community.searchOps.editHotTermTitle') : t('community.searchOps.addPinnedTermBtn')"
      size="md"
    >
      <DkStack gap="md">
        <DkField
          v-model="hotForm.query"
          :label="t('community.searchOps.hotQueryLabel')"
          :disabled="hotDialogEditing"
          :required="true"
        />
        <DkGrid min-item-width="150px" gap="md">
          <DkField v-model="hotForm.pinOrder" type="number" :label="t('community.searchOps.pinOrderLabel')" :disabled="!hotForm.pinned" />
          <DkField v-model="hotForm.boost" type="number" :label="t('community.searchOps.boostLabel')" />
        </DkGrid>
        <DkStack direction="row" gap="lg" align="center" wrap>
          <DkSwitch v-model="hotForm.pinned" :label="t('community.searchOps.pinnedLabel')" />
          <DkSwitch v-model="hotForm.blocked" :label="t('community.searchOps.blockedLabel')" />
        </DkStack>
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="hotDialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="hotDialogSaving" :disabled="!hotForm.query.trim()" @click="saveHotDialog">
          {{ t('community.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkConfirmDangerDialog
      v-model:open="fullReindexConfirmOpen"
      :title="t('community.searchOps.fullReindexBtn')"
      :impact-summary="t('community.searchOps.fullReindexImpact')"
      :require-reason="false"
      :confirm-label="t('community.searchOps.fullReindexBtn')"
      :cancel-label="t('community.common.cancel')"
      :loading="syncingSchema"
      @confirm="runSchemaSync({ reindex: true })"
    />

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
      v-model:open="evictConfirmOpen"
      :title="t('community.searchOps.docDeleteTitle')"
      :impact-summary="evictTarget ? t('community.searchOps.docDeleteImpact', { kind: evictTarget.kind, id: evictTarget.id }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.searchOps.evictDocBtn')"
      :cancel-label="t('community.common.cancel')"
      :loading="evictingDoc"
      @confirm="confirmEvictDocument"
    />
  </DkStack>
</template>

<style scoped>
.dk-flex-fill {
  flex: 1 1 auto;
  min-width: 0;
}
</style>
