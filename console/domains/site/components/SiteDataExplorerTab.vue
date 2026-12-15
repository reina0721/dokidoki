<script setup lang="ts">
import { HighSecSessionBanner, useHighSec } from '~/platform/auth'
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkCodeBlock,
  DkDrawer,
  DkEmptyState,
  DkField,
  DkGrid,
  DkSection,
  DkSimpleTable,
  DkStack,
  DkText,
  DkTonalRow,
} from '~/ui'
import { computed, onBeforeUnmount, reactive, ref, shallowRef, watch } from 'vue'
import { HighSecCancelledError, useSiteApi } from '../composables/useSiteApi.ts'
import type {
  StorageExplorerCollectionSummary,
  StorageExplorerQueryResult,
} from '../types/site.ts'

const { t, formatNumber } = useConsoleI18n()
const highSec = useHighSec()
const api = useSiteApi()

const loadingCollections = ref(false)
const loadingRecords = ref(false)
const collections = shallowRef<readonly StorageExplorerCollectionSummary[]>([])
const collectionSearch = ref('')
const selectedCollection = shallowRef<StorageExplorerCollectionSummary | null>(null)
const queryResult = shallowRef<StorageExplorerQueryResult | null>(null)
const inspectedRecord = shallowRef<Record<string, unknown> | null>(null)
const detailDrawerOpen = ref(false)

const queryForm = reactive({
  recordId: '',
  filterKey: '',
  filterVal: '',
  limit: '25',
})

let activeController: AbortController | undefined

function purgeMemory() {
  activeController?.abort()
  activeController = undefined
  loadingCollections.value = false
  loadingRecords.value = false
  collections.value = []
  selectedCollection.value = null
  queryResult.value = null
  inspectedRecord.value = null
  detailDrawerOpen.value = false
}

watch(
  () => highSec.elevated.value,
  (elevated) => {
    if (!elevated) {
      purgeMemory()
    }
  },
)

onBeforeUnmount(() => {
  purgeMemory()
})

const filteredCollections = computed(() => {
  const q = collectionSearch.value.trim().toLowerCase()
  return collections.value.filter(
    c =>
      !q
      || c.collection.toLowerCase().includes(q)
      || c.owner.toLowerCase().includes(q)
      || c.storeId.toLowerCase().includes(q),
  )
})

async function loadCollections() {
  activeController?.abort()
  const ac = new AbortController()
  activeController = ac
  loadingCollections.value = true
  try {
    const list = await api.listExplorerCollections(ac.signal)
    if (!ac.signal.aborted && highSec.elevated.value) {
      collections.value = list
      if (!selectedCollection.value && list.length > 0) {
        await selectAndQuery(list[0]!)
      }
    }
  } catch (err) {
    if (ac.signal.aborted || err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.explorer.loadCollectionsFailed'))
  } finally {
    if (activeController === ac) loadingCollections.value = false
  }
}

async function selectAndQuery(col: StorageExplorerCollectionSummary) {
  selectedCollection.value = col
  queryForm.recordId = ''
  queryForm.filterKey = ''
  queryForm.filterVal = ''
  await executeQuery()
}

async function executeQuery() {
  if (!selectedCollection.value) return
  activeController?.abort()
  const ac = new AbortController()
  activeController = ac
  loadingRecords.value = true
  try {
    const res = await api.queryExplorerRecords(
      {
        owner: selectedCollection.value.owner,
        collection: selectedCollection.value.collection,
        recordId: queryForm.recordId.trim() || undefined,
        filterKey: queryForm.filterKey.trim() || undefined,
        filterVal: queryForm.filterVal.trim() || undefined,
        limit: Math.max(1, Math.min(100, Number.parseInt(queryForm.limit, 10) || 25)),
      },
      ac.signal,
    )
    if (!ac.signal.aborted && highSec.elevated.value) {
      queryResult.value = res
    }
  } catch (err) {
    if (ac.signal.aborted || err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.explorer.queryFailed'))
  } finally {
    if (activeController === ac) loadingRecords.value = false
  }
}

function previewFields(rec: Record<string, unknown>): Array<{ key: string; val: string; redacted: boolean }> {
  const entries = Object.entries(rec).slice(0, 4)
  return entries.map(([key, raw]) => {
    const str =
      raw === null || raw === undefined
        ? 'null'
        : typeof raw === 'string'
          ? raw
          : JSON.stringify(raw)
    return {
      key,
      val: str.length > 56 ? `${str.slice(0, 56)}…` : str,
      redacted: str.includes('[REDACTED]'),
    }
  })
}

function openRecordInspector(rec: Record<string, unknown>) {
  inspectedRecord.value = rec
  detailDrawerOpen.value = true
}
</script>

<template>
  <DkStack gap="lg">
    <HighSecSessionBanner :description="t('site.explorer.highSecDesc')" />

    <DkSection
      padding="lg"
      :title="t('site.explorer.title')"
      :description="t('site.explorer.subtitle')"
    >
      <template #actions>
        <DkBadge tone="info" size="sm" icon="lock">{{ t('site.explorer.readOnlyBadge') }}</DkBadge>
        <DkButton
          variant="tonal"
          size="sm"
          icon="database"
          :loading="loadingCollections"
          @click="loadCollections"
        >
          {{ t('site.explorer.loadCollectionsBtn') }}
        </DkButton>
      </template>

      <DkEmptyState
        v-if="!highSec.elevated.value || collections.length === 0"
        icon="search"
        :title="t('site.explorer.emptyTitle')"
        :description="t('site.explorer.emptyDesc')"
      >
        <template #actions>
          <DkButton variant="filled" icon="shield-check" :loading="loadingCollections" @click="loadCollections">
            {{ t('site.explorer.unlockAndLoadBtn') }}
          </DkButton>
        </template>
      </DkEmptyState>

      <DkGrid v-else :cols="2" gap="lg">
        <!-- Left: Registered Collections -->
        <DkStack gap="sm">
          <DkField
            v-model="collectionSearch"
            icon="search"
            :label="t('site.explorer.filterCollectionsLabel')"
            :placeholder="t('site.explorer.filterCollectionsPlaceholder')"
          />

          <DkSimpleTable :label="t('site.explorer.colCollection')" max-height="28rem">
            <thead>
              <tr>
                <th>{{ t('site.explorer.colCollection') }}</th>
                <th>{{ t('site.explorer.colStore') }}</th>
                <th>{{ t('site.explorer.colCount') }}</th>
                <th>{{ t('site.common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="col in filteredCollections" :key="`${col.owner}:${col.collection}`">
                <td>
                  <DkStack gap="xs">
                    <DkText as="code" variant="mono">{{ col.collection }}</DkText>
                    <DkText variant="caption" tone="muted">{{ col.owner }}</DkText>
                  </DkStack>
                </td>
                <td>
                  <DkBadge tone="neutral" size="sm">{{ col.storeId }} ({{ col.driver }})</DkBadge>
                </td>
                <td>
                  <DkText tabular>{{ formatNumber(col.count) }}</DkText>
                </td>
                <td>
                  <DkButton
                    :variant="selectedCollection?.collection === col.collection && selectedCollection?.owner === col.owner ? 'filled' : 'tonal'"
                    size="sm"
                    @click="selectAndQuery(col)"
                  >
                    {{ t('site.common.inspect') }}
                  </DkButton>
                </td>
              </tr>
            </tbody>
          </DkSimpleTable>
        </DkStack>

        <!-- Right: Redacted Record Query & Inspector -->
        <DkStack gap="md">
          <template v-if="selectedCollection">
            <DkTonalRow>
              <DkStack gap="xs">
                <DkText as="code" variant="mono">
                  {{ selectedCollection.owner }} · {{ selectedCollection.collection }}
                </DkText>
                <DkText variant="caption" tone="muted">
                  {{ t('site.explorer.indexesLabel') }}: {{ selectedCollection.indexes.join(', ') || '—' }}
                </DkText>
              </DkStack>
              <DkBadge v-if="queryResult" tone="warning" size="sm" icon="shield">
                {{ t('site.explorer.redactedCountBadge', { count: queryResult.redactedFields }) }}
              </DkBadge>
            </DkTonalRow>

            <DkGrid cols="auto" min-item-width="140px" gap="sm">
              <DkField v-model="queryForm.recordId" :label="t('site.explorer.fieldRecordId')" placeholder="_id" />
              <DkField v-model="queryForm.filterKey" :label="t('site.explorer.fieldFilterKey')" placeholder="status" />
              <DkField v-model="queryForm.filterVal" :label="t('site.explorer.fieldFilterVal')" />
              <DkField v-model="queryForm.limit" type="number" :label="t('site.explorer.fieldLimit')" />
            </DkGrid>

            <DkStack direction="row" justify="end">
              <DkButton variant="filled" size="sm" icon="search" :loading="loadingRecords" @click="executeQuery">
                {{ t('site.explorer.runQueryBtn') }}
              </DkButton>
            </DkStack>

            <DkSimpleTable
              v-if="queryResult && queryResult.records.length > 0"
              :label="selectedCollection.collection"
              max-height="22rem"
            >
              <thead>
                <tr>
                  <th>_id</th>
                  <th>{{ t('site.explorer.colSummary') }}</th>
                  <th>{{ t('site.common.actions') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(rec, idx) in queryResult.records" :key="String(rec._id ?? rec.id ?? idx)">
                  <td>
                    <DkText as="code" variant="mono">{{ String(rec._id ?? rec.id ?? `#${idx + 1}`) }}</DkText>
                  </td>
                  <td>
                    <DkStack direction="row" gap="xs" wrap>
                      <template v-for="item in previewFields(rec)" :key="item.key">
                        <DkBadge v-if="item.redacted" tone="warning" size="sm">
                          {{ item.key }}: [REDACTED]
                        </DkBadge>
                        <DkText v-else variant="caption" tone="muted">
                          {{ item.key }}={{ item.val }}
                        </DkText>
                      </template>
                    </DkStack>
                  </td>
                  <td>
                    <DkButton variant="tonal" size="sm" @click="openRecordInspector(rec)">
                      {{ t('site.common.inspect') }}
                    </DkButton>
                  </td>
                </tr>
              </tbody>
            </DkSimpleTable>

            <DkEmptyState
              v-else-if="queryResult"
              icon="inbox"
              :title="t('site.explorer.noRecordsMatch')"
            />
          </template>
        </DkStack>
      </DkGrid>
    </DkSection>

    <!-- Redacted JSON Record Drawer -->
    <DkDrawer
      v-model:open="detailDrawerOpen"
      :title="t('site.explorer.recordDetailTitle')"
      width="lg"
    >
      <DkStack v-if="inspectedRecord" gap="md">
        <DkBadge tone="warning" icon="shield">
          {{ t('site.explorer.redactionGuaranteeNotice') }}
        </DkBadge>
        <DkCodeBlock
          :code="JSON.stringify(inspectedRecord, null, 2)"
          max-height="36rem"
          :copy-label="t('site.common.copy')"
        />
      </DkStack>
    </DkDrawer>
  </DkStack>
</template>
